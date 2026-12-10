package oidc

import (
	"context"
	"fmt"
	"slices"

	"github.com/pocket-id/fosite"
	fositeoauth2 "github.com/pocket-id/fosite/handler/oauth2"
	"gorm.io/gorm"
)

// NewAccessTokenStrategy applies Pocket ID's identity-audience policy and the signing algorithm of the client or APIs a token is for to the provided access token strategy
func NewAccessTokenStrategy(accessTokenStrategy fositeoauth2.AccessTokenStrategy, issuer string, db *gorm.DB) fositeoauth2.AccessTokenStrategy {
	return identityAudienceAccessTokenStrategy{
		AccessTokenStrategy: accessTokenStrategy,
		issuer:              issuer,
		db:                  db,
	}
}

// isIdentityScope reports whether the scope is an OIDC identity scope whose presence lets a token be presented to Pocket ID's own identity endpoints such as /userinfo
// offline_access is deliberately excluded: it only requests a refresh token and is not tied to any resource server
func isIdentityScope(scope string) bool {
	return scope != "offline_access" && isStandardScope(scope)
}

// hasIdentityScope reports whether any of the granted scopes is an OIDC identity scope
func hasIdentityScope(scopes fosite.Arguments) bool {
	return slices.ContainsFunc(scopes, isIdentityScope)
}

// withIdentityAudience returns a view of the requester whose granted audience additionally includes the issuer when the token carries an identity scope
// This lets an access token that was granted an identity scope be presented to Pocket ID's own identity endpoints such as /userinfo, even when it was also audienced to a custom API
// The issuer is added only to the materialized access token and never to the underlying grant, so a refresh does not have to re-whitelist the issuer against the client and a machine token whose identity scopes were stripped never receives it
func withIdentityAudience(requester fosite.Requester, issuer string) fosite.Requester {
	if issuer == "" || !hasIdentityScope(requester.GetGrantedScopes()) {
		return requester
	}

	granted := requester.GetGrantedAudience()
	if granted.Has(issuer) {
		return requester
	}

	audience := make(fosite.Arguments, 0, len(granted)+1)
	audience = append(audience, granted...)
	audience = append(audience, issuer)
	return identityAudienceRequester{Requester: requester, grantedAudience: audience}
}

// identityAudienceRequester overrides only the granted audience of the wrapped requester
type identityAudienceRequester struct {
	fosite.Requester
	grantedAudience fosite.Arguments
}

func (r identityAudienceRequester) GetGrantedAudience() fosite.Arguments {
	return r.grantedAudience
}

// identityAudienceAccessTokenStrategy wraps the access token strategy so an access token granted an identity scope also lists the issuer in its audience, keeping the self-contained JWT consistent with what is persisted for introspection and userinfo
// It also signs each token with the algorithm of the client or APIs it is for
type identityAudienceAccessTokenStrategy struct {
	fositeoauth2.AccessTokenStrategy
	issuer string
	db     *gorm.DB
}

func (s identityAudienceAccessTokenStrategy) GenerateAccessToken(ctx context.Context, requester fosite.Requester) (string, string, error) {
	requester = withIdentityAudience(requester, s.issuer)

	// The session keeps the header across refreshes, so the algorithm is decided anew for every token
	if session, ok := requester.GetSession().(fositeoauth2.JWTSessionContainer); ok {
		alg, err := s.signingAlg(ctx, requester)
		if err != nil {
			return "", "", err
		}
		header := session.GetJWTHeader()
		if alg != "" {
			header.Add("alg", alg)
		} else {
			delete(header.Extra, "alg")
		}
	}
	return s.AccessTokenStrategy.GenerateAccessToken(ctx, requester)
}

// signingAlg returns the algorithm that the token's audience verifies with, or an empty one when the default key must sign
func (s identityAudienceAccessTokenStrategy) signingAlg(ctx context.Context, requester fosite.Requester) (string, error) {
	// Only the audiences other than Pocket ID decide the algorithm, since Pocket ID verifies a token with any of its keys
	audience := slices.DeleteFunc(slices.Clone(requester.GetGrantedAudience()), func(aud string) bool { return aud == s.issuer })
	slices.Sort(audience)
	audience = slices.Compact(audience)
	if len(audience) == 0 {
		return "", nil
	}

	// A sign-in token is for the client alone, so it uses the algorithm the client chose, whose key the JWKS publishes for it
	client, ok := requester.GetClient().(Client)
	if ok && len(audience) == 1 && audience[0] == client.GetID() {
		return client.IDTokenSignedResponseAlg, nil
	}

	// A token for APIs uses the algorithm they all ask for, and any other audience or APIs that disagree fall back to the default key, which every verifier knows from the JWKS
	var algs []string
	err := s.db.WithContext(ctx).
		Table("apis").
		Where("audience IN ?", []string(audience)).
		Pluck("access_token_signing_alg", &algs).
		Error
	if err != nil {
		return "", fmt.Errorf("failed to load the signing algorithm of the token's APIs: %w", err)
	}
	if len(algs) != len(audience) || slices.ContainsFunc(algs, func(alg string) bool { return alg != algs[0] }) {
		return "", nil
	}
	return algs[0], nil
}
