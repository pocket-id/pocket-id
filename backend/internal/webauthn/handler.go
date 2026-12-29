package webauthn

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-webauthn/webauthn/protocol"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/session"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	"github.com/pocket-id/pocket-id/backend/internal/utils/cookie"
)

// maxRegistrationResponseSize is a few times the size of the largest attestation authenticators send
// It also bounds the RSA keys in the attestation's certificates, which go-webauthn verifies at a cost that grows with the square of their size
const maxRegistrationResponseSize = 32 << 10

// sessionCookieMaxAge outlives the ceremony a little, because browsers may keep a prompt open past its timeout
// A late response then still carries the session ID and fails with the clearer expired-session error
const sessionCookieMaxAge = int((ceremonyTimeout + 30*time.Second) / time.Second)

type handler struct {
	service   *Service
	appConfig appconfig.AppConfigResolver
	appURL    string
}

func newHandler(service *Service, appConfig appconfig.AppConfigResolver, appURL string) *handler {
	return &handler{
		service:   service,
		appConfig: appConfig,
		appURL:    strings.TrimRight(appURL, "/"),
	}
}

func (h *handler) beginRegistration(c *gin.Context) error {
	dbConfig, err := h.appConfig.GetConfig(c.Request.Context())
	if err != nil {
		return fmt.Errorf("error loading app configuration: %w", err)
	}

	options, err := h.service.BeginRegistration(c.Request.Context(), dbConfig, authz.PrincipalFrom(c))
	if err != nil {
		return err
	}

	cookie.AddSessionIdCookie(c, sessionCookieMaxAge, options.SessionID)
	c.JSON(http.StatusOK, options.Response)
	return nil
}

func (h *handler) verifyRegistration(c *gin.Context) error {
	dbConfig, err := h.appConfig.GetConfig(c.Request.Context())
	if err != nil {
		return fmt.Errorf("error loading app configuration: %w", err)
	}

	sessionID, err := c.Cookie(cookie.SessionIdCookieName)
	if err != nil {
		return apperror.MissingSessionID()
	}

	// The body is read before the service opens its write transaction, so a client that withholds it can't keep the database locked
	credentialCreationData, err := protocol.ParseCredentialCreationResponseBody(http.MaxBytesReader(c.Writer, c.Request.Body, maxRegistrationResponseSize))
	if err != nil {
		return apperror.InvalidWebAuthnResponse(withDevInfo(err))
	}

	credential, err := h.service.VerifyRegistration(c.Request.Context(), dbConfig, sessionID, authz.PrincipalFrom(c), credentialCreationData, c.Query("replaces"), c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		return err
	}

	var credentialDto WebauthnCredentialDto
	if err := dto.MapStruct(credential, &credentialDto); err != nil {
		return err
	}

	c.JSON(http.StatusOK, credentialDto)
	return nil
}

func (h *handler) beginLogin(c *gin.Context) error {
	dbConfig, err := h.appConfig.GetConfig(c.Request.Context())
	if err != nil {
		return fmt.Errorf("error loading app configuration: %w", err)
	}

	// An unparsable parameter falls back to the current domain, whose passkeys are always accepted
	previousDomain, _ := strconv.ParseBool(c.Query("previous"))

	options, err := h.service.BeginLogin(c.Request.Context(), dbConfig, previousDomain)
	if err != nil {
		return err
	}

	cookie.AddSessionIdCookie(c, sessionCookieMaxAge, options.SessionID)
	c.JSON(http.StatusOK, options.Response)
	return nil
}

func (h *handler) verifyLogin(c *gin.Context) error {
	dbConfig, err := h.appConfig.GetConfig(c.Request.Context())
	if err != nil {
		return fmt.Errorf("error loading app configuration: %w", err)
	}

	sessionID, err := c.Cookie(cookie.SessionIdCookieName)
	if err != nil {
		return apperror.MissingSessionID()
	}

	credentialAssertionData, err := protocol.ParseCredentialRequestResponseBody(c.Request.Body)
	if err != nil {
		return apperror.InvalidWebAuthnResponse(withDevInfo(err))
	}

	browserToken, _ := c.Cookie(cookie.KnownBrowserCookieName)
	remember := cookie.RememberSignIn(c)
	user, tokens, outdatedPasskeyID, err := h.service.VerifyLogin(c.Request.Context(), dbConfig, sessionID, credentialAssertionData, c.ClientIP(), c.Request.UserAgent(), browserToken, remember)
	if err != nil {
		return err
	}

	login := loginDto{OutdatedPasskeyID: outdatedPasskeyID}
	if err := dto.MapStruct(user, &login.UserDto); err != nil {
		return err
	}

	cookie.AddSignInSessionTokenCookie(c, dbConfig.SessionDuration.AsDurationMinutes(), remember, tokens.SessionToken)
	session.AnnounceBinding(c, tokens.SessionToken)
	if tokens.KnownBrowserToken != "" {
		cookie.AddKnownBrowserCookie(c, tokens.KnownBrowserToken, int(auditlogs.KnownBrowserLifetime.Seconds()))
	}

	c.JSON(http.StatusOK, login)
	return nil
}

func (h *handler) listCredentials(c *gin.Context) error {
	userID := authz.PrincipalFrom(c).UserID
	credentials, err := h.service.ListCredentials(c.Request.Context(), userID)
	if err != nil {
		return err
	}

	var credentialDtos []WebauthnCredentialDto
	if err := dto.MapStructList(credentials, &credentialDtos); err != nil {
		return err
	}

	c.JSON(http.StatusOK, credentialDtos)
	return nil
}

func (h *handler) deleteCredential(c *gin.Context) error {
	origin := auditlogs.OriginFrom(c)
	err := h.service.DeleteCredential(c.Request.Context(), origin.Principal.UserID, c.Param("id"), origin)
	if err != nil {
		return err
	}

	c.Status(http.StatusNoContent)
	return nil
}

func (h *handler) updateCredential(c *gin.Context) error {
	userID := authz.PrincipalFrom(c).UserID
	credentialID := c.Param("id")

	var input webauthnCredentialUpdateDto
	if err := httpserver.BindJSON(c, &input); err != nil {
		return err
	}

	credential, err := h.service.UpdateCredential(c.Request.Context(), userID, credentialID, input.Name)
	if err != nil {
		return err
	}

	var credentialDto WebauthnCredentialDto
	if err := dto.MapStruct(credential, &credentialDto); err != nil {
		return err
	}

	c.JSON(http.StatusOK, credentialDto)
	return nil
}

func (h *handler) logout(c *gin.Context) error {
	origin := auditlogs.OriginFrom(c)
	err := h.service.sessions.Revoke(c.Request.Context(), origin.Principal.UserID, origin.Principal.SessionID, origin)
	if err != nil {
		return err
	}

	cookie.AddSessionTokenCookie(c, 0, "")
	c.Status(http.StatusNoContent)
	return nil
}

func (h *handler) reauthenticate(c *gin.Context) error {
	sessionID, err := c.Cookie(cookie.SessionIdCookieName)
	if err != nil {
		return apperror.MissingSessionID()
	}

	var token string

	// Try to create a reauthentication token with WebAuthn
	credentialAssertionData, err := protocol.ParseCredentialRequestResponseBody(c.Request.Body)
	if err == nil {
		token, err = h.service.CreateReauthenticationTokenWithWebauthn(c.Request.Context(), sessionID, authz.PrincipalFrom(c), credentialAssertionData)
		if err != nil {
			return err
		}
	} else {
		// Without a passkey response, a fresh passkey sign-in can stand in for reauthentication
		token, err = h.service.CreateReauthenticationTokenWithSession(c.Request.Context(), authz.PrincipalFrom(c))
		if err != nil {
			return err
		}
	}

	cookie.AddReauthenticationTokenCookie(c, token)
	c.Status(http.StatusNoContent)
	return nil
}

// getAuthenticatorIcon serves the icon of the authenticator behind an AAGUID from the FIDO convenience metadata
// The route needs no authentication because the icons are public vendor branding that reveal nothing about the instance or its users
func (h *handler) getAuthenticatorIcon(c *gin.Context) error {
	// An unparsable light parameter falls back to the light icon, which every authenticator with an icon has
	light, _ := strconv.ParseBool(c.DefaultQuery("light", "true"))

	mediaType, data, err := h.service.displayMetadata.icon(c.Request.Context(), c.Param("aaguid"), light)
	if errors.Is(err, os.ErrNotExist) {
		return apperror.ImageNotFound()
	}
	if err != nil {
		return err
	}

	// The SVGs come from vendors unreviewed, so scripts and external resources stay blocked even when an icon is opened directly
	c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	c.Header("X-Content-Type-Options", "nosniff")

	// Icons change at most once a week with the convenience metadata, so they can be cached aggressively
	utils.SetCacheControlHeader(c, 24*time.Hour, 7*24*time.Hour)

	c.Data(http.StatusOK, mediaType, data)
	return nil
}

// passkeyEndpoints tells credential managers where a user adds and manages passkeys
// Both links open the same page, because passkeys are added from the list there
func (h *handler) passkeyEndpoints(*gin.Context) (passkeyEndpointsDto, error) {
	passkeysURL := h.appURL + "/settings/account#passkeys"
	return passkeyEndpointsDto{Enroll: passkeysURL, Manage: passkeysURL}, nil
}

// relatedOrigins lets browsers use the passkeys of the previous domain at the current address
func (h *handler) relatedOrigins(c *gin.Context) (relatedOriginsDto, error) {
	if h.service.previousWebAuthn == nil {
		return relatedOriginsDto{}, apperror.NotFound("Related origins document")
	}
	// The domain move page reads this public document from the previous domain, to check that browsers can
	c.Header("Access-Control-Allow-Origin", "*")
	return relatedOriginsDto{Origins: []string{h.appURL}}, nil
}

func (h *handler) getDomainMove(c *gin.Context) (domainMoveDto, error) {
	return h.service.GetDomainMove(c.Request.Context())
}

func (h *handler) listRemainingUsers(c *gin.Context) (dto.Paginated[remainingUserDto], error) {
	users, pagination, err := h.service.ListRemainingUsers(c.Request.Context(), c.Query("search"), utils.ParseListRequestOptions(c))
	if err != nil {
		return dto.Paginated[remainingUserDto]{}, err
	}

	var usersDto []remainingUserDto
	if err := dto.MapStructList(users, &usersDto); err != nil {
		return dto.Paginated[remainingUserDto]{}, err
	}
	return dto.Paginated[remainingUserDto]{Data: usersDto, Pagination: pagination}, nil
}

func (h *handler) updateDomainMove(c *gin.Context, input domainMoveUpdateDto) error {
	return h.service.SetAppsUpdated(c.Request.Context(), input.AppsUpdated)
}

func (h *handler) remindRemainingUsers(c *gin.Context) error {
	dbConfig, err := h.appConfig.GetConfig(c.Request.Context())
	if err != nil {
		return fmt.Errorf("error loading app configuration: %w", err)
	}
	return h.service.RemindRemainingUsers(c.Request.Context(), dbConfig)
}

func (h *handler) deleteOutdatedPasskeys(c *gin.Context) error {
	return h.service.DeleteOutdatedPasskeys(c.Request.Context(), auditlogs.OriginFrom(c))
}
