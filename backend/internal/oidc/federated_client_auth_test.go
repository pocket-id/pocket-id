package oidc

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lestrrat-go/jwx/v4/jwa"
	"github.com/lestrrat-go/jwx/v4/jwk"
	"github.com/lestrrat-go/jwx/v4/jwt"
	"github.com/pocket-id/fosite/v2"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/model"
	jwkutils "github.com/pocket-id/pocket-id/backend/internal/utils/jwk"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

type fakeFederatedStore struct {
	client fosite.Client
	jtis   map[string]time.Time
}

func (f *fakeFederatedStore) GetClient(_ context.Context, id string) (fosite.Client, error) {
	if f.client == nil || f.client.GetID() != id {
		return nil, fosite.ErrNotFound
	}
	return f.client, nil
}

func (f *fakeFederatedStore) ClientAssertionJWTValid(_ context.Context, jti string) error {
	if exp, ok := f.jtis[jti]; ok && exp.After(time.Now()) {
		return fosite.ErrJTIKnown
	}
	return nil
}

func (f *fakeFederatedStore) SetClientAssertionJWT(_ context.Context, jti string, exp time.Time) error {
	f.jtis[jti] = exp
	return nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func newJWKSetHTTPClient(t *testing.T, set jwk.Set) *http.Client {
	t.Helper()

	client, _ := newCountingJWKSetHTTPClient(t, set, false)
	return client
}

func newCountingJWKSetHTTPClient(t *testing.T, set jwk.Set, failAfterFirst bool) (*http.Client, *atomic.Int64) {
	t.Helper()

	raw, err := json.Marshal(set)
	require.NoError(t, err)

	var requests atomic.Int64
	return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if failAfterFirst && requests.Load() > 0 {
			return nil, errors.New("jwks endpoint unavailable")
		}
		requests.Add(1)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(string(raw))),
			Request:    req,
		}, nil
	})}, &requests
}

// TestFederatedClientAuthenticatorAssertionValidation covers federated client assertions
// issued by providers that may cache and reuse tokens until their exp claim.
func TestFederatedClientAuthenticatorAssertionValidation(t *testing.T) {
	signingKey, err := jwkutils.GenerateKey(jwa.RS256().String(), "")
	require.NoError(t, err)
	signingAlg, ok := signingKey.Algorithm()
	require.True(t, ok)

	publicKey, err := signingKey.PublicKey()
	require.NoError(t, err)
	jwks := jwk.NewSet()
	require.NoError(t, jwks.AddKey(publicKey))

	const (
		issuer   = "https://idp.example.com"
		clientID = "federated-client"
		audience = "https://pocket-id.example.com"
		jwksURL  = "https://idp.example.com/jwks.json"
	)

	newAuthenticator := func(t *testing.T, replayProtection bool) (*federatedClientAuthenticator, *fakeFederatedStore) {
		t.Helper()
		store := &fakeFederatedStore{
			client: Client{Client: model.Client{
				ID:   clientID,
				Name: "Federated Client",
				Credentials: model.ClientCredentials{
					FederatedIdentities: []model.ClientFederatedIdentity{{
						Issuer:           issuer,
						JWKS:             jwksURL,
						ReplayProtection: replayProtection,
					}},
				},
			}},
			jtis: map[string]time.Time{},
		}
		authenticator, err := newFederatedClientAuthenticator(t.Context(), store, newJWKSetHTTPClient(t, jwks), audience)
		require.NoError(t, err)
		return authenticator, store
	}

	signAssertion := func(t *testing.T, mutate func(b *jwt.Builder) *jwt.Builder) string {
		t.Helper()
		builder := jwt.NewBuilder().
			Issuer(issuer).
			Subject(clientID).
			Audience([]string{audience}).
			IssuedAt(time.Now())
		token, err := mutate(builder).Build()
		require.NoError(t, err)
		signed, err := jwt.Sign(token, jwt.WithKey(signingAlg, signingKey))
		require.NoError(t, err)
		return string(signed)
	}

	t.Run("unreachable database does not make the client invalid", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		sqlDB, err := db.DB()
		require.NoError(t, err)
		require.NoError(t, sqlDB.Close())
		authenticator, err := newFederatedClientAuthenticator(t.Context(), NewStore(db, nil), newJWKSetHTTPClient(t, jwks), audience)
		require.NoError(t, err)

		_, err = authenticator.authenticateAssertion(t.Context(), signAssertion(t, func(b *jwt.Builder) *jwt.Builder { return b }), clientID)
		require.ErrorIs(t, err, fosite.ErrTemporarilyUnavailable)
	})

	t.Run("valid assertion with jti authenticates once when replay protection is enabled", func(t *testing.T) {
		authenticator, _ := newAuthenticator(t, true)
		assertion := signAssertion(t, func(b *jwt.Builder) *jwt.Builder {
			return b.JwtID("replay-protected-token").Expiration(time.Now().Add(5 * time.Minute))
		})

		client, err := authenticator.authenticateAssertion(t.Context(), assertion, clientID)
		require.NoError(t, err)
		require.Equal(t, clientID, client.GetID())

		_, err = authenticator.authenticateAssertion(t.Context(), assertion, clientID)
		require.ErrorIs(t, err, fosite.ErrInvalidClient)
	})

	t.Run("jti is remembered for as long as the clock skew keeps the expired assertion valid", func(t *testing.T) {
		authenticator, store := newAuthenticator(t, true)
		assertion := signAssertion(t, func(b *jwt.Builder) *jwt.Builder {
			return b.JwtID("just-expired-token").Expiration(time.Now().Add(-10 * time.Second))
		})

		_, err := authenticator.authenticateAssertion(t.Context(), assertion, clientID)
		require.NoError(t, err)
		require.True(t, store.jtis["just-expired-token"].After(time.Now()))
	})

	t.Run("valid assertion with jti can be reused when replay protection is disabled", func(t *testing.T) {
		authenticator, store := newAuthenticator(t, false)
		assertion := signAssertion(t, func(b *jwt.Builder) *jwt.Builder {
			return b.JwtID("cached-provider-token").Expiration(time.Now().Add(5 * time.Minute))
		})

		client, err := authenticator.authenticateAssertion(t.Context(), assertion, clientID)
		require.NoError(t, err)
		require.Equal(t, clientID, client.GetID())

		client, err = authenticator.authenticateAssertion(t.Context(), assertion, clientID)
		require.NoError(t, err)
		require.Equal(t, clientID, client.GetID())
		require.Empty(t, store.jtis)
	})

	t.Run("oversized assertion is rejected", func(t *testing.T) {
		authenticator, _ := newAuthenticator(t, false)
		signPadded := func(padding int) string {
			return signAssertion(t, func(b *jwt.Builder) *jwt.Builder {
				return b.Expiration(time.Now().Add(5*time.Minute)).Claim("padding", strings.Repeat("a", padding))
			})
		}

		client, err := authenticator.authenticateAssertion(t.Context(), signPadded(maxClientAssertionLength/2), clientID)
		require.NoError(t, err)
		require.Equal(t, clientID, client.GetID())

		// Valid apart from its length, so only the length check rejects it
		_, err = authenticator.authenticateAssertion(t.Context(), signPadded(maxClientAssertionLength), clientID)
		require.ErrorIs(t, err, fosite.ErrInvalidClient)
	})

	t.Run("assertion with a wrong key gets the same answer whether or not the client trusts its issuer and subject", func(t *testing.T) {
		authenticator, _ := newAuthenticator(t, true)
		unrelatedKey, err := jwkutils.GenerateKey(jwa.RS256().String(), "")
		require.NoError(t, err)

		answerFor := func(assertionIssuer, subject string) string {
			token, err := jwt.NewBuilder().Issuer(assertionIssuer).Subject(subject).Build()
			require.NoError(t, err)
			assertion, err := jwt.Sign(token, jwt.WithKey(jwa.RS256(), unrelatedKey))
			require.NoError(t, err)

			_, err = authenticator.authenticateAssertion(t.Context(), string(assertion), clientID)
			require.ErrorIs(t, err, fosite.ErrInvalidClient)
			return fosite.ErrorToRFC6749Error(err).GetDescription()
		}

		trustedAnswer := answerFor(issuer, clientID)
		require.Equal(t, trustedAnswer, answerFor("https://untrusted-idp.example.com", clientID))
		require.Equal(t, trustedAnswer, answerFor(issuer, "untrusted-subject"))
	})

	t.Run("assertion without exp is rejected", func(t *testing.T) {
		authenticator, _ := newAuthenticator(t, true)
		assertion := signAssertion(t, func(b *jwt.Builder) *jwt.Builder {
			return b.JwtID("jti-no-exp")
		})
		_, err := authenticator.authenticateAssertion(t.Context(), assertion, clientID)
		require.ErrorIs(t, err, fosite.ErrInvalidClient)
	})

	t.Run("assertion that expires after the year 9999 is rejected and not remembered", func(t *testing.T) {
		authenticator, store := newAuthenticator(t, true)
		assertion := signAssertion(t, func(b *jwt.Builder) *jwt.Builder {
			return b.JwtID("far-future-token").Expiration(time.Unix(253402300800, 0))
		})
		_, err := authenticator.authenticateAssertion(t.Context(), assertion, clientID)
		require.ErrorIs(t, err, fosite.ErrInvalidClient)
		require.Empty(t, store.jtis)
	})

	t.Run("assertion without jti is rejected when replay protection is enabled", func(t *testing.T) {
		authenticator, _ := newAuthenticator(t, true)
		assertion := signAssertion(t, func(b *jwt.Builder) *jwt.Builder {
			return b.Expiration(time.Now().Add(5 * time.Minute))
		})
		_, err := authenticator.authenticateAssertion(t.Context(), assertion, clientID)
		require.ErrorIs(t, err, fosite.ErrInvalidClient)
	})

	t.Run("assertion without jti authenticates when replay protection is disabled", func(t *testing.T) {
		authenticator, store := newAuthenticator(t, false)
		assertion := signAssertion(t, func(b *jwt.Builder) *jwt.Builder {
			return b.Expiration(time.Now().Add(5 * time.Minute))
		})
		client, err := authenticator.authenticateAssertion(t.Context(), assertion, clientID)
		require.NoError(t, err)
		require.Equal(t, clientID, client.GetID())
		require.Empty(t, store.jtis)
	})
}

func TestFederatedClientAuthenticatorAllowsConfiguredSubjectDifferentFromClientID(t *testing.T) {
	signingKey, err := jwkutils.GenerateKey(jwa.RS256().String(), "")
	require.NoError(t, err)
	signingAlg, ok := signingKey.Algorithm()
	require.True(t, ok)

	publicKey, err := signingKey.PublicKey()
	require.NoError(t, err)
	jwks := jwk.NewSet()
	require.NoError(t, jwks.AddKey(publicKey))

	const (
		issuer   = "https://idp.example.com"
		clientID = "pocket-id-client"
		subject  = "external-workload-subject"
		audience = "api://pocket-id"
		jwksURL  = "https://idp.example.com/jwks.json"
	)

	store := &fakeFederatedStore{
		client: Client{Client: model.Client{
			ID:   clientID,
			Name: "Federated Client",
			Credentials: model.ClientCredentials{
				FederatedIdentities: []model.ClientFederatedIdentity{{
					Issuer:   issuer,
					Subject:  subject,
					Audience: audience,
					JWKS:     jwksURL,
				}},
			},
		}},
		jtis: map[string]time.Time{},
	}
	authenticator, err := newFederatedClientAuthenticator(t.Context(), store, newJWKSetHTTPClient(t, jwks), "unused-default-audience")
	require.NoError(t, err)

	token, err := jwt.NewBuilder().
		Issuer(issuer).
		Subject(subject).
		Audience([]string{audience}).
		IssuedAt(time.Now()).
		Expiration(time.Now().Add(5 * time.Minute)).
		JwtID("jti-custom-subject").
		Build()
	require.NoError(t, err)
	assertion, err := jwt.Sign(token, jwt.WithKey(signingAlg, signingKey))
	require.NoError(t, err)

	client, err := authenticator.authenticateAssertion(t.Context(), string(assertion), clientID)
	require.NoError(t, err)
	require.Equal(t, clientID, client.GetID())
}

func TestFederatedClientAuthenticatorSelectsIdentityBySubject(t *testing.T) {
	const (
		issuer   = "https://ci.example.com"
		clientID = "federated-client"
		audience = "https://pocket-id.example.com"
	)

	// Every identity has its own key, so an assertion is only accepted when it is verified against the identity of its own subject
	generateIdentity := func(subject string) (jwk.Key, model.ClientFederatedIdentity) {
		signingKey, err := jwkutils.GenerateKey(jwa.ES256().String(), "")
		require.NoError(t, err)
		publicKey, err := signingKey.PublicKey()
		require.NoError(t, err)
		encoded, err := json.Marshal(publicKey)
		require.NoError(t, err)
		return signingKey, model.ClientFederatedIdentity{Issuer: issuer, Subject: subject, PublicKeys: []json.RawMessage{encoded}}
	}
	firstKey, firstIdentity := generateIdentity("job:first")
	secondKey, secondIdentity := generateIdentity("job:second")
	defaultKey, defaultIdentity := generateIdentity("")

	store := &fakeFederatedStore{
		client: Client{Client: model.Client{
			ID: clientID,
			Credentials: model.ClientCredentials{
				FederatedIdentities: []model.ClientFederatedIdentity{firstIdentity, secondIdentity, defaultIdentity},
			},
		}},
	}
	authenticator, err := newFederatedClientAuthenticator(t.Context(), store, nil, audience)
	require.NoError(t, err)

	authenticate := func(subject string, signingKey jwk.Key) error {
		token, err := jwt.NewBuilder().
			Issuer(issuer).
			Subject(subject).
			Audience([]string{audience}).
			Expiration(time.Now().Add(5 * time.Minute)).
			Build()
		require.NoError(t, err)
		assertion, err := jwt.Sign(token, jwt.WithKey(jwa.ES256(), signingKey))
		require.NoError(t, err)

		_, err = authenticator.authenticateAssertion(t.Context(), string(assertion), clientID)
		return err
	}

	require.NoError(t, authenticate("job:first", firstKey))
	require.NoError(t, authenticate("job:second", secondKey))
	require.NoError(t, authenticate(clientID, defaultKey))

	require.ErrorIs(t, authenticate("job:unknown", firstKey), fosite.ErrInvalidClient)
	require.ErrorIs(t, authenticate("job:second", firstKey), fosite.ErrInvalidClient)
}

func TestFederatedClientAuthenticatorCachesJWKS(t *testing.T) {
	signingKey, err := jwkutils.GenerateKey(jwa.RS256().String(), "")
	require.NoError(t, err)
	signingAlg, ok := signingKey.Algorithm()
	require.True(t, ok)

	publicKey, err := signingKey.PublicKey()
	require.NoError(t, err)
	jwks := jwk.NewSet()
	require.NoError(t, jwks.AddKey(publicKey))

	const (
		issuer   = "https://idp.example.com"
		clientID = "federated-client"
		audience = "https://pocket-id.example.com"
		jwksURL  = "https://idp.example.com/jwks.json"
	)

	httpClient, requests := newCountingJWKSetHTTPClient(t, jwks, true)
	store := &fakeFederatedStore{
		client: Client{Client: model.Client{
			ID:   clientID,
			Name: "Federated Client",
			Credentials: model.ClientCredentials{
				FederatedIdentities: []model.ClientFederatedIdentity{{
					Issuer: issuer,
					JWKS:   jwksURL,
				}},
			},
		}},
		jtis: map[string]time.Time{},
	}
	authenticator, err := newFederatedClientAuthenticator(t.Context(), store, httpClient, audience)
	require.NoError(t, err)

	signAssertion := func(t *testing.T, jti string) string {
		t.Helper()
		token, err := jwt.NewBuilder().
			Issuer(issuer).
			Subject(clientID).
			Audience([]string{audience}).
			IssuedAt(time.Now()).
			Expiration(time.Now().Add(5 * time.Minute)).
			JwtID(jti).
			Build()
		require.NoError(t, err)
		signed, err := jwt.Sign(token, jwt.WithKey(signingAlg, signingKey))
		require.NoError(t, err)
		return string(signed)
	}

	client, err := authenticator.authenticateAssertion(t.Context(), signAssertion(t, "jti-cache-1"), clientID)
	require.NoError(t, err)
	require.Equal(t, clientID, client.GetID())

	client, err = authenticator.authenticateAssertion(t.Context(), signAssertion(t, "jti-cache-2"), clientID)
	require.NoError(t, err)
	require.Equal(t, clientID, client.GetID())
	require.EqualValues(t, 1, requests.Load())
}

func TestFederatedClientAuthenticatorFetchesJWKSAgainAfterFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		working := newJWKSetHTTPClient(t, jwk.NewSet())
		failed := false
		client := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			if !failed {
				failed = true
				return nil, errors.New("jwks endpoint unavailable")
			}
			// A slow response still has to arrive
			time.Sleep(29 * time.Second)
			return working.Transport.RoundTrip(req)
		})}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		authenticator, err := newFederatedClientAuthenticator(ctx, &fakeFederatedStore{}, client, "https://pocket-id.example.com")
		require.NoError(t, err)

		_, err = authenticator.fetchJWKSet(ctx, "https://idp.example.com/jwks.json")
		require.Error(t, err)
		_, err = authenticator.fetchJWKSet(ctx, "https://idp.example.com/jwks.json")
		require.NoError(t, err)
	})
}

func TestFederatedClientAuthenticatorConfiguredPublicKeys(t *testing.T) {
	const (
		issuer   = "https://agent.example.com"
		clientID = "federated-client"
		audience = "https://pocket-id.example.com"
	)

	generateKeyPair := func(t *testing.T) (jwk.Key, json.RawMessage) {
		t.Helper()

		signingKey, err := jwkutils.GenerateKey(jwa.ES256().String(), "")
		require.NoError(t, err)
		publicKey, err := signingKey.PublicKey()
		require.NoError(t, err)
		encoded, err := json.Marshal(publicKey)
		require.NoError(t, err)

		return signingKey, encoded
	}

	// The JWKS endpoint must never be called when public keys are configured
	failingHTTPClient := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("no JWKS request is expected")
	})}

	newAuthenticator := func(t *testing.T, identity model.ClientFederatedIdentity) *federatedClientAuthenticator {
		t.Helper()

		store := &fakeFederatedStore{
			client: Client{Client: model.Client{
				ID:          clientID,
				Name:        "Federated Client",
				Credentials: model.ClientCredentials{FederatedIdentities: []model.ClientFederatedIdentity{identity}},
			}},
			jtis: map[string]time.Time{},
		}
		authenticator, err := newFederatedClientAuthenticator(t.Context(), store, failingHTTPClient, audience)
		require.NoError(t, err)
		return authenticator
	}

	signAssertion := func(t *testing.T, signingKey jwk.Key) string {
		t.Helper()

		token, err := jwt.NewBuilder().
			Issuer(issuer).
			Subject(clientID).
			Audience([]string{audience}).
			IssuedAt(time.Now()).
			Expiration(time.Now().Add(5 * time.Minute)).
			Build()
		require.NoError(t, err)

		alg, ok := signingKey.Algorithm()
		require.True(t, ok)
		signed, err := jwt.Sign(token, jwt.WithKey(alg, signingKey))
		require.NoError(t, err)
		return string(signed)
	}

	t.Run("authenticates with a configured public key", func(t *testing.T) {
		signingKey, publicKey := generateKeyPair(t)
		authenticator := newAuthenticator(t, model.ClientFederatedIdentity{
			Issuer:     issuer,
			PublicKeys: []json.RawMessage{publicKey},
		})

		client, err := authenticator.authenticateAssertion(t.Context(), signAssertion(t, signingKey), clientID)
		require.NoError(t, err)
		require.Equal(t, clientID, client.GetID())
	})

	t.Run("selects the key matching the assertion", func(t *testing.T) {
		_, firstPublicKey := generateKeyPair(t)
		secondSigningKey, secondPublicKey := generateKeyPair(t)
		authenticator := newAuthenticator(t, model.ClientFederatedIdentity{
			Issuer:     issuer,
			PublicKeys: []json.RawMessage{firstPublicKey, secondPublicKey},
		})

		client, err := authenticator.authenticateAssertion(t.Context(), signAssertion(t, secondSigningKey), clientID)
		require.NoError(t, err)
		require.Equal(t, clientID, client.GetID())
	})

	t.Run("rejects an assertion signed by an unknown key", func(t *testing.T) {
		_, publicKey := generateKeyPair(t)
		otherSigningKey, _ := generateKeyPair(t)
		authenticator := newAuthenticator(t, model.ClientFederatedIdentity{
			Issuer:     issuer,
			PublicKeys: []json.RawMessage{publicKey},
		})

		_, err := authenticator.authenticateAssertion(t.Context(), signAssertion(t, otherSigningKey), clientID)
		require.ErrorIs(t, err, fosite.ErrInvalidClient)
	})

	t.Run("keys that cannot be loaded get the same answer as an unknown key", func(t *testing.T) {
		signingKey, publicKey := generateKeyPair(t)
		otherSigningKey, _ := generateKeyPair(t)

		_, unknownKeyErr := newAuthenticator(t, model.ClientFederatedIdentity{
			Issuer:     issuer,
			PublicKeys: []json.RawMessage{publicKey},
		}).authenticateAssertion(t.Context(), signAssertion(t, otherSigningKey), clientID)
		require.ErrorIs(t, unknownKeyErr, fosite.ErrInvalidClient)

		_, unloadableKeysErr := newAuthenticator(t, model.ClientFederatedIdentity{
			Issuer:     issuer,
			PublicKeys: []json.RawMessage{json.RawMessage(`{"kty":"invalid"}`)},
		}).authenticateAssertion(t.Context(), signAssertion(t, signingKey), clientID)
		require.ErrorIs(t, unloadableKeysErr, fosite.ErrInvalidClient)

		require.Equal(t, fosite.ErrorToRFC6749Error(unknownKeyErr).GetDescription(), fosite.ErrorToRFC6749Error(unloadableKeysErr).GetDescription())
	})

	t.Run("refuses an RSA key that takes long to verify with", func(t *testing.T) {
		signingKey, _ := generateKeyPair(t)
		require.NoError(t, signingKey.Set(jwk.KeyIDKey, "huge"))
		modulus := bytes.Repeat([]byte{0xff}, 1025)
		authenticator := newAuthenticator(t, model.ClientFederatedIdentity{
			Issuer:     issuer,
			PublicKeys: []json.RawMessage{fmt.Appendf(nil, `{"kty":"RSA","kid":"huge","n":%q,"e":"AQAB"}`, base64.RawURLEncoding.EncodeToString(modulus))},
		})

		_, err := authenticator.authenticateAssertion(t.Context(), signAssertion(t, signingKey), clientID)
		require.ErrorIs(t, err, fosite.ErrInvalidClient)
		require.ErrorContains(t, errors.Unwrap(err), "larger than")
	})

	t.Run("configured public keys take precedence over a JWKS URL", func(t *testing.T) {
		signingKey, publicKey := generateKeyPair(t)
		authenticator := newAuthenticator(t, model.ClientFederatedIdentity{
			Issuer:     issuer,
			JWKS:       "https://agent.example.com/jwks.json",
			PublicKeys: []json.RawMessage{publicKey},
		})

		client, err := authenticator.authenticateAssertion(t.Context(), signAssertion(t, signingKey), clientID)
		require.NoError(t, err)
		require.Equal(t, clientID, client.GetID())
	})
}
