//go:build !exclude_frontend

package frontend

import (
	"bytes"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/middleware"
)

func TestTrailingSlashRedirectStaysOnOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	require.NoError(t, RegisterFrontend(router, setupCompleted(true), homelab))

	for target, location := range map[string]string{
		"/settings/?tab=1":     "/settings?tab=1",
		"//attacker.example/":  "/attacker.example",
		"///attacker.example/": "/attacker.example",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
		require.Equal(t, http.StatusMovedPermanently, rec.Code, target)
		assert.Equal(t, location, rec.Header().Get("Location"), target)
	}
}

func setupCompleted(completed bool) func(context.Context) (bool, error) {
	return func(context.Context) (bool, error) { return completed, nil }
}

func homelab(context.Context) (string, error) {
	return "Homelab", nil
}

func TestPageHasLinkPreviewAndNonce(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(middleware.NewCspMiddleware().Add())
	require.NoError(t, RegisterFrontend(router, setupCompleted(true), homelab))

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/lc/s3cret", nil))

	page := rec.Body.String()
	assert.Contains(t, page, `<meta property="og:title" content="Sign in to Homelab" />`)
	assert.NotContains(t, page, "s3cret")
	assert.Contains(t, page, `<script nonce="`)
	assert.NotContains(t, page, "<script>")
}

func TestSetupRedirect(t *testing.T) {
	gin.SetMode(gin.TestMode)

	serve := func(completed bool, target string) *httptest.ResponseRecorder {
		router := gin.New()
		require.NoError(t, RegisterFrontend(router, setupCompleted(completed), homelab))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
		return rec
	}

	t.Run("fresh install redirects the landing pages to the setup", func(t *testing.T) {
		for _, target := range []string{"/", "/login?redirect=%2F"} {
			rec := serve(false, target)
			require.Equal(t, http.StatusFound, rec.Code, target)
			assert.Equal(t, "/signup/setup", rec.Header().Get("Location"), target)
		}
	})

	t.Run("fresh install still serves other pages", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, serve(false, "/signup/setup").Code)
	})

	t.Run("completed setup serves the login page", func(t *testing.T) {
		assert.Equal(t, http.StatusOK, serve(true, "/login").Code)
	})
}

// Only the race detector can see state that page loads share, which let failed writes of two requests crash the process
func TestConcurrentPageLoadsShareNoState(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	require.NoError(t, RegisterFrontend(router, setupCompleted(true), homelab))

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 100 {
				router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/settings", nil))
			}
		})
	}
	wg.Wait()
}

func TestIsSPARequest(t *testing.T) {
	distFS := fstest.MapFS{
		"assets/app.js.gz":  &fstest.MapFile{Data: []byte("gzip")},
		"assets/font.woff2": &fstest.MapFile{Data: []byte("font")},
	}

	t.Run("root path is spa request", func(t *testing.T) {
		assert.True(t, isSPARequest("", distFS))
	})

	t.Run("existing bundled asset is not spa request", func(t *testing.T) {
		assert.False(t, isSPARequest("assets/app.js", distFS))
		assert.False(t, isSPARequest("assets/font.woff2", distFS))
	})

	t.Run("unknown path is spa request", func(t *testing.T) {
		assert.True(t, isSPARequest("authorize", distFS))
	})
}

func TestFileServerWithCachingServesPrecompressedAssets(t *testing.T) {
	var gzipped bytes.Buffer
	writer := gzip.NewWriter(&gzipped)
	_, err := writer.Write([]byte("original"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	distFS := fstest.MapFS{
		"assets/app.js.br": &fstest.MapFile{Data: []byte("brotli")},
		"assets/app.js.gz": &fstest.MapFile{Data: gzipped.Bytes()},
	}

	fileServer := NewFileServerWithCaching(http.FS(distFS))

	tests := []struct {
		name            string
		acceptEncoding  string
		expectedBody    string
		contentEncoding string
	}{
		{
			name:            "serves brotli when accepted",
			acceptEncoding:  "gzip, deflate, br",
			expectedBody:    "brotli",
			contentEncoding: "br",
		},
		{
			name:            "serves gzip when brotli is not accepted",
			acceptEncoding:  "gzip",
			expectedBody:    gzipped.String(),
			contentEncoding: "gzip",
		},
		{
			name:            "honors encoding quality",
			acceptEncoding:  "br;q=0.5, gzip;q=1",
			expectedBody:    gzipped.String(),
			contentEncoding: "gzip",
		},
		{
			name:            "does not serve a rejected encoding",
			acceptEncoding:  "br;q=0, gzip;q=0",
			expectedBody:    "original",
			contentEncoding: "",
		},
		{
			name:            "serves the original without accept encoding",
			acceptEncoding:  "",
			expectedBody:    "original",
			contentEncoding: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/assets/app.js", nil)
			req.Header.Set("Accept-Encoding", tt.acceptEncoding)
			res := httptest.NewRecorder()

			fileServer.ServeHTTP(res, req)

			assert.Equal(t, http.StatusOK, res.Code)
			assert.Equal(t, tt.expectedBody, res.Body.String())
			assert.Equal(t, tt.contentEncoding, res.Header().Get("Content-Encoding"))
			assert.Equal(t, "Accept-Encoding", res.Header().Get("Vary"))
			assert.Equal(t, "text/javascript; charset=utf-8", res.Header().Get("Content-Type"))
		})
	}
}

// Gin presets a 404 for unmatched routes, which is where the frontend is served
func TestFileServerWithCachingServesUnpackedAssetOfUnmatchedRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var gzipped bytes.Buffer
	writer := gzip.NewWriter(&gzipped)
	_, err := writer.Write([]byte("original"))
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	distFS := fstest.MapFS{"assets/app.js.gz": &fstest.MapFile{Data: gzipped.Bytes()}}
	router := gin.New()
	router.NoRoute(gin.WrapH(NewFileServerWithCaching(http.FS(distFS))))

	synctest.Test(t, func(t *testing.T) {
		// The second request must not unpack the asset again, so it works without the packed one
		for range 2 {
			res := httptest.NewRecorder()
			router.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/assets/app.js", nil))

			assert.Equal(t, http.StatusOK, res.Code)
			assert.Equal(t, "original", res.Body.String())
			assert.Equal(t, "text/javascript; charset=utf-8", res.Header().Get("Content-Type"))
			delete(distFS, "assets/app.js.gz")
		}

		// The unpacked asset is dropped from memory after a while, and without the packed one there is nothing left to serve
		time.Sleep(10 * time.Minute)
		synctest.Wait()
		res := httptest.NewRecorder()
		router.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/assets/app.js", nil))
		assert.Equal(t, http.StatusNotFound, res.Code)
	})
}

// The embedded index.html has no nonce, so a visitor must be sent to the page that gets one
func TestFileServerWithCachingRedirectsUncompressedIndex(t *testing.T) {
	fileServer := NewFileServerWithCaching(http.FS(fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("index")},
		"index.html.gz": &fstest.MapFile{Data: []byte("gzip")},
	}))
	res := httptest.NewRecorder()

	fileServer.ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/index.html", nil))

	assert.Equal(t, http.StatusMovedPermanently, res.Code)
	assert.Equal(t, "./", res.Header().Get("Location"))
}

func TestFileServerWithCachingDoesNotCompressUnsupportedExtensions(t *testing.T) {
	distFS := fstest.MapFS{
		"assets/font.woff2":    &fstest.MapFile{Data: []byte("font")},
		"assets/font.woff2.br": &fstest.MapFile{Data: []byte("unused")},
	}
	fileServer := NewFileServerWithCaching(http.FS(distFS))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/assets/font.woff2", nil)
	req.Header.Set("Accept-Encoding", "br")
	res := httptest.NewRecorder()

	fileServer.ServeHTTP(res, req)

	assert.Equal(t, http.StatusOK, res.Code)
	assert.Equal(t, "font", res.Body.String())
	assert.Empty(t, res.Header().Get("Content-Encoding"))
	assert.Empty(t, res.Header().Get("Vary"))
}
