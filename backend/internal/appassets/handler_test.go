package appassets

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/middleware"
)

func TestHandlerGetLogo(t *testing.T) {
	gin.SetMode(gin.TestMode)

	service, store := newServiceForTest(t)
	assetsHandler := &handler{service: service}

	t.Run("returns the bundled logo if no custom logo is set", func(t *testing.T) {
		res, err := getLogo(t, assetsHandler, "/api/application-assets/logo")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, res.Code)
		assert.Equal(t, "image/svg+xml", res.Header().Get("Content-Type"))
		assert.Contains(t, res.Body.String(), `fill="#000"`)
	})

	t.Run("sandboxes the logo so an SVG opened directly cannot run scripts", func(t *testing.T) {
		res, err := getLogo(t, assetsHandler, "/api/application-assets/logo")
		require.NoError(t, err)
		assert.Equal(t, "sandbox", res.Header().Get("Content-Security-Policy"))
	})

	t.Run("returns the bundled dark mode logo if no custom logo is set", func(t *testing.T) {
		res, err := getLogo(t, assetsHandler, "/api/application-assets/logo?light=false")
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, res.Code)
		assert.Contains(t, res.Body.String(), `fill="#fff"`)
	})

	t.Run("returns not found if the bundled logo is skipped", func(t *testing.T) {
		_, err := getLogo(t, assetsHandler, "/api/application-assets/logo?default=false")
		require.Error(t, err)
		assert.True(t, apperror.IsCode(err, apperror.CodeImageNotFound))
	})

	t.Run("returns the custom logo if one is set", func(t *testing.T) {
		err := store.Save(t.Context(), path.Join("application-assets", "logoLight.png"), bytes.NewReader([]byte("custom")))
		require.NoError(t, err)
		require.NoError(t, recordAsset(t.Context(), service.db, "logoLight", "logoLight.png"))

		for _, target := range []string{"/api/application-assets/logo", "/api/application-assets/logo?default=false"} {
			res, err := getLogo(t, assetsHandler, target)
			require.NoError(t, err)
			assert.Equal(t, http.StatusOK, res.Code)
			assert.Equal(t, "image/png", res.Header().Get("Content-Type"))
			assert.Equal(t, "custom", res.Body.String())
		}
	})
}

func TestHandlerUpdateAssetFromURL(t *testing.T) {
	gin.SetMode(gin.TestMode)

	image := webpFile(webpChunk("VP8L", []byte("pixels")))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// An error page at an image path must not replace the asset
		if r.URL.Path == "/error.png" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>Sign in</html>"))
			return
		}
		w.Header().Set("Content-Type", "image/webp")
		_, _ = w.Write(image)
	}))
	t.Cleanup(server.Close)

	service, _ := newServiceForTest(t)
	service.httpClient = server.Client()
	assetsHandler := &handler{service: service}

	// Pass requests through the same middleware the routes use, which only accepts multipart bodies
	router := gin.New()
	router.Use(middleware.NewErrorHandlerMiddleware().Add())
	uploadLimit := middleware.NewFileSizeLimitMiddleware().Add(10 << 20)
	router.PUT("/background", uploadLimit, httpserver.NoContent(assetsHandler.updateBackgroundImageHandler).Handler)
	router.PUT("/email", uploadLimit, httpserver.NoContent(assetsHandler.updateEmailLogoHandler).Handler)

	t.Run("downloads the image from the url field", func(t *testing.T) {
		// The path has no extension, so the content type decides it
		status, _ := putURL(t, router, "/background", server.URL+"/random")
		require.Equal(t, http.StatusNoContent, status)
		payload, mimeType := readAsset(t, service, "background")
		assert.Equal(t, "image/webp", mimeType)
		assert.Equal(t, string(image), payload)
	})

	t.Run("rejects a URL that isn't HTTP or HTTPS", func(t *testing.T) {
		status, code := putURL(t, router, "/background", "ftp://example.com/background.png")
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, apperror.CodeValidationFailed, code)
	})

	t.Run("rejects an HTML page at an image path", func(t *testing.T) {
		status, code := putURL(t, router, "/background", server.URL+"/error.png")
		assert.Equal(t, http.StatusUnsupportedMediaType, status)
		assert.Equal(t, apperror.CodeFileTypeNotSupported, code)
	})

	t.Run("rejects a downloaded image type the asset can't use", func(t *testing.T) {
		status, code := putURL(t, router, "/email", server.URL+"/random")
		assert.Equal(t, http.StatusUnsupportedMediaType, status)
		assert.Equal(t, apperror.CodeFileTypeNotSupported, code)
	})
}

func putURL(t *testing.T, router *gin.Engine, target, imageURL string) (int, apperror.Code) {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	require.NoError(t, writer.WriteField("url", imageURL))
	require.NoError(t, writer.Close())

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, target, &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	var problem struct {
		Code apperror.Code `json:"code"`
	}
	if res.Body.Len() > 0 {
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &problem))
	}
	return res.Code, problem.Code
}

func getLogo(t *testing.T, assetsHandler *handler, target string) (*httptest.ResponseRecorder, error) {
	t.Helper()

	res := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(res)
	ctx.Request = httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody)

	err := assetsHandler.getLogoHandler(ctx)
	return res, err
}
