package webauthn

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/utils/cookie"
)

func TestPasskeyEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)

	h := newHandler(nil, nil, "https://id.example.com/")
	router := gin.New()
	router.GET("/.well-known/passkey-endpoints", httpserver.JSON(http.StatusOK, h.passkeyEndpoints).Handler)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/.well-known/passkey-endpoints", http.NoBody)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/json; charset=utf-8", w.Header().Get("Content-Type"))

	assert.JSONEq(t, `{"enroll": "https://id.example.com/settings/account#passkeys", "manage": "https://id.example.com/settings/account#passkeys"}`, w.Body.String())
}

func TestVerifyRegistrationRejectsOversizedResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)

	h := newHandler(nil, appconfig.StaticResolver{Config: appconfig.NewTestConfig(nil)}, "https://id.example.com")
	body := `{"padding":"` + string(bytes.Repeat([]byte("a"), maxRegistrationResponseSize)) + `"}`
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/webauthn/register/finish", bytes.NewBufferString(body))
	req.AddCookie(&http.Cookie{Name: cookie.SessionIdCookieName, Value: "session", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = req

	var tooLarge *http.MaxBytesError
	require.ErrorAs(t, h.verifyRegistration(c), &tooLarge)
}
