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
