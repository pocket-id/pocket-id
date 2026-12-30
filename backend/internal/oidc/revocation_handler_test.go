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
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestRevokeToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const clientID, otherClientID, userID = "cli", "other-client", "user"
	const issuer, secret = "https://issuer.example.com", "test-secret"

	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "CLI", IsPublic: true}).Error)
	require.NoError(t, db.Create(&model.Client{ID: otherClientID, Name: "Other", IsPublic: true}).Error)
	require.NoError(t, db.Create(&model.User{ID: userID, Username: "user"}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID}).Error)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	globalSecret, err := DeriveGlobalSecret([]byte(secret))
	require.NoError(t, err)
	strategy := compose.NewOAuth2HMACStrategy(&fosite.Config{GlobalSecret: globalSecret})
	store := NewStore(db, nil)
	provider, err := newProvider(store, nil, nil, testTokenSigner{key: key}, Config{BaseURL: issuer, TokenBaseURL: issuer, Secret: []byte(secret), InternalTokenKeys: testInternalTokenKeys}, nil)
	require.NoError(t, err)
	tokens := newTokenHandler(provider, newClaimsService(db, nil, issuer, nil, appconfig.StaticResolver{}), nil, nil)

	post := func(t *testing.T, handler gin.HandlerFunc, form url.Values) (status int, body map[string]any) {
		t.Helper()
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(form.Encode()))
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		handler(c)
		if rec.Body.Len() > 0 {
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		}
		return rec.Code, body
	}
	refresh := func(t *testing.T, token string) (int, map[string]any) {
		t.Helper()
		return post(t, tokens.token, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {token}, "client_id": {clientID}})
	}
	// startGrant returns a refresh token that was just rotated and the tokens that replaced it
	startGrant := func(t *testing.T, requestID string) (rotated, refreshToken, accessToken string) {
		t.Helper()
		request := newTestRequester(requestID, clientID, userID, requestID)
		request.GetSession().SetExpiresAt(fosite.RefreshToken, time.Now().UTC().Add(time.Hour))
		rotated, signature, err := strategy.GenerateRefreshToken(t.Context(), request)
		require.NoError(t, err)
		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), signature, "", request))
		status, body := refresh(t, rotated)
		require.Equal(t, http.StatusOK, status, body)
		return rotated, body["refresh_token"].(string), body["access_token"].(string)
	}

	for name, hint := range map[string]string{"refresh token": "access_token", "access token": "unknown", "rotated token": ""} {
		t.Run(name+" ends only its own grant", func(t *testing.T) {
			rotated, refreshToken, accessToken := startGrant(t, name)
			_, otherDevice, _ := startGrant(t, name+" other device")
			auditLog := &fakeAuditLogger{}
			handler := &revocationHandler{provider: provider, auditLog: auditLog}
			token := map[string]string{"refresh token": refreshToken, "access token": accessToken, "rotated token": rotated}[name]

			// The second revocation finds nothing left to revoke, which is a success without another audit entry
			for range 2 {
				status, body := post(t, handler.revokeToken, url.Values{"client_id": {clientID}, "token": {token}, "token_type_hint": {hint}})
				require.Equal(t, http.StatusOK, status, body)
				require.Equal(t, []auditlogs.Event{auditlogs.EventClientTokensRevoked}, auditLog.events)
				require.Equal(t, []auditlogs.Data{{"clientID": clientID, "clientName": "CLI"}}, auditLog.data)
			}

			for _, revoked := range []string{rotated, refreshToken} {
				status, body := refresh(t, revoked)
				require.Equal(t, http.StatusBadRequest, status)
				require.Equal(t, "invalid_grant", body["error"])
			}
			_, err := store.GetAccessTokenSession(t.Context(), provider.accessToken.AccessTokenSignature(t.Context(), accessToken), nil)
			require.ErrorIs(t, err, fosite.ErrNotFound)
			status, body := refresh(t, otherDevice)
			require.Equal(t, http.StatusOK, status, body)
		})
	}

	t.Run("token of another client stays valid", func(t *testing.T) {
		_, refreshToken, _ := startGrant(t, "foreign")
		auditLog := &fakeAuditLogger{}
		handler := &revocationHandler{provider: provider, auditLog: auditLog}

		status, body := post(t, handler.revokeToken, url.Values{"client_id": {otherClientID}, "token": {refreshToken}})
		require.Equal(t, http.StatusBadRequest, status)
		require.Equal(t, "invalid_grant", body["error"])
		require.Empty(t, auditLog.events)
		status, body = refresh(t, refreshToken)
		require.Equal(t, http.StatusOK, status, body)
	})

	t.Run("token of the client itself is not audited", func(t *testing.T) {
		request := newTestRequester("machine", clientID, ClientSubject(clientID), "")
		request.GetSession().SetExpiresAt(fosite.AccessToken, time.Now().UTC().Add(time.Hour))
		accessToken, signature, err := provider.accessToken.GenerateAccessToken(t.Context(), request)
		require.NoError(t, err)
		require.NoError(t, store.CreateAccessTokenSession(t.Context(), signature, request))
		auditLog := &fakeAuditLogger{}
		handler := &revocationHandler{provider: provider, auditLog: auditLog}

		status, body := post(t, handler.revokeToken, url.Values{"client_id": {clientID}, "token": {accessToken}})
		require.Equal(t, http.StatusOK, status, body)
		require.Empty(t, auditLog.events)
		_, err = store.GetAccessTokenSession(t.Context(), signature, nil)
		require.ErrorIs(t, err, fosite.ErrNotFound)
	})
}
