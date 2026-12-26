package profilepicture

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestDownloadRejectsOneByteOverTheLimit(t *testing.T) {
	// A body of unknown length that returns its last byte together with io.EOF, like a decompressed response can
	client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Type": {"image/png"}},
			Body:          io.NopCloser(iotest.DataErrReader(strings.NewReader("12345"))),
			ContentLength: -1,
			Request:       req,
		}, nil
	})}

	_, _, err := Download(t.Context(), client, "https://example.com/image.png", 4)
	require.ErrorIs(t, err, utils.ErrSizeExceeded)
}

func TestDownloadRejectsContentThatIsNoImage(t *testing.T) {
	download := func(contentType, body string) error {
		client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
		})}
		_, _, err := Download(t.Context(), client, "https://example.com/image;.png", 1<<20)
		return err
	}

	for name, body := range map[string]string{
		"PNG":          "\x89PNG\r\n\x1a\n",
		"ICO":          "\x00\x00\x01\x00",
		"AVIF":         "\x00\x00\x00\x1cftypavif",
		"plain SVG":    `<svg xmlns="http://www.w3.org/2000/svg"/>`,
		"exported SVG": "\ufeff<?xml version=\"1.0\" encoding=\"iso-8859-1\"?><!-- Generator --><!DOCTYPE svg [<!ENTITY ns_svg \"http://www.w3.org/2000/svg\">]><svg xmlns=\"&ns_svg;\">",
	} {
		require.NoError(t, download("text/plain", body), name)
	}

	require.ErrorIs(t, download("application/json", `{"password":"secret"}`), ErrUnsupportedType)
	require.ErrorIs(t, download("image/png", `<html><svg xmlns="http://www.w3.org/2000/svg"/></html>`), ErrUnsupportedType)
}
