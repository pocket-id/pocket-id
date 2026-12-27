package profilepicture

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/gabriel-vasile/mimetype"
	"github.com/pocket-id/pocket-id/backend/internal/outbound"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// ErrInvalidURL marks a URL that isn't an HTTP or HTTPS URL or that the outbound policy blocks
var ErrInvalidURL = errors.New("URL must be a public HTTP or HTTPS URL")

// ErrUnsupportedType marks a file that is no supported image
var ErrUnsupportedType = errors.New("unsupported image type")

// ErrSizeExceeded marks an image that is larger than allowed
var ErrSizeExceeded = errors.New("image size exceeded")

// Download fetches an image and returns its content and file extension
// A response larger than maxSize fails with ErrSizeExceeded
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
		return nil, "", ErrSizeExceeded
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(data)) > maxSize {
		return nil, "", ErrSizeExceeded
	}

	// The images are served to anyone, so a URL must not get them to show another file of a host that only the server can reach
	// Only the content tells, because hosts like raw GitHub send SVGs as text/plain and a CDN may serve another format than the path names
	ext := utils.GetImageExtensionFromMimeType(mimetype.Detect(data).String())
	if ext == "" {
		return nil, "", ErrUnsupportedType
	}
	return data, ext, nil
}
