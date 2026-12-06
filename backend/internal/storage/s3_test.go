package storage

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestS3Helpers(t *testing.T) {
	t.Run("buildObjectKey trims and joins prefix", func(t *testing.T) {
		tests := []struct {
			name     string
			prefix   string
			path     string
			expected string
		}{
			{name: "no prefix no path", prefix: "", path: "", expected: ""},
			{name: "prefix no path", prefix: "root", path: "", expected: "root"},
			{name: "prefix with nested path", prefix: "root", path: "foo/bar/baz", expected: "root/foo/bar/baz"},
			{name: "trimmed path and prefix", prefix: "root", path: "/foo//bar/", expected: "root/foo/bar"},
			{name: "no prefix path only", prefix: "", path: "./images/logo.png", expected: "images/logo.png"},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				s := &s3Storage{
					bucket: "bucket",
					prefix: tc.prefix,
				}
				assert.Equal(t, tc.expected, s.buildObjectKey(tc.path))
			})
		}
	})

	t.Run("pathFromKey strips prefix to honor relative-path contract", func(t *testing.T) {
		tests := []struct {
			name     string
			prefix   string
			key      string
			expected string
		}{
			{name: "no prefix returns key unchanged", prefix: "", key: "images/logo.png", expected: "images/logo.png"},
			{name: "no prefix empty key", prefix: "", key: "", expected: ""},
			{name: "prefix matches and is stripped", prefix: "data/uploads", key: "data/uploads/application-assets/logo.svg", expected: "application-assets/logo.svg"},
			{name: "single-segment prefix stripped", prefix: "root", key: "root/foo/bar.txt", expected: "foo/bar.txt"},
			{name: "prefix equal to key without trailing slash is unchanged", prefix: "root", key: "root", expected: "root"},
			{name: "key without expected prefix returned unchanged", prefix: "data/uploads", key: "other/path.txt", expected: "other/path.txt"},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				s := &s3Storage{
					bucket: "bucket",
					prefix: tc.prefix,
				}
				assert.Equal(t, tc.expected, s.pathFromKey(tc.key))
			})
		}
	})

	t.Run("pathFromKey is the inverse of buildObjectKey for clean paths", func(t *testing.T) {
		paths := []string{
			"images/logo.png",
			"application-assets/logo.svg",
			"oidc-client-images/abc.png",
			"deeply/nested/file.bin",
		}
		prefixes := []string{"", "root", "data/uploads"}

		for _, prefix := range prefixes {
			for _, p := range paths {
				s := &s3Storage{bucket: "bucket", prefix: prefix}
				assert.Equal(t, p, s.pathFromKey(s.buildObjectKey(p)),
					"round-trip failed for prefix=%q path=%q", prefix, p)
			}
		}
	})

	t.Run("isS3NotFound detects expected errors", func(t *testing.T) {
		assert.True(t, isS3NotFound(&smithy.GenericAPIError{Code: "NoSuchKey"}))
		assert.True(t, isS3NotFound(&smithy.GenericAPIError{Code: "NotFound"}))
		assert.True(t, isS3NotFound(&s3types.NoSuchKey{}))
		assert.False(t, isS3NotFound(errors.New("boom")))
	})
}

func TestS3StorageOpenRange(t *testing.T) {
	// The fake bucket only serves the range the test asks for
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/bucket/root/ranges/data.txt", r.URL.Path)
		assert.Equal(t, "bytes=3-6", r.Header.Get("Range"))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write([]byte("3456"))
	}))
	t.Cleanup(server.Close)

	store, err := NewS3Storage(t.Context(), S3Config{
		Bucket:          "bucket",
		Region:          "us-east-1",
		Endpoint:        server.URL,
		AccessKeyID:     "key",
		SecretAccessKey: "secret",
		ForcePathStyle:  true,
		Root:            "root",
	})
	require.NoError(t, err)

	reader, err := store.OpenRange(t.Context(), "ranges/data.txt", 3, 4)
	require.NoError(t, err)
	defer reader.Close()

	contents, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, "3456", string(contents))
}

func TestS3StorageListStaysInsideFolder(t *testing.T) {
	// The fake bucket records the prefix of each listing and returns no objects
	var prefixes []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prefixes = append(prefixes, r.URL.Query().Get("prefix"))
		_, _ = w.Write([]byte(`<ListBucketResult><IsTruncated>false</IsTruncated></ListBucketResult>`))
	}))
	t.Cleanup(server.Close)

	store, err := NewS3Storage(t.Context(), S3Config{
		Bucket:          "bucket",
		Region:          "us-east-1",
		Endpoint:        server.URL,
		AccessKeyID:     "key",
		SecretAccessKey: "secret",
		ForcePathStyle:  true,
		Root:            "pocket-id",
	})
	require.NoError(t, err)

	_, err = store.List(t.Context(), "/")
	require.NoError(t, err)
	require.NoError(t, store.DeleteAll(t.Context(), FidoMetadataPrefix))
	assert.Equal(t, []string{"pocket-id/", "pocket-id/fido/"}, prefixes)
}
