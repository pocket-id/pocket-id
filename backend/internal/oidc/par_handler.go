package oidc

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/pocket-id/fosite"
)

type parHandler struct {
	provider fosite.OAuth2Provider
}

func newPARHandler(provider fosite.OAuth2Provider) *parHandler {
	return &parHandler{
		provider: provider,
	}
}

func (h *parHandler) pushedAuthorizationRequest(c *gin.Context) {
	ctx := c.Request.Context()

	err := parseStoredProtocolForm(c.Request)
	if err != nil {
		h.provider.WritePushedAuthorizeError(ctx, c.Writer, fosite.NewAuthorizeRequest(), err)
		return
	}

	ar, err := h.provider.NewPushedAuthorizeRequest(ctx, c.Request)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create pushed authorize request", "error", err)
		h.provider.WritePushedAuthorizeError(ctx, c.Writer, ar, err)
		return
	}

	// By now Fosite has added the claims of a request object to the form
	err = validateStoredForm(ar.GetRequestForm())
	if err != nil {
		h.provider.WritePushedAuthorizeError(ctx, c.Writer, ar, err)
		return
	}

	response, err := h.provider.NewPushedAuthorizeResponse(ctx, ar, NewEmptySession())
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create pushed authorize response", "error", err)
		h.provider.WritePushedAuthorizeError(ctx, c.Writer, ar, err)
		return
	}

	h.provider.WritePushedAuthorizeResponse(ctx, c.Writer, ar, response)
}
