package oidc

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/pocket-id/fosite/v2"

	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
)

type revocationHandler struct {
	provider fosite.OAuth2Provider
	auditLog AuditLogger
}

// revocationForm documents the form body of the revocation endpoint, which fosite parses itself
type revocationForm struct {
	Token         string `json:"token" binding:"required" description:"The access or refresh token to revoke"`
	TokenTypeHint string `json:"token_type_hint,omitempty" description:"The type of the token, access_token or refresh_token"`
	ClientID      string `json:"client_id,omitempty" description:"The client the token was issued to, unless it authenticates with the Authorization header"`
	ClientSecret  string `json:"client_secret,omitempty" description:"The secret of a confidential client, unless it authenticates with the Authorization header"`
}

// revokeToken lets a client end the grant one of its tokens belongs to
// No back-channel logout is sent, because the client started the logout itself and the notification would end the user's sessions on every other device too
func (h *revocationHandler) revokeToken(c *gin.Context) {
	ctx := c.Request.Context()

	grant, err := h.provider.NewRevocationRequest(ctx, c.Request)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to revoke token", "error", err)
	}
	h.provider.WriteRevocationResponse(ctx, c.Writer, err)
	if grant == nil {
		return
	}

	// A token the client obtained for itself concerns no user, and issuing it isn't recorded either
	client := grant.GetClient().(Client)
	userID := grant.GetSession().GetSubject()
	if userID == ClientSubject(client.ID) {
		return
	}

	// The tokens are already revoked at this point, so a failing audit log can't keep them alive
	origin := auditlogs.OriginFrom(c)
	origin.Principal = authz.Principal{Kind: authz.KindOAuthClient, ClientID: client.ID}
	h.auditLog.Record(ctx, auditlogs.EventClientTokensRevoked, origin, userID, auditlogs.Data{"clientID": client.ID, "clientName": client.Name}, nil)
}
