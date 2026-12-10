package oidc

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v4/jwk"
	"github.com/pocket-id/fosite"
	fositeoauth2 "github.com/pocket-id/fosite/handler/oauth2"
	fositejwt "github.com/pocket-id/fosite/token/jwt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/instanceid"
	"github.com/pocket-id/pocket-id/backend/internal/internaltoken"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/signingkey"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func newScopeTestRequester(clientID string, granted fosite.Arguments, audience fosite.Arguments) *fosite.Request {
	request := fosite.NewRequest()
	request.Client = Client{
		Client: model.Client{
			Base: model.Base{ID: clientID},
		},
	}
	request.GrantedScope = granted
	request.GrantedAudience = audience
	return request
}

func TestWithIdentityAudienceAddsIssuerForIdentityScopes(t *testing.T) {
	const issuer = "https://issuer.example.com"

	// A token granted an identity scope alongside a custom API also lists the issuer so it can be presented to /userinfo
	apiRequest := newScopeTestRequester("client-1",
		fosite.Arguments{"openid", "read:orders"},
		fosite.Arguments{"https://api.orders.example.com"},
	)
	assert.ElementsMatch(t,
		fosite.Arguments{"https://api.orders.example.com", issuer},
		withIdentityAudience(apiRequest, issuer).GetGrantedAudience(),
	)

	// A plain login token gains the issuer audience alongside the client it was bound to
	loginRequest := newScopeTestRequester("client-1",
		fosite.Arguments{"openid", "profile", "email"},
		fosite.Arguments{"client-1"},
	)
	assert.ElementsMatch(t,
		fosite.Arguments{"client-1", issuer},
		withIdentityAudience(loginRequest, issuer).GetGrantedAudience(),
	)
}

func TestWithIdentityAudienceLeavesNonIdentityTokensUntouched(t *testing.T) {
	const issuer = "https://issuer.example.com"

	// A token audienced only to a custom API with no identity scope never gains the issuer, so it cannot reach /userinfo
	apiOnly := newScopeTestRequester("client-1",
		fosite.Arguments{"read:orders"},
		fosite.Arguments{"https://api.orders.example.com"},
	)
	assert.Equal(t, fosite.Arguments{"https://api.orders.example.com"}, withIdentityAudience(apiOnly, issuer).GetGrantedAudience())

	// offline_access alone is not an identity scope, so it does not add the issuer either
	offlineOnly := newScopeTestRequester("client-1",
		fosite.Arguments{"offline_access", "read:orders"},
		fosite.Arguments{"https://api.orders.example.com"},
	)
	assert.Equal(t, fosite.Arguments{"https://api.orders.example.com"}, withIdentityAudience(offlineOnly, issuer).GetGrantedAudience())

	// An empty issuer disables the behavior entirely, leaving the audience untouched
	assert.Equal(t, fosite.Arguments{"client-1"}, withIdentityAudience(newScopeTestRequester("client-1", fosite.Arguments{"openid"}, fosite.Arguments{"client-1"}), "").GetGrantedAudience())
}

func TestAccessTokensAreSignedWithTheAlgorithmOfTheirAudience(t *testing.T) {
	const issuer = "https://issuer.example.com"
	db := testutils.NewDatabaseForTest(t)
	instanceID, err := instanceid.Load(t.Context(), db)
	require.NoError(t, err)
	key, err := signingkey.Load(t.Context(), db, &common.EnvConfigSchema{EncryptionKey: []byte("0123456789abcdef0123456789abcdef")}, instanceID)
	require.NoError(t, err)
	for i, api := range []struct {
		audience string
		alg      string
	}{
		{issuer + "/api", "HS256"},
		{"https://es384.example.com", "ES384"},
		{"https://default.example.com", ""},
	} {
		require.NoError(t, db.Table("apis").Create(map[string]any{
			"id":                       fmt.Sprintf("00000000-0000-0000-0000-00000000000%d", i),
			"created_at":               time.Now(),
			"name":                     api.audience,
			"audience":                 api.audience,
			"access_token_signing_alg": api.alg,
		}).Error)
	}

	internalKeys := internaltoken.NewKeysFromSecret([]byte("0123456789abcdef0123456789abcdef"))
	signer := &fositejwt.DefaultSigner{GetPrivateKey: func(context.Context) (any, error) {
		return accessTokenKeys(key.SigningKeys(), internalKeys)
	}}
	strategy := NewAccessTokenStrategy(&fositeoauth2.RFC9068JWTStrategy{
		DefaultJWTStrategy: &fositeoauth2.DefaultJWTStrategy{Signer: signer, Config: &fosite.Config{AccessTokenIssuer: issuer, AccessTokenLifespan: time.Hour}},
	}, issuer, db)

	// One session goes through every case, because a refresh reuses the session and its header
	session := NewEmptySession()
	session.Subject = "user-1"
	session.SetExpiresAt(fosite.AccessToken, time.Now().Add(time.Hour))
	cases := []struct {
		name      string
		clientAlg string
		scopes    fosite.Arguments
		audience  fosite.Arguments
		alg       string
	}{
		{"own API", "PS256", fosite.Arguments{"users:read"}, fosite.Arguments{issuer + "/api"}, "HS256"},
		{"own API and userinfo", "PS256", fosite.Arguments{"openid", "users:read"}, fosite.Arguments{issuer + "/api"}, "HS256"},
		{"API with its own algorithm", "PS256", fosite.Arguments{"read"}, fosite.Arguments{"https://es384.example.com"}, "ES384"},
		{"API listed twice", "PS256", fosite.Arguments{"read"}, fosite.Arguments{"https://es384.example.com", "https://es384.example.com"}, "ES384"},
		{"API on the default key", "PS256", fosite.Arguments{"read"}, fosite.Arguments{"https://default.example.com"}, "RS256"},
		{"client sign-in", "", fosite.Arguments{"openid"}, fosite.Arguments{"client-1"}, "RS256"},
		{"client sign-in with its own algorithm", "PS256", fosite.Arguments{"openid"}, fosite.Arguments{"client-1"}, "PS256"},
		{"client and API", "PS256", fosite.Arguments{"openid", "read"}, fosite.Arguments{"client-1", "https://es384.example.com"}, "RS256"},
		{"APIs with different algorithms", "PS256", fosite.Arguments{"users:read"}, fosite.Arguments{issuer + "/api", "https://es384.example.com"}, "RS256"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := newScopeTestRequester("client-1", tc.scopes, tc.audience)
			request.Client = Client{Client: model.Client{Base: model.Base{ID: "client-1"}, IDTokenSignedResponseAlg: tc.clientAlg}}
			request.Session = session

			token, _, err := strategy.GenerateAccessToken(t.Context(), request)
			require.NoError(t, err)
			decoded, err := signer.Decode(t.Context(), token)
			require.NoError(t, err)
			assert.Equal(t, tc.alg, decoded.Header["alg"])
		})
	}
}

func TestAccessTokenKeysLeaveTheSigningKeysUntouched(t *testing.T) {
	signingKeys := jwk.NewSet()
	_, err := accessTokenKeys(signingKeys, internaltoken.NewKeysFromSecret([]byte("0123456789abcdef0123456789abcdef")))
	require.NoError(t, err)

	// The shared set also signs ID tokens, which must never use the internal key
	assert.Equal(t, 0, signingKeys.Len())
}
