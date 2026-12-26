package profilepicture

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/pocket-id/pocket-id/backend/internal/outbound"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// ErrInvalidURL marks a URL that isn't an HTTP or HTTPS URL or that the outbound policy blocks
var ErrInvalidURL = errors.New("URL must be a public HTTP or HTTPS URL")

// ErrUnsupportedType marks a downloaded file that is no supported image
var ErrUnsupportedType = errors.New("unsupported image type")

// Download fetches an image and returns its content and file extension
// A response larger than maxSize fails with utils.ErrSizeExceeded
func Download(ctx context.Context, client *http.Client, rawURL string, maxSize int64) ([]byte, string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", ErrInvalidURL, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, "", ErrInvalidURL
	}

	// Copy the client so the redirect limit doesn't change the caller's client
	limited := *client
	limited.CheckRedirect = func(_ *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fmt.Errorf("%w: stopped after 10 redirects", ErrInvalidURL)
		}
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("%w: %w", ErrInvalidURL, err)
	}
	req.Header.Set("User-Agent", "pocket-id/image-fetcher")
	req.Header.Set("Accept", "image/*")

	resp, err := limited.Do(req)
	if blockedErr, ok := errors.AsType[*outbound.BlockedError](err); ok {
		return nil, "", fmt.Errorf("%w: %w", ErrInvalidURL, blockedErr)
	}
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("server returned %s", resp.Status)
	}
	if resp.ContentLength > maxSize {
		return nil, "", utils.ErrSizeExceeded
	}

	ext, err := imageExtension(resp)
	if err != nil {
		return nil, "", err
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > maxSize {
		return nil, "", utils.ErrSizeExceeded
	}
	if !isImage(data) {
		return nil, "", ErrUnsupportedType
	}
	return data, ext, nil
}

// isImage reports whether the content starts like one of the supported image formats
// The images are served to anyone, so a URL must not get them to show another file of a host that only the server can reach
func isImage(data []byte) bool {
	// AVIF and HEIC files start with a box of this type, which the standard library doesn't know as an image
	isHEIF := len(data) >= 8 && string(data[4:8]) == "ftyp"
	return isHEIF || strings.HasPrefix(http.DetectContentType(data), "image/") || isSVG(data)
}

// isSVG reports whether the first element of an XML document is an svg element
func isSVG(data []byte) bool {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = false
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }
	for {
		token, err := decoder.RawToken()
		if err != nil {
			return false
		}
		if start, ok := token.(xml.StartElement); ok {
			return start.Name.Local == "svg"
		}
	}
}

// imageExtension trusts an image content type, because a CDN may serve another format than the path names
// Hosts like raw GitHub send SVGs as text/plain, so other content types fall back to the extension of the final path, except HTML, which is an error or sign-in page
func imageExtension(resp *http.Response) (string, error) {
	contentType := resp.Header.Get("Content-Type")
	if ext := utils.GetImageExtensionFromMimeType(contentType); ext != "" {
		return ext, nil
	}

	mediaType, _, _ := mime.ParseMediaType(contentType)
	ext := strings.ToLower(utils.GetFileExtension(resp.Request.URL.Path))
	if mediaType == "text/html" || utils.GetImageMimeType(ext) == "" {
		return "", ErrUnsupportedType
	}
	return ext, nil
}
