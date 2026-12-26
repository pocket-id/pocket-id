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

func TestDownloadDetectsTheTypeFromTheContent(t *testing.T) {
	download := func(contentType, body string) (string, error) {
		client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
		})}
		_, ext, err := Download(t.Context(), client, "https://example.com/image;.png", 1<<20)
		return ext, err
	}

	for name, tc := range map[string]struct{ body, ext string }{
		"PNG":          {"\x89PNG\r\n\x1a\n", "png"},
		"animated PNG": {"\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR" + strings.Repeat("\x00", 21) + "acTL", "png"},
		"ICO":          {"\x00\x00\x01\x00", "ico"},
		"AVIF":         {"\x00\x00\x00\x1cftypavif", "avif"},
		"HEIF":         {"\x00\x00\x00\x1cftypmif1", "heic"},
		"plain SVG":    {`<svg xmlns="http://www.w3.org/2000/svg"/>`, "svg"},
		"exported SVG": {"\ufeff<?xml version=\"1.0\" encoding=\"iso-8859-1\"?><!-- Generator --><!DOCTYPE svg [<!ENTITY ns_svg \"http://www.w3.org/2000/svg\">]><svg xmlns=\"&ns_svg;\">", "svg"},
	} {
		ext, err := download("text/plain", tc.body)
		require.NoError(t, err, name)
		require.Equal(t, tc.ext, ext, name)
	}

	for _, body := range []string{`{"password":"secret"}`, `<html><svg xmlns="http://www.w3.org/2000/svg"/></html>`, "\x00\x00\x00\x1cftypisom"} {
		_, err := download("image/png", body)
		require.ErrorIs(t, err, ErrUnsupportedType, body)
	}
}
