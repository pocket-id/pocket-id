package oidc

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/pocket-id/fosite/v2"
)

type tokenHandler struct {
	provider      fosite.OAuth2Provider
	claimsService *ClaimsService
	apiAccess     APIAccessProvider
	sessions      Sessions
}

func newTokenHandler(provider fosite.OAuth2Provider, claimsService *ClaimsService, apiAccess APIAccessProvider, sessions Sessions) *tokenHandler {
	return &tokenHandler{
		provider:      provider,
		claimsService: claimsService,
		apiAccess:     apiAccess,
		sessions:      sessions,
	}
}

func (h *tokenHandler) token(c *gin.Context) {
	ctx := withLoadedClients(c.Request.Context())

	// For grants that continue an existing session (authorization code, refresh token),
	// fosite restores the stored session over this empty one.
	session := NewEmptySession()

	accessRequest, err := h.provider.NewAccessRequest(ctx, c.Request, session)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create access request", "error", err)
		h.provider.WriteAccessError(ctx, c.Writer, accessRequest, err)
		return
	}

	requestSession, ok := accessRequest.GetSession().(*Session)
	if !ok {
		slog.ErrorContext(ctx, "Failed to handle token request: session must be *oidc.Session")
		h.provider.WriteAccessError(ctx, c.Writer, accessRequest, fosite.ErrServerError)
		return
	}

	var claimsSource *userClaimsSource
	client, ok := accessRequest.GetClient().(Client)
	if ok {
		// Re-validate the resource owner on every user-bound grant, loading at the same time everything the token claims are built from
		claimsSource, err = h.claimsService.loadGrantClaimsSource(ctx, requestSession.Subject, client)
		if err != nil {
			slog.WarnContext(ctx, "Rejected token request: user no longer allowed to access client", "error", err.Error())
			h.provider.WriteAccessError(ctx, c.Writer, accessRequest, userRefusal(accessRequest, err))
			return
		}

		// A token exchange needs no consent, because an admin decides which client may exchange tokens
		if claimsSource != nil && !accessRequest.GetGrantTypes().Has(string(fosite.GrantTypeTokenExchange)) {
			err = h.claimsService.requireAuthorization(ctx, requestSession.Subject, client.GetID())
			if err != nil {
				slog.WarnContext(ctx, "Rejected token request: user no longer authorizes the client", "error", err.Error())
				h.provider.WriteAccessError(ctx, c.Writer, accessRequest, err)
				return
			}
		}

		err = h.validateGrantSession(ctx, requestSession, accessRequest)
		if err != nil {
			slog.WarnContext(ctx, "Rejected token request: the session the grant was issued in has ended", "error", err.Error())
			h.provider.WriteAccessError(ctx, c.Writer, accessRequest, userRefusal(accessRequest, err))
			return
		}

		err = h.validateRefreshAPIGrant(ctx, accessRequest)
		if err != nil {
			slog.WarnContext(ctx, "Rejected refresh token request: API grant is no longer allowed for the user subject", "error", err.Error())
			h.provider.WriteAccessError(ctx, c.Writer, accessRequest, err)
			return
		}

		// The client credentials grant has no authorize step so the RFC 8707 resource is resolved here to stamp the API audience and limit the granted scope to what the client is allowed for that API
		// It resolves against the client-subject grants: a permission delegated by users does not let the client act as itself
		// The other grants had their audience and scope resolved at authorize or device time and restored from storage, so they must be left untouched
		if accessRequest.GetGrantTypes().Has(string(fosite.GrantTypeClientCredentials)) {
			resource, err := accessRequest.GetResource()
			if err != nil {
				h.provider.WriteAccessError(ctx, c.Writer, accessRequest, err)
				return
			}
			audience, grantedScopes, err := resolveResource(ctx, nil, h.apiAccess, client.GetID(), resource, accessRequest.GetRequestedScopes(), SubjectTypeClient, client.customScopes)
			if err != nil {
				h.provider.WriteAccessError(ctx, c.Writer, accessRequest, err)
				return
			}
			// A client credentials token has no resource owner, so it must never carry identity scopes such as openid, profile or a custom scope
			// Dropping them keeps machine tokens out of the userinfo endpoint, which is gated on the openid scope
			grantedScopes = slices.DeleteFunc(grantedScopes, func(scope string) bool {
				return isStandardScope(scope) || slices.Contains(client.customScopes, scope)
			})
			accessReq, ok := accessRequest.(*fosite.AccessRequest)
			if ok {
				accessReq.GrantedScope = grantedScopes
				accessReq.GrantedAudience = nil
			}
			grantResourceIndicator(accessRequest, audience, grantedScopes)
		}
	}

	// A grant without a resource owner has no source and carries no user claims
	if claimsSource != nil {
		err = h.claimsService.applyTokenClaims(requestSession, client, accessRequest.GetGrantedScopes(), claimsSource)
		if err != nil {
			slog.ErrorContext(ctx, "Failed to apply token claims", "error", err)
			h.provider.WriteAccessError(ctx, c.Writer, accessRequest, err)
			return
		}
	}
	// The client credentials grant has no resource owner, so no subject is ever set. Assign a
	// stable synthetic subject so the issued JWT access token still carries a subclaim.
	if requestSession.Subject == "" {
		client, ok := accessRequest.GetClient().(Client)
		if ok && accessRequest.GetGrantTypes().Has(string(fosite.GrantTypeClientCredentials)) {
			requestSession.Subject = ClientSubject(client.GetID())
		}
	}

	response, err := h.provider.NewAccessResponse(ctx, accessRequest)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create access response", "error", err)
		h.provider.WriteAccessError(ctx, c.Writer, accessRequest, err)
		return
	}

	// Clients exchange a token for almost every request they serve, so this is logged instead of audited
	if requestSession.ExchangedFrom != "" {
		slog.InfoContext(ctx, "Exchanged an access token", "user_id", requestSession.Subject, "subject_client_id", requestSession.ExchangedFrom, "client_id", accessRequest.GetClient().GetID(), "audience", accessRequest.GetGrantedAudience())
	}

	h.provider.WriteAccessResponse(ctx, c.Writer, accessRequest, response)
}

// userRefusal returns the error for a grant whose user may no longer use the client or signed out
// A token exchange presents a token instead of a grant, and RFC 8693 answers every unacceptable one with invalid_request
func userRefusal(accessRequest fosite.AccessRequester, err error) error {
	rfcErr, ok := errors.AsType[*fosite.RFC6749Error](err)
	if !ok || !accessRequest.GetGrantTypes().Has(string(fosite.GrantTypeTokenExchange)) {
		return err
	}
	return fosite.ErrInvalidRequest.WithWrap(err).WithHint(rfcErr.HintField)
}

// validateGrantSession rejects a grant whose Pocket ID session has ended, unless it is refreshed with offline_access
// Ending a session revokes these grants as well, but this check also covers a failed revocation and a grant stored while its session was being ended
func (h *tokenHandler) validateGrantSession(ctx context.Context, session *Session, accessRequest fosite.AccessRequester) error {
	// Signing out takes the session ID out of the offline_access grants that outlive it, so a code that still names an ended session was issued by a request held open until after the sign-out or wasn't exchanged before the session expired
	offlineRefresh := accessRequest.GetGrantTypes().Has(string(fosite.GrantTypeRefreshToken)) && accessRequest.GetGrantedScopes().Has("offline_access")
	if session.SessionID == "" || offlineRefresh {
		return nil
	}

	active, err := h.sessions.IsActive(ctx, session.Subject, session.SessionID)
	if err != nil {
		return err
	}
	if !active {
		return fosite.ErrInvalidGrant.WithHint("The session the grant was issued in has ended.")
	}
	return nil
}

func (h *tokenHandler) validateRefreshAPIGrant(ctx context.Context, accessRequest fosite.AccessRequester) error {
	if !accessRequest.GetGrantTypes().Has(string(fosite.GrantTypeRefreshToken)) {
		return nil
	}

	// Refresh grants never carry the issuer audience, which is added only to the access tokens they issue
	resource, err := validateGrantAPIAccess(ctx, h.apiAccess, "", accessRequest)
	if err != nil || resource == "" {
		return err
	}

	// A user who lost a role since consenting keeps only the scopes they still hold, so the refreshed tokens don't list the others
	held, err := h.apiAccess.HeldScopes(ctx, nil, accessRequest.GetSession().GetSubject(), resource, accessRequest.GetGrantedScopes())
	if err != nil {
		return err
	}
	if accessReq, ok := accessRequest.(*fosite.AccessRequest); ok {
		accessReq.GrantedScope = held
	}
	return nil
}
