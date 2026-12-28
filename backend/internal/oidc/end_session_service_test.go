package oidc

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/url"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jws"
	"github.com/lestrrat-go/jwx/v4/jwt"
	"github.com/pocket-id/fosite/v2"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

// TestLogoutCallbackURL locks the post-logout redirect resolution that replaced the
// deleted callback_url_util helper. An attacker-supplied post_logout_redirect_uri must
// only be honored when it exactly matches one the client registered, otherwise logout
// would be an open redirect.
func TestLogoutCallbackURL(t *testing.T) {
	noURLs := &model.Client{ID: "c"}
	withURLs := &model.Client{ID: "c", LogoutCallbackURLs: datatype.StringList{
		"https://app.example/logout",
		"https://app.example/logout2",
		"https://*.example/logout",
	}}

	t.Run("no configured logout URLs yields no callback", func(t *testing.T) {
		got, err := logoutCallbackURL(noURLs, "https://app.example/logout")
		require.NoError(t, err)
		require.Empty(t, got)
	})

	t.Run("empty input yields no callback even with registered URLs", func(t *testing.T) {
		got, err := logoutCallbackURL(withURLs, "")
		require.NoError(t, err)
		require.Empty(t, got)
	})

	t.Run("exact match is honored", func(t *testing.T) {
		got, err := logoutCallbackURL(withURLs, "https://app.example/logout2")
		require.NoError(t, err)
		require.Equal(t, "https://app.example/logout2", got)
	})

	t.Run("wildcard match is honored with the requested URL", func(t *testing.T) {
		got, err := logoutCallbackURL(withURLs, "https://tenant.example/logout")
		require.NoError(t, err)
		require.Equal(t, "https://tenant.example/logout", got)
	})

	t.Run("unregistered URL is rejected (no open redirect)", func(t *testing.T) {
		_, err := logoutCallbackURL(withURLs, "https://evil.example/steal")
		require.True(t, apperror.IsCode(err, apperror.CodeOidcInvalidCallbackURL))
	})
}

func TestAppendStateToURL(t *testing.T) {
	require.Equal(t, "https://app.example/cb", appendStateToURL("https://app.example/cb", ""))
	require.Equal(t, "https://app.example/cb?state=xyz", appendStateToURL("https://app.example/cb", "xyz"))

	got := appendStateToURL("https://app.example/cb?foo=bar", "xyz")
	parsed, err := url.Parse(got)
	require.NoError(t, err)
	require.Equal(t, "bar", parsed.Query().Get("foo"))
	require.Equal(t, "xyz", parsed.Query().Get("state"))
}

// TestEndSessionService exercises the RP-initiated logout validation and the session
// revocation it triggers. The ID token hint must be a valid, first-party token whose
// subject identifies the logged-out user and whose audience matches the client; only then
// is the client's registered post-logout URL returned and the user/client sessions revoked.
func TestEndSessionService(t *testing.T) {
	const (
		baseURL  = "https://issuer.example.com"
		userID   = "user-1"
		clientID = "client-1"
		jti      = "id-token-jti"
	)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	signer := testTokenSigner{key: key}

	type tokenOptions struct {
		issuer      string
		subject     string
		audience    string
		jti         string
		omitSubject bool
		omitJTI     bool
		omitAud     bool
		omitType    bool
	}
	signToken := func(t *testing.T, opts tokenOptions) string {
		t.Helper()
		builder := jwt.NewBuilder().IssuedAt(time.Now())
		if opts.issuer != "" {
			builder = builder.Issuer(opts.issuer)
		}
		if !opts.omitSubject {
			builder = builder.Subject(opts.subject)
		}
		if !opts.omitAud {
			builder = builder.Audience([]string{opts.audience})
		}
		if !opts.omitJTI {
			builder = builder.JwtID(opts.jti)
		}
		if !opts.omitType {
			builder = builder.Claim(common.TokenTypeClaim, IDTokenType)
		}
		token, err := builder.Build()
		require.NoError(t, err)
		// ID tokens carry the key ID, which selects the verification key
		headers := jws.NewHeaders()
		require.NoError(t, headers.Set(jws.KeyIDKey, "test-key-id"))
		signed, err := jwt.Sign(token, jwt.WithKey(jwa.ES256(), key, jws.WithProtectedHeaders(headers)))
		require.NoError(t, err)
		return string(signed)
	}

	newService := func(t *testing.T) (*endSessionService, *Store) {
		t.Helper()
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, db.Create(&model.Client{
			ID:                 clientID,
			Name:               "Test Client",
			LogoutCallbackURLs: datatype.StringList{"https://app.example/logout"},
		}).Error)
		require.NoError(t, db.Create(&model.User{ID: userID, Username: "tim"}).Error)
		require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID}).Error)
		store := NewStore(db, nil)
		return newEndSessionService(db, store, signer, baseURL, cimdPolicy{}), store
	}

	validToken := tokenOptions{issuer: baseURL, subject: userID, audience: clientID, jti: jti}

	t.Run("missing id_token_hint is rejected", func(t *testing.T) {
		service, _ := newService(t)
		_, err := service.resolve(t.Context(), dto.OidcLogoutDto{}, userID)
		require.True(t, apperror.IsCode(err, apperror.CodeInvalidToken))
	})

	t.Run("malformed id_token_hint is rejected", func(t *testing.T) {
		service, _ := newService(t)
		_, err := service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: "not-a-jwt"}, userID)
		require.True(t, apperror.IsCode(err, apperror.CodeInvalidToken))
	})

	t.Run("token signed by a foreign key is rejected", func(t *testing.T) {
		service, _ := newService(t)
		otherKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)
		token, err := jwt.NewBuilder().
			Issuer(baseURL).Subject(userID).Audience([]string{clientID}).JwtID(jti).IssuedAt(time.Now()).Build()
		require.NoError(t, err)
		// The token names the instance's key ID, so only the signature tells it apart
		headers := jws.NewHeaders()
		require.NoError(t, headers.Set(jws.KeyIDKey, "test-key-id"))
		signed, err := jwt.Sign(token, jwt.WithKey(jwa.ES256(), otherKey, jws.WithProtectedHeaders(headers)))
		require.NoError(t, err)

		_, err = service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: string(signed)}, userID)
		require.True(t, apperror.IsCode(err, apperror.CodeInvalidToken))
	})

	t.Run("non-ID token (missing type claim) is rejected as id_token_hint", func(t *testing.T) {
		// A first-party JWT access token of the same user/client (signed with the same key) must
		// not be accepted as an id_token_hint; only genuine ID tokens carry the type claim.
		service, _ := newService(t)
		token := signToken(t, tokenOptions{issuer: baseURL, subject: userID, audience: clientID, jti: jti, omitType: true})
		_, err := service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: token}, userID)
		require.True(t, apperror.IsCode(err, apperror.CodeInvalidToken))
	})

	t.Run("subject not matching the logged-in user is rejected", func(t *testing.T) {
		service, _ := newService(t)
		token := signToken(t, tokenOptions{issuer: baseURL, subject: "someone-else", audience: clientID, jti: jti})
		_, err := service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: token}, userID)
		require.True(t, apperror.IsCode(err, apperror.CodeInvalidToken))
	})

	t.Run("client_id parameter not matching the token audience is rejected", func(t *testing.T) {
		service, _ := newService(t)
		token := signToken(t, validToken)
		_, err := service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: token, ClientId: "different-client"}, userID)
		require.True(t, apperror.IsCode(err, apperror.CodeClientIDNotMatching))
	})

	t.Run("user that never authorized the client is rejected", func(t *testing.T) {
		service, _ := newService(t)
		// A valid token for a user that has no authorization record for the client.
		token := signToken(t, tokenOptions{issuer: baseURL, subject: "ghost-user", audience: clientID, jti: jti})
		_, err := service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: token}, "ghost-user")
		require.True(t, apperror.IsCode(err, apperror.CodeOidcMissingAuthorization))
	})

	t.Run("a disabled client is rejected", func(t *testing.T) {
		service, _ := newService(t)
		require.NoError(t, service.db.Model(&model.Client{}).Where("id = ?", clientID).Update("disabled", true).Error)
		token := signToken(t, validToken)
		_, err := service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: token}, "")
		require.True(t, apperror.IsCode(err, apperror.CodeClientDisabled))
	})

	t.Run("a metadata document client is rejected once it is off the allowlist", func(t *testing.T) {
		service, _ := newService(t)
		allowlist := []string{clientID}
		service.cimdPolicy.getURLAllowlist = func() []string { return allowlist }
		require.NoError(t, service.db.Model(&model.Client{}).Where("id = ?", clientID).Update("client_type", model.ClientTypeCIMD).Error)
		token := signToken(t, validToken)

		_, err := service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: token}, "")
		require.NoError(t, err)

		allowlist = nil
		_, err = service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: token}, "")
		require.True(t, apperror.IsCode(err, apperror.CodeClientDisabled))
	})

	t.Run("a metadata document client is named by its host", func(t *testing.T) {
		const documentURL = "https://app.example/client.json"
		service, _ := newService(t)
		service.cimdPolicy.getURLAllowlist = func() []string { return []string{documentURL} }
		require.NoError(t, service.db.Create(&model.Client{ID: documentURL, Name: "Trusted App", ClientType: model.ClientTypeCIMD}).Error)
		require.NoError(t, service.db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: documentURL}).Error)

		token := signToken(t, tokenOptions{issuer: baseURL, subject: userID, audience: documentURL, jti: jti})
		req, err := service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: token}, userID)
		require.NoError(t, err)
		require.Equal(t, "app.example", req.clientName)
	})

	t.Run("unregistered post_logout_redirect_uri is rejected", func(t *testing.T) {
		service, _ := newService(t)
		token := signToken(t, validToken)
		_, err := service.resolve(t.Context(), dto.OidcLogoutDto{
			IdTokenHint:           token,
			PostLogoutRedirectUri: "https://evil.example/steal",
		}, userID)
		require.True(t, apperror.IsCode(err, apperror.CodeOidcInvalidCallbackURL))
	})

	t.Run("valid logout revokes the sessions", func(t *testing.T) {
		service, store := newService(t)

		// Seed an active refresh/access token pair tied to this user, client and ID token.
		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "rt-sig", "at-sig", newTestRequester("logout-req", clientID, userID, jti)))
		require.NoError(t, store.CreateAccessTokenSession(t.Context(), "at-sig", newTestRequester("logout-req", clientID, userID, jti)))

		token := signToken(t, validToken)
		req, err := service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: token}, userID)
		require.NoError(t, err)
		require.NoError(t, service.revokeClientGrant(t.Context(), req))

		var refresh OAuth2Session
		require.NoError(t, service.db.First(&refresh, "kind = ? AND key = ?", sessionKindRefreshToken, sessionKey("rt-sig")).Error)
		require.False(t, refresh.Active, "refresh token must be revoked on logout")

		var accessCount int64
		require.NoError(t, service.db.Model(&OAuth2Session{}).
			Where("kind = ? AND key = ?", sessionKindAccessToken, sessionKey("at-sig")).
			Count(&accessCount).Error)
		require.Zero(t, accessCount, "access token must be deleted on logout")
	})

	t.Run("valid logout revokes only the session matching the id_token_hint", func(t *testing.T) {
		service, store := newService(t)

		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "rt-matching", "at-matching", newTestRequester("matching-req", clientID, userID, jti)))
		require.NoError(t, store.CreateAccessTokenSession(t.Context(), "at-matching", newTestRequester("matching-req", clientID, userID, jti)))
		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "rt-other", "at-other", newTestRequester("other-req", clientID, userID, "other-id-token-jti")))
		require.NoError(t, store.CreateAccessTokenSession(t.Context(), "at-other", newTestRequester("other-req", clientID, userID, "other-id-token-jti")))

		token := signToken(t, validToken)
		req, err := service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: token}, userID)
		require.NoError(t, err)
		require.NoError(t, service.revokeClientGrant(t.Context(), req))

		var matchingRefresh OAuth2Session
		require.NoError(t, service.db.First(&matchingRefresh, "kind = ? AND key = ?", sessionKindRefreshToken, sessionKey("rt-matching")).Error)
		require.False(t, matchingRefresh.Active, "refresh token matching id_token_hint must be revoked on logout")

		var otherRefresh OAuth2Session
		require.NoError(t, service.db.First(&otherRefresh, "kind = ? AND key = ?", sessionKindRefreshToken, sessionKey("rt-other")).Error)
		require.True(t, otherRefresh.Active, "unrelated refresh token for the same user/client must remain active")

		var matchingAccessCount int64
		require.NoError(t, service.db.Model(&OAuth2Session{}).
			Where("kind = ? AND key = ?", sessionKindAccessToken, sessionKey("at-matching")).
			Count(&matchingAccessCount).Error)
		require.Zero(t, matchingAccessCount, "access token matching id_token_hint must be deleted on logout")

		var otherAccessCount int64
		require.NoError(t, service.db.Model(&OAuth2Session{}).
			Where("kind = ? AND key = ?", sessionKindAccessToken, sessionKey("at-other")).
			Count(&otherAccessCount).Error)
		require.Equal(t, int64(1), otherAccessCount, "unrelated access token for the same user/client must remain active")
	})

	t.Run("valid logout without UI session derives the user from id_token_hint", func(t *testing.T) {
		service, store := newService(t)

		// The OP browser session is absent, but the ID token hint still identifies the
		// End-User and RP session that should be logged out.
		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "rt-no-session", "at-no-session", newTestRequester("logout-req", clientID, userID, jti)))
		require.NoError(t, store.CreateAccessTokenSession(t.Context(), "at-no-session", newTestRequester("logout-req", clientID, userID, jti)))

		token := signToken(t, validToken)
		req, err := service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: token}, "")
		require.NoError(t, err)
		require.NoError(t, service.revokeClientGrant(t.Context(), req))

		var refresh OAuth2Session
		require.NoError(t, service.db.First(&refresh, "kind = ? AND key = ?", sessionKindRefreshToken, sessionKey("rt-no-session")).Error)
		require.False(t, refresh.Active, "refresh token must be revoked on logout")

		var accessCount int64
		require.NoError(t, service.db.Model(&OAuth2Session{}).
			Where("kind = ? AND key = ?", sessionKindAccessToken, sessionKey("at-no-session")).
			Count(&accessCount).Error)
		require.Zero(t, accessCount, "access token must be deleted on logout")
	})

	t.Run("valid logout honors a registered post_logout_redirect_uri", func(t *testing.T) {
		service, _ := newService(t)
		token := signToken(t, validToken)
		req, err := service.resolve(t.Context(), dto.OidcLogoutDto{
			IdTokenHint:           token,
			PostLogoutRedirectUri: "https://app.example/logout",
		}, userID)
		require.NoError(t, err)
		require.Equal(t, "https://app.example/logout", req.callbackURL)
	})

	t.Run("valid logout keeps the client's offline_access grant", func(t *testing.T) {
		service, store := newService(t)
		requester := newTestRequester("offline-req", clientID, userID, jti).(*fosite.Request)
		requester.GrantedScope = append(requester.GrantedScope, "offline_access")
		require.NoError(t, store.CreateRefreshTokenSession(t.Context(), "rt-offline", "", requester))

		req, err := service.resolve(t.Context(), dto.OidcLogoutDto{IdTokenHint: signToken(t, validToken)}, userID)
		require.NoError(t, err)
		require.NoError(t, service.revokeClientGrant(t.Context(), req))

		var refresh OAuth2Session
		require.NoError(t, service.db.First(&refresh, "kind = ? AND key = ?", sessionKindRefreshToken, sessionKey("rt-offline")).Error)
		require.True(t, refresh.Active)
	})
}
