package oidc

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pocket-id/fosite/v2"
	"github.com/pocket-id/fosite/v2/compose"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestRefreshTokenRotationGrace(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const clientID, userID, requestID = "grace-client", "grace-user", "grace-request"
	const issuer, secret = "https://issuer.example.com", "test-secret"
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	globalSecret, err := DeriveGlobalSecret([]byte(secret))
	require.NoError(t, err)
	strategy := compose.NewOAuth2HMACStrategy(&fosite.Config{GlobalSecret: globalSecret})

	for _, scenario := range []string{"retry", "concurrent", "reuse after grace", "expired token", "wrong client", "disabled user", "token revocation", "logout", "logout with an old ID token", "app revocation"} {
		t.Run(scenario, func(t *testing.T) {
			db := testutils.NewConcurrentDatabaseForTest(t)
			require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
			store := NewStore(db, nil)
			require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Grace client", IsPublic: true}).Error)
			require.NoError(t, db.Create(&model.User{ID: userID, Username: "grace"}).Error)
			require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID}).Error)
			provider, err := newProvider(store, nil, nil, testTokenSigner{key: key}, Config{BaseURL: issuer, TokenBaseURL: issuer, Secret: []byte(secret), InternalTokenKeys: testInternalTokenKeys}, nil)
			require.NoError(t, err)
			handler := newTokenHandler(provider, newClaimsService(db, nil, issuer, nil, appconfig.StaticResolver{}), nil, nil)

			// Seed an old grant so the grace period must start at rotation rather than token issuance
			request := newTestRequester(requestID, clientID, userID, "grace-jti")
			request.GetSession().SetExpiresAt(fosite.RefreshToken, time.Now().UTC().Add(time.Hour))
			token, signature, err := strategy.GenerateRefreshToken(t.Context(), request)
			require.NoError(t, err)
			require.NoError(t, store.CreateRefreshTokenSession(t.Context(), signature, "original-access", request))
			require.NoError(t, store.CreateAccessTokenSession(t.Context(), "original-access", request))
			require.NoError(t, db.Model(&OAuth2Session{}).Where("kind = ? AND key = ?", sessionKindRefreshToken, sessionKey(signature)).
				Update("created_at", datatype.DateTime(time.Now().UTC().Add(-24*time.Hour))).Error)

			// Exercise the real token endpoint, including authentication, user checks, rotation, and transactions
			refresh := func(clientID, token string) *httptest.ResponseRecorder {
				form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}, "client_id": {clientID}}
				req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oidc/token", strings.NewReader(form.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = req
				handler.token(c)
				return rec
			}
			body := func(rec *httptest.ResponseRecorder, status int) map[string]any {
				t.Helper()
				require.Equal(t, status, rec.Code, rec.Body.String())
				var result map[string]any
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
				return result
			}

			var first, second map[string]any
			if scenario == "concurrent" {
				start := make(chan struct{})
				responses := make(chan *httptest.ResponseRecorder, 2)
				for range 2 {
					go func() {
						<-start
						responses <- refresh(clientID, token)
					}()
				}
				close(start)
				first = body(<-responses, http.StatusOK)
				second = body(<-responses, http.StatusOK)
			} else {
				first = body(refresh(clientID, token), http.StatusOK)
			}
			if scenario == "retry" {
				second = body(refresh(clientID, token), http.StatusOK)
			}

			rotated, err := store.getSession(t.Context(), sessionKindRefreshToken, sessionKey(signature))
			require.NoError(t, err)
			require.False(t, rotated.Active)
			require.NotNil(t, rotated.RotatedAt)
			_, err = store.GetAccessTokenSession(t.Context(), "original-access", nil)
			require.ErrorIs(t, err, fosite.ErrNotFound)

			switch scenario {
			case "retry", "concurrent":
				require.NotEqual(t, first["refresh_token"], second["refresh_token"])
				afterRetry, err := store.getSession(t.Context(), sessionKindRefreshToken, sessionKey(signature))
				require.NoError(t, err)
				require.Equal(t, rotated.RotatedAt, afterRetry.RotatedAt)
				for _, issued := range []map[string]any{first, second} {
					_, err := store.GetAccessTokenSession(t.Context(), provider.accessToken.AccessTokenSignature(t.Context(), issued["access_token"].(string)), nil)
					require.NoError(t, err)
					body(refresh(clientID, issued["refresh_token"].(string)), http.StatusOK)
				}
			case "reuse after grace":
				second = body(refresh(clientID, token), http.StatusOK)
				require.NoError(t, db.Model(&OAuth2Session{}).Where("kind = ? AND key = ?", sessionKindRefreshToken, sessionKey(signature)).
					Update("rotated_at", datatype.DateTime(time.Now().UTC().Add(-refreshTokenGracePeriod-time.Second))).Error)
				require.ErrorIs(t, store.RotateRefreshToken(t.Context(), requestID, signature), fosite.ErrInactiveToken)
				require.Equal(t, "invalid_grant", body(refresh(clientID, token), http.StatusBadRequest)["error"])
				for _, issued := range []map[string]any{first, second} {
					_, err := store.GetAccessTokenSession(t.Context(), provider.accessToken.AccessTokenSignature(t.Context(), issued["access_token"].(string)), nil)
					require.ErrorIs(t, err, fosite.ErrNotFound)
					require.Equal(t, "invalid_grant", body(refresh(clientID, issued["refresh_token"].(string)), http.StatusBadRequest)["error"])
				}
			case "expired token":
				request.GetSession().SetExpiresAt(fosite.RefreshToken, time.Now().UTC().Add(-time.Hour))
				data, err := store.encodeRequester(request)
				require.NoError(t, err)
				require.NoError(t, db.Model(&OAuth2Session{}).Where("kind = ? AND key = ?", sessionKindRefreshToken, sessionKey(signature)).Update("request_data", data).Error)
				require.Equal(t, "invalid_grant", body(refresh(clientID, token), http.StatusBadRequest)["error"])
				body(refresh(clientID, first["refresh_token"].(string)), http.StatusOK)
			case "wrong client":
				require.NoError(t, db.Create(&model.Client{ID: "other-client", Name: "Other", IsPublic: true}).Error)
				require.Equal(t, "invalid_grant", body(refresh("other-client", token), http.StatusBadRequest)["error"])
				body(refresh(clientID, first["refresh_token"].(string)), http.StatusOK)
			case "logout with an old ID token":
				// The client kept the ID token of the sign-in, although the refresh returned a new one
				require.NoError(t, db.Model(&OAuth2Session{}).Where("kind = ? AND key = ?", sessionKindRefreshToken, sessionKey(signature)).
					Update("rotated_at", datatype.DateTime(time.Now().UTC().Add(-refreshTokenGracePeriod-time.Second))).Error)
				require.NoError(t, store.RevokeSessionsByIDTokenHint(t.Context(), userID, clientID, "grace-jti"))
				require.Equal(t, "invalid_grant", body(refresh(clientID, first["refresh_token"].(string)), http.StatusBadRequest)["error"])
			case "disabled user":
				require.NoError(t, db.Model(&model.User{}).Where("id = ?", userID).Update("disabled", true).Error)
				require.Equal(t, "invalid_grant", body(refresh(clientID, token), http.StatusBadRequest)["error"])
			default:
				// Revoking the grant must cancel grace for ancestors as well as their descendants
				switch scenario {
				case "token revocation":
					require.NoError(t, store.RevokeRefreshToken(t.Context(), requestID))
				case "logout":
					require.NoError(t, store.RevokeSessionsByIDTokenHint(t.Context(), userID, clientID, "grace-jti"))
				case "app revocation":
					require.NoError(t, RevokeUserClientSessions(t.Context(), db, userID, clientID))
				}
				require.ErrorIs(t, store.RotateRefreshToken(t.Context(), requestID, signature), fosite.ErrInactiveToken)
				require.Equal(t, "invalid_grant", body(refresh(clientID, token), http.StatusBadRequest)["error"])
				require.Equal(t, "invalid_grant", body(refresh(clientID, first["refresh_token"].(string)), http.StatusBadRequest)["error"])
			}
		})
	}
}

func TestRefreshTokenWithLegacyPrefix(t *testing.T) {
	globalSecret, err := DeriveGlobalSecret([]byte("test-secret"))
	require.NoError(t, err)
	legacy := compose.NewOAuth2HMACStrategy(&fosite.Config{GlobalSecret: globalSecret, TokenPrefix: "pocket_id"})
	current := legacyRefreshTokenStrategy{compose.NewOAuth2HMACStrategy(&fosite.Config{GlobalSecret: globalSecret})}

	request := newTestRequester("legacy-request", "legacy-client", "legacy-user", "legacy-jti")
	request.GetSession().SetExpiresAt(fosite.RefreshToken, time.Now().UTC().Add(time.Hour))
	token, _, err := legacy.GenerateRefreshToken(t.Context(), request)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(token, legacyRefreshTokenPrefix))

	require.NoError(t, current.ValidateRefreshToken(t.Context(), request, token))
}
