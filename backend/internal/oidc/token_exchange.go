package oidc

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"time"

	"github.com/pocket-id/fosite/v2"
	"github.com/pocket-id/fosite/v2/handler/rfc8693"
)

// tokenExchangePolicy lets the client of an API exchange the access tokens the API receives for tokens of the other APIs it may access on behalf of users
// An admin decides both, so the user isn't asked for consent
type tokenExchangePolicy struct {
	claimsService *ClaimsService
	apiAccess     APIAccessProvider
	issuer        string
}

// GrantTokenExchange implements rfc8693.Policy
// The token endpoint checks afterwards that the user may use the requesting client and that the session is still active, like for every other grant
func (p tokenExchangePolicy) GrantTokenExchange(ctx context.Context, request fosite.AccessRequester, subject fosite.Requester) error {
	client := request.GetClient().(Client)

	err := p.checkSubjectToken(ctx, client, subject)
	if err != nil {
		rfcErr, ok := errors.AsType[*fosite.RFC6749Error](err)
		if !ok {
			return err
		}
		// The client gets the same answer for every refused token, so the reason is only logged
		slog.WarnContext(ctx, "Refused to exchange an access token", "client_id", client.ID, "reason", rfcErr.HintField)
		return rfc8693.ErrInvalidSubjectToken.WithWrap(err)
	}

	target, err := tokenExchangeTarget(request.GetRequestForm())
	if err != nil {
		return err
	}
	scopes, err := tokenExchangeScopes(client, request.GetRequestedScopes(), subject.GetGrantedScopes())
	if err != nil {
		return err
	}
	audience, scopes, err := resolveResource(ctx, nil, p.apiAccess, client.ID, target, scopes, SubjectTypeUser, client.customScopes)
	if errors.Is(err, fosite.ErrAccessDenied) {
		return fosite.ErrInvalidTarget.WithWrap(err)
	} else if err != nil {
		return err
	}
	grantResourceIndicator(request, audience, scopes)

	// The new session keeps when and how the user signed in, but gets its own token ID, because a logout finds grants by the one of the ID token
	subjectSession := subject.GetSession().(*Session)
	session := NewAuthenticatedSession(subjectSession.Subject, "", subjectSession.Claims.AuthTime, time.Now())
	session.Claims.AuthenticationMethodsReferences = subjectSession.Claims.AuthenticationMethodsReferences
	// Signing out ends the new token as well, unless the subject token outlives the session too
	if !subject.GetGrantedScopes().Has("offline_access") {
		session.SessionID = subjectSession.SessionID
	}
	session.ExchangedFrom = subject.GetClient().GetID()
	request.SetSession(session)
	return nil
}

// checkSubjectToken checks that the token was issued for an API of the client, and that its user and its own client may still use it
func (p tokenExchangePolicy) checkSubjectToken(ctx context.Context, client Client, subject fosite.Requester) error {
	// The resource is empty for a sign-in token, which no API received
	resource, err := validateGrantAPIAccess(ctx, p.apiAccess, p.issuer, subject)
	if err != nil {
		return err
	}
	isAPIClient, err := p.apiAccess.IsAPIClient(ctx, client.ID, resource)
	if err != nil {
		return err
	}
	if !isAPIClient {
		return fosite.ErrInvalidRequest.WithHintf("The token was issued for '%s', which isn't an API of the client.", resource)
	}

	// Acting on behalf of users needs a user, and the checks below pass without one
	subjectClient := subject.GetClient().(Client)
	userID := subject.GetSession().GetSubject()
	if userID == ClientSubject(subjectClient.ID) {
		return fosite.ErrInvalidRequest.WithHint("The token acts for a client instead of a user.")
	}
	_, err = p.claimsService.loadGrantClaimsSource(ctx, userID, subjectClient)
	return err
}

// tokenExchangeTarget returns the API a token is requested for, which clients name with resource, audience or both
func tokenExchangeTarget(form url.Values) (string, error) {
	audiences := slices.DeleteFunc(slices.Clone(form["audience"]), func(audience string) bool { return audience == "" })
	target := form.Get("resource")
	if target != "" {
		audiences = append(audiences, target)
	}

	for i := range audiences {
		audiences[i] = canonicalResource(audiences[i])
	}
	audiences = slices.Compact(audiences)
	if len(audiences) != 1 {
		return "", fosite.ErrInvalidTarget.WithHint("The 'resource' and 'audience' parameters must name exactly one API.")
	}

	// Pocket ID's own API holds the user's account and the admin scopes, which only the user may hand out
	if isBuiltInAPI(audiences[0]) {
		return "", fosite.ErrInvalidTarget.WithHint("Tokens for Pocket ID's own API can't be obtained through a token exchange.")
	}
	return audiences[0], nil
}

// tokenExchangeScopes returns the scopes to request for the client, which only include identity and custom scopes the subject token has
// Without any requested scope the client gets just those, so it has to ask for the permissions of the API by name
func tokenExchangeScopes(client Client, requested, subjectScopes fosite.Arguments) (fosite.Arguments, error) {
	aboutUser := func(scope string) bool {
		return isIdentityScope(scope) || slices.Contains(client.customScopes, scope)
	}

	if len(requested) == 0 {
		return slices.DeleteFunc(slices.Clone(subjectScopes), func(scope string) bool { return !aboutUser(scope) }), nil
	}

	for _, scope := range requested {
		if aboutUser(scope) && !subjectScopes.Has(scope) {
			return nil, fosite.ErrInvalidScope.WithHintf("The subject token doesn't have the scope '%s'.", scope)
		}
	}
	// A client that always sends offline_access gets its token without a refresh token
	return slices.DeleteFunc(slices.Clone(requested), func(scope string) bool { return scope == "offline_access" }), nil
}
