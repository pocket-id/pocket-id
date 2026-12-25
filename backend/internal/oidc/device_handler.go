package oidc

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/pocket-id/fosite/v2"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/utils/cookie"
)

type deviceHandler struct {
	provider      fosite.OAuth2Provider
	deviceService *deviceService
	sessions      Sessions
}

func newDeviceHandler(provider fosite.OAuth2Provider, deviceService *deviceService, sessions Sessions) *deviceHandler {
	return &deviceHandler{
		provider:      provider,
		deviceService: deviceService,
		sessions:      sessions,
	}
}

func (h *deviceHandler) authorizeDevice(c *gin.Context) {
	ctx := c.Request.Context()

	response, request, err := h.deviceService.createDeviceAuthorization(ctx, c.Request)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create device authorization", "error", err)
		h.provider.WriteAccessError(ctx, c.Writer, request, err)
		return
	}

	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, response)
}

func (h *deviceHandler) verifyDeviceCode(c *gin.Context) {
	principal := authz.PrincipalFrom(c)
	reauthenticationToken, _ := c.Cookie(cookie.ReauthenticationTokenCookieName)

	userCode := c.Query("code")
	if userCode == "" {
		_ = c.Error(apperror.MissingField("code"))
		return
	}

	// Require a JSON body so a forged same-origin POST that carries only the user code cannot approve every requested scope with the victim's session
	// The device page always sends one, and an empty object still approves every requested scope
	var request verifyDeviceCodeRequest
	if err := httpserver.BindJSON(c, &request); err != nil {
		_ = c.Error(err)
		return
	}

	// A device grant doesn't name the session it was approved in, so a request held open until after the session ended must be refused here
	active, err := h.sessions.IsActive(c.Request.Context(), principal.UserID, principal.SessionID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	if !active {
		_ = c.Error(apperror.NotSignedIn())
		return
	}

	endSession, err := h.deviceService.acceptDeviceCode(
		c.Request.Context(),
		userCode,
		principal.UserID,
		principal.AuthenticationMethod,
		principal.AuthenticationTime,
		principal.SessionRemembered,
		request.Scopes,
		reauthenticationToken,
		requestMetaFromGin(c),
	)
	if err != nil {
		_ = c.Error(err)
		return
	}

	if endSession {
		endSessionAfterGrant(c, h.sessions)
	}
	c.Status(http.StatusNoContent)
}

func (h *deviceHandler) deviceCodeInfo(c *gin.Context) {
	userCode := c.Query("code")
	if userCode == "" {
		_ = c.Error(apperror.MissingField("code"))
		return
	}

	deviceCodeInfo, err := h.deviceService.getDeviceCodeInfo(c.Request.Context(), userCode, authz.PrincipalFrom(c).UserID)
	if err != nil {
		_ = c.Error(err)
		return
	}

	c.JSON(http.StatusOK, deviceCodeInfo)
}
