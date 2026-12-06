package middleware

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
)

func TestErrorHandlerMiddlewareStructuredError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(NewErrorHandlerMiddleware().Add())
	var handlerRequestID string
	router.GET("/users/1", httpserver.Handle(func(c *gin.Context) error {
		handlerRequestID = RequestID(c)
		cause := errors.New("database connection details")
		return apperror.Wrap(cause, apperror.CodeUserNotFound, http.StatusNotFound, "User not found")
	}).Handler)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/users/1", nil)
	router.ServeHTTP(recorder, request)

	var body struct {
		Error     string            `json:"error"`
		Code      apperror.Code     `json:"code"`
		Details   map[string]string `json:"details"`
		RequestID string            `json:"request_id"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, http.StatusNotFound, recorder.Code)
	require.Equal(t, "User not found", body.Error)
	require.Equal(t, apperror.CodeUserNotFound, body.Code)
	require.Empty(t, body.Details)
	require.NotEmpty(t, body.RequestID)
	require.Equal(t, body.RequestID, handlerRequestID)
	require.Equal(t, body.RequestID, recorder.Header().Get(requestIDHeader))
	require.NotContains(t, recorder.Body.String(), "database connection details")
}

func TestErrorHandlerMiddlewareHidesUnexpectedError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(NewErrorHandlerMiddleware().Add())
	router.GET("/failure", func(c *gin.Context) {
		_ = c.Error(errors.New("private database details"))
		c.Abort()
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/failure", nil)
	router.ServeHTTP(recorder, request)

	var body map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, http.StatusInternalServerError, recorder.Code)
	require.Equal(t, "Something went wrong", body["error"])
	require.Equal(t, string(apperror.CodeInternal), body["code"])
	require.NotContains(t, recorder.Body.String(), "private database details")
	require.NotEmpty(t, body["request_id"])
}

func TestErrorHandlerMiddlewareHidesRecoveredPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(NewErrorHandlerMiddleware().Add())
	router.GET("/panic", httpserver.Handle(func(*gin.Context) error {
		panic("private panic details")
	}).Handler)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/panic", nil)
	router.ServeHTTP(recorder, request)

	var body map[string]any
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, http.StatusInternalServerError, recorder.Code)
	require.Equal(t, "Something went wrong", body["error"])
	require.Equal(t, string(apperror.CodeInternal), body["code"])
	require.NotContains(t, recorder.Body.String(), "private panic details")
	require.NotEmpty(t, body["request_id"])
}

func TestErrorHandlerMiddlewareIncludesSafeDetails(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(NewErrorHandlerMiddleware().Add())
	router.GET("/users", func(c *gin.Context) {
		_ = c.Error(apperror.AlreadyInUse("email"))
		c.Abort()
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/users", nil)
	router.ServeHTTP(recorder, request)

	var body struct {
		Details map[string]string `json:"details"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, map[string]string{"property": "email"}, body.Details)
}

func TestErrorHandlerMiddlewareSetsRetryAfter(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(NewErrorHandlerMiddleware().Add())
	router.GET("/limited", func(c *gin.Context) {
		_ = c.Error(apperror.TooManyRequests().WithRetryAfter(1500 * time.Millisecond))
		c.Abort()
	})

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/limited", nil)
	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusTooManyRequests, recorder.Code)
	require.Equal(t, "2", recorder.Header().Get("Retry-After"))
}

func TestValidationResponseUsesJSONFieldNames(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(NewErrorHandlerMiddleware().Add())
	router.POST("/users", httpserver.Handle(func(c *gin.Context) error {
		var input dto.UserCreateDto
		return httpserver.BindJSON(c, &input)
	}).Handler)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/users", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	var body struct {
		Details struct {
			Fields []apperror.FieldError `json:"fields"`
		} `json:"details"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, body.Details.Fields, apperror.FieldError{
		Field:   "username",
		Code:    "required",
		Message: "is required",
	})
}

func TestValidationResponseUsesSpecificCustomMessages(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(NewErrorHandlerMiddleware().Add())
	router.POST("/config", httpserver.Handle(func(c *gin.Context) error {
		var input struct {
			SignupDefaultCustomClaims string `json:"signupDefaultCustomClaims" binding:"json_custom_claims"`
		}
		return httpserver.BindJSON(c, &input)
	}).Handler)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/config", strings.NewReader(`{"signupDefaultCustomClaims":"[\"immich_role\": \"user\"]"}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	var body struct {
		Error   string `json:"error"`
		Details struct {
			Fields []apperror.FieldError `json:"fields"`
		} `json:"details"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Equal(t, `SignupDefaultCustomClaims must be a JSON array of objects with string "key" and "value" properties`, body.Error)
	require.Equal(t, []apperror.FieldError{{
		Field:   "signupDefaultCustomClaims",
		Code:    "invalid_format",
		Message: `must be a JSON array of objects with string "key" and "value" properties`,
	}}, body.Details.Fields)
}

func TestValidationResponseUsesAppConfigTypeMessages(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(NewErrorHandlerMiddleware().Add())
	router.POST("/config", httpserver.Handle(func(c *gin.Context) error {
		var input appconfig.AppConfigUpdateDto
		return httpserver.BindJSON(c, &input)
	}).Handler)

	input := appconfig.AppConfigUpdateDto{
		AppName:                         "Pocket ID",
		SessionDuration:                 "60",
		HomePageURL:                     "/settings/account",
		EmailsVerified:                  "false",
		AllowOwnAccountEdit:             "true",
		AllowUserSignups:                "disabled",
		RequireUserEmail:                "hello",
		SmtpEnabled:                     "false",
		SmtpTls:                         "none",
		SmtpSkipCertVerify:              "false",
		LdapEnabled:                     "false",
		LdapSkipCertVerify:              "false",
		LdapSoftDeleteUsers:             "true",
		LdapAllowProfilePictureOverride: "false",
		WebauthnUserVerification:        "preferred",
		WebauthnAllowSyncedPasskeys:     "true",
		WebauthnAuthenticatorAttachment: "any",
		WebauthnAttestation:             "none",
		DeviceLoginEnabled:              "true",

		EmailOneTimeAccessAsUnauthenticatedEnabled: "false",
		EmailVerification:                          "disabled",
		AutoCreateOIDCClientSecret:                 "true",
	}
	payload, err := json.Marshal(input)
	require.NoError(t, err)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/config", strings.NewReader(string(payload)))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(recorder, request)

	var body struct {
		Error   string `json:"error"`
		Details struct {
			Fields []apperror.FieldError `json:"fields"`
		} `json:"details"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Equal(t, "RequireUserEmail must be either true or false", body.Error)
	require.Equal(t, []apperror.FieldError{{
		Field:   "requireUserEmail",
		Code:    "invalid_format",
		Message: "must be either true or false",
	}}, body.Details.Fields)
}

func TestAppConfigBindingValidatesEmailSettings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(NewErrorHandlerMiddleware().Add())
	router.PUT("/config", httpserver.Handle(func(c *gin.Context) error {
		var input appconfig.AppConfigUpdateDto
		return httpserver.BindJSON(c, &input)
	}).Handler)

	for _, tt := range []struct {
		name       string
		change     func(input *appconfig.AppConfigUpdateDto)
		wantField  string
		wantStatus int
	}{
		{"emails on", func(input *appconfig.AppConfigUpdateDto) {}, "", http.StatusOK},
		{"emails on without SMTP host", func(input *appconfig.AppConfigUpdateDto) { input.SmtpHost = "" }, "smtpEnabled", http.StatusBadRequest},
		{"emails on without sender address", func(input *appconfig.AppConfigUpdateDto) { input.SmtpFrom = "" }, "smtpEnabled", http.StatusBadRequest},
		{"login codes with emails off", func(input *appconfig.AppConfigUpdateDto) {
			input.SmtpEnabled = "false"
			input.EmailOneTimeAccessAsUnauthenticatedEnabled = "true"
		}, "emailOneTimeAccessAsUnauthenticatedEnabled", http.StatusBadRequest},
		{"optional verification with emails off", func(input *appconfig.AppConfigUpdateDto) {
			input.SmtpEnabled = "false"
			input.EmailVerification = "optional"
		}, "emailVerification", http.StatusBadRequest},
		{"optional verification with trusted emails", func(input *appconfig.AppConfigUpdateDto) {
			input.EmailVerification = "optional"
			input.EmailsVerified = "true"
		}, "", http.StatusOK},
		{"required verification", func(input *appconfig.AppConfigUpdateDto) { input.EmailVerification = "required" }, "", http.StatusOK},
		{"required verification with trusted emails", func(input *appconfig.AppConfigUpdateDto) {
			input.EmailVerification = "required"
			input.EmailsVerified = "true"
		}, "emailVerification", http.StatusBadRequest},
		{"required verification without user emails", func(input *appconfig.AppConfigUpdateDto) {
			input.EmailVerification = "required"
			input.RequireUserEmail = "false"
		}, "emailVerification", http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// Start from emails that are on and verification that is off, which is valid
			var input appconfig.AppConfigUpdateDto
			require.NoError(t, dto.MapStruct(appconfig.NewTestConfig(nil), &input))
			input.RequireUserEmail = "true"
			input.EmailsVerified = "false"
			input.SmtpEnabled = "true"
			input.SmtpHost = "smtp.example.com"
			input.SmtpFrom = "pocket-id@example.com"
			tt.change(&input)

			payload, err := json.Marshal(input)
			require.NoError(t, err)
			request := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/config", strings.NewReader(string(payload)))
			request.Header.Set("Content-Type", "application/json")
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			require.Equal(t, tt.wantStatus, recorder.Code, recorder.Body.String())
			if tt.wantField != "" {
				var body struct {
					Details struct {
						Fields []apperror.FieldError `json:"fields"`
					} `json:"details"`
				}
				require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
				require.Len(t, body.Details.Fields, 1)
				require.Equal(t, tt.wantField, body.Details.Fields[0].Field)
				require.Equal(t, "invalid_configuration", body.Details.Fields[0].Code)
			}
		})
	}
}

func TestErrorHandlerMiddlewareChallengesUnauthenticatedMCPRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	origAppURL := common.EnvConfig.AppURL
	t.Cleanup(func() { common.EnvConfig.AppURL = origAppURL })
	common.EnvConfig.AppURL = "https://id.example.com"

	router := gin.New()
	router.Use(NewErrorHandlerMiddleware().Add())
	notSignedIn := httpserver.Handle(func(c *gin.Context) error { return apperror.NotSignedIn() }).Handler
	router.GET("/api/admin/mcp", notSignedIn)
	router.GET("/api/users", notSignedIn)

	for path, challenged := range map[string]bool{"/api/admin/mcp": true, "/api/users": false} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))

		require.Equal(t, http.StatusUnauthorized, recorder.Code)
		if challenged {
			require.Equal(t, `Bearer resource_metadata="https://id.example.com/.well-known/oauth-protected-resource/api/admin/mcp"`, recorder.Header().Get("WWW-Authenticate"), path)
		} else {
			require.Empty(t, recorder.Header().Get("WWW-Authenticate"), path)
		}
	}
}
