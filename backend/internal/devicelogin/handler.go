package devicelogin

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/session"
	"github.com/pocket-id/pocket-id/backend/internal/utils/cookie"
)

type handler struct {
	service   *Service
	baseURL   string
	appConfig appconfig.AppConfigResolver
}

func newHandler(service *Service, baseURL string, appConfig appconfig.AppConfigResolver) *handler {
	return &handler{
		service:   service,
		baseURL:   baseURL,
		appConfig: appConfig,
	}
}

func (h *handler) createRequest(c *gin.Context) (requestCreateDto, error) {
	dbConfig, err := h.appConfig.GetConfig(c.Request.Context())
	if err != nil {
		return requestCreateDto{}, fmt.Errorf("error loading app configuration: %w", err)
	}

	request, deviceToken, err := h.service.Create(c.Request.Context(), dbConfig, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		return requestCreateDto{}, err
	}

	verificationURI := h.baseURL + "/device"
	verificationURIComplete := verificationURI + "?user_code=" + url.QueryEscape(request.Code)
	cookie.AddDeviceLoginTokenCookie(c, request.ID, deviceToken)
	return requestCreateDto{
		ID:                      request.ID,
		UserCode:                request.Code,
		VerificationURI:         verificationURI,
		VerificationURIComplete: verificationURIComplete,
		ExpiresAt:               request.ExpiresAt,
		Interval:                PollingInterval,
	}, nil
}

func (h *handler) exchangeRequest(c *gin.Context) error {
	dbConfig, err := h.appConfig.GetConfig(c.Request.Context())
	if err != nil {
		return fmt.Errorf("error loading app configuration: %w", err)
	}

	requestID := c.Param("id")
	deviceToken, _ := c.Cookie(cookie.DeviceLoginTokenCookieName)
	browserToken, _ := c.Cookie(cookie.KnownBrowserCookieName)
	remember := cookie.RememberSignIn(c)
	user, tokens, status, err := h.service.Exchange(c.Request.Context(), dbConfig, requestID, deviceToken, c.ClientIP(), c.Request.UserAgent(), browserToken, remember)
	if err != nil {
		if c.Request.Context().Err() != nil {
			// Context canceled = the client stopped the request
			// Nothing to do here
			return c.Request.Context().Err()
		}
		return err
	}
	if status == RequestStatusPending {
		// Request is pending, so respond with a 202
		c.Status(http.StatusAccepted)
		return nil
	}

	cookie.AddSignInSessionTokenCookie(c, dbConfig.SessionDuration.AsDurationMinutes(), remember, tokens.SessionToken)
	session.AnnounceBinding(c, tokens.SessionToken)
	if tokens.KnownBrowserToken != "" {
		cookie.AddKnownBrowserCookie(c, tokens.KnownBrowserToken, int(auditlogs.KnownBrowserLifetime.Seconds()))
	}
	c.JSON(http.StatusOK, dto.UserDto(user))
	return nil
}

func (h *handler) inspectRequest(c *gin.Context, input verificationDto) (verificationInfoDto, error) {
	dbConfig, err := h.appConfig.GetConfig(c.Request.Context())
	if err != nil {
		return verificationInfoDto{}, fmt.Errorf("error loading app configuration: %w", err)
	}

	info, err := h.service.Inspect(c.Request.Context(), dbConfig, input.Code)
	if err != nil {
		return verificationInfoDto{}, err
	}

	return verificationInfoDto(info), nil
}

func (h *handler) decideRequest(c *gin.Context, input decisionDto) error {
	dbConfig, err := h.appConfig.GetConfig(c.Request.Context())
	if err != nil {
		return fmt.Errorf("error loading app configuration: %w", err)
	}

	reauthenticationToken, _ := c.Cookie(cookie.ReauthenticationTokenCookieName)
	principal := authz.PrincipalFrom(c)
	return h.service.Decide(c.Request.Context(), dbConfig, input.Code, input.Decision, principal.UserID, principal.SessionID, reauthenticationToken)
}
