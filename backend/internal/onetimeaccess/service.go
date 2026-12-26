package onetimeaccess

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/italypaleale/francis/actor"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/background"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// authenticationMethodOneTimePassword identifies one-time password/code authentication
// It must match the value emitted by the JWT service in the access token's "amr" claim
const (
	authenticationMethodOneTimePassword = "otp"
	shortTokenLength                    = 6
	longTokenLength                     = 12
	deviceTokenLength                   = 16
)

// TokenStore is the minimal interface needed to persist a one-time access token in the actor state store.
// It's satisfied by both *actor.Service (used by the running application) and *local.Host (used by CLI commands, which don't run the full actor host).
type TokenStore interface {
	SetState(ctx context.Context, actorType string, actorID string, state any, opts *actor.SetStateOpts) error
}

type Service struct {
	db                *gorm.DB
	actorService      *actor.Service
	userProvider      UserProvider
	sessions          SessionCreator
	auditLog          AuditLogger
	emailSender       EmailSender
	emailVerification EmailVerification
}

func newService(deps Dependencies, actorService *actor.Service) *Service {
	return &Service{
		db:                deps.DB,
		actorService:      actorService,
		userProvider:      deps.UserProvider,
		sessions:          deps.Sessions,
		auditLog:          deps.AuditLog,
		emailSender:       deps.EmailSender,
		emailVerification: deps.EmailVerification,
	}
}

func (s *Service) RequestOneTimeAccessEmailAsAdmin(ctx context.Context, dbConfig *appconfig.AppConfigModel, userID string, ttl time.Duration, origin auditlogs.Origin) error {
	// The email goes out in the background, so turned-off emails would otherwise look like a sent code
	if !dbConfig.SmtpEnabled.IsTrue() {
		return apperror.EmailDisabled()
	}

	return s.requestOneTimeAccessEmailInternal(ctx, userID, "", ttl, nil, dbConfig, origin, true)
}

func (s *Service) RequestOneTimeAccessEmailAsUnauthenticatedUser(ctx context.Context, dbConfig *appconfig.AppConfigModel, email, redirectPath string, origin auditlogs.Origin) (string, error) {
	if dbConfig.EmailLoginCodes.String() == appconfig.EmailLoginCodesDisabled {
		return "", apperror.OneTimeAccessDisabled()
	}

	deviceToken, err := utils.GenerateRandomAlphanumericString(deviceTokenLength)
	if err != nil {
		return "", err
	}

	// The work for a registered email runs in the background, so neither the response time nor its outcome reveals whether the email is registered or takes login codes
	background.Go(func() {
		innerCtx := context.WithoutCancel(ctx)
		innerErr := s.sendRequestedLoginCode(innerCtx, dbConfig, email, redirectPath, deviceToken, origin)
		if innerErr != nil && !errors.Is(innerErr, gorm.ErrRecordNotFound) {
			slog.ErrorContext(innerCtx, "Failed to handle the requested one-time access token", slog.Any("error", innerErr))
		}
	})

	return deviceToken, nil
}

func (s *Service) sendRequestedLoginCode(ctx context.Context, dbConfig *appconfig.AppConfigModel, email, redirectPath, deviceToken string, origin auditlogs.Origin) error {
	// An unknown address gets nothing, and neither does a disabled user, whose code would be refused anyway
	var recipient struct {
		ID               string
		IsAdmin          bool
		EmailUnconfirmed bool
		EmailLoginCodes  *bool
	}
	err := s.db.WithContext(ctx).Model(&model.User{}).Select("users.id, users.is_admin, users.email_unconfirmed, user_preferences.email_login_codes").
		Joins("JOIN user_preferences ON user_preferences.user_id = users.id").
		Where("users.email = ? AND users.disabled = ?", email, false).
		First(&recipient).Error
	if err != nil {
		return err
	}

	// An admin gets no code while admins are left out, whatever their own setting says
	excludedAdmin := recipient.IsAdmin && !dbConfig.EmailLoginCodesForAdmins.IsTrue()

	if wantsLoginCodes(dbConfig, recipient.EmailLoginCodes) && !excludedAdmin && !recipient.EmailUnconfirmed {
		return s.requestOneTimeAccessEmailInternal(ctx, recipient.ID, redirectPath, 15*time.Minute, &deviceToken, dbConfig, origin, false)
	}

	// Without a code the user still learns that someone asked for one and how codes could be turned on for them
	user, err := s.userProvider.GetUser(ctx, recipient.ID)
	if err != nil {
		return err
	}
	// The email can be removed from the account after the lookup above
	if user.Email == nil {
		return apperror.UserEmailNotSet()
	}

	// A code would sign the owner of the mailbox in to an account that someone else may have created with their email and still has access to
	if recipient.EmailUnconfirmed && !excludedAdmin {
		return s.emailVerification.SendUnconfirmed(ctx, dbConfig, user)
	}
	return s.emailSender.SendLoginCodesOff(ctx, dbConfig, user.FullName(), *user.Email, user.Locale, excludedAdmin)
}

// wantsLoginCodes reports whether a user with the preference takes login codes by email, where a user who never chose gets what the admin made the default
func wantsLoginCodes(dbConfig *appconfig.AppConfigModel, preference *bool) bool {
	if preference != nil {
		return *preference
	}
	return dbConfig.EmailLoginCodes.String() != appconfig.EmailLoginCodesOptIn
}

// byAdmin marks a code an admin requests for the user, as opposed to one the user requests for themselves
func (s *Service) requestOneTimeAccessEmailInternal(ctx context.Context, userID, redirectPath string, ttl time.Duration, deviceToken *string, dbConfig *appconfig.AppConfigModel, origin auditlogs.Origin, byAdmin bool) error {
	// Load the user to ensure it exists and has an email address
	user, err := s.userProvider.GetUser(ctx, userID)
	if err != nil {
		return err
	}

	if user.Email == nil {
		return apperror.UserEmailNotSet()
	}

	var forbidAdmin bool
	if byAdmin {
		forbidAdmin, err = adminCodeRestriction(user, origin)
		if err != nil {
			return err
		}
	}

	state := TokenState{
		UserID:           user.ID,
		ForbidAdmin:      forbidAdmin,
		Email:            *user.Email,
		MayEnrollPasskey: byAdmin,
	}
	if deviceToken != nil {
		state.DeviceToken = new(utils.CreateSha256Hash(*deviceToken))
	}
	oneTimeAccessToken, err := StoreToken(ctx, s.actorService, state, ttl)
	if err != nil {
		return err
	}
	s.auditLog.Record(ctx, auditlogs.EventLoginCodeCreated, origin, user.ID, auditlogs.Data{"delivery": "email"}, nil)

	background.Go(func() {
		// This runs in background, so use a context without cancellation (or it would be stopped when the request ends)
		// We still want to have a context derived from the request's to carry over tracing info
		innerCtx := context.WithoutCancel(ctx)

		link := common.EnvConfig.AppURL + "/lc"
		linkWithCode := link + "/" + oneTimeAccessToken

		// Add redirect path to the link
		if strings.HasPrefix(redirectPath, "/") {
			encodedRedirectPath := url.QueryEscape(redirectPath)
			linkWithCode = linkWithCode + "?redirect=" + encodedRedirectPath
		}

		innerErr := s.emailSender.SendOneTimeAccessEmail(
			innerCtx,
			dbConfig,
			user.FullName(),
			*user.Email,
			user.Locale,
			oneTimeAccessToken,
			link,
			linkWithCode,
			ttl,
		)
		if innerErr != nil {
			slog.ErrorContext(innerCtx, "Failed to send one-time access token email", slog.Any("error", innerErr), slog.String("address", *user.Email))
			return
		}
	})

	return nil
}

func (s *Service) CreateToken(ctx context.Context, userID string, ttl time.Duration, origin auditlogs.Origin) (token string, err error) {
	// Load the user to ensure it exists
	user, err := s.userProvider.GetUser(ctx, userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", apperror.UserNotFound()
	} else if err != nil {
		return "", err
	}

	forbidAdmin, err := adminCodeRestriction(user, origin)
	if err != nil {
		return "", err
	}

	token, err = StoreToken(ctx, s.actorService, TokenState{UserID: user.ID, ForbidAdmin: forbidAdmin, MayEnrollPasskey: true}, ttl)
	if err != nil {
		return "", err
	}
	s.auditLog.Record(ctx, auditlogs.EventLoginCodeCreated, origin, user.ID, auditlogs.Data{"delivery": "link"}, nil)

	return token, nil
}

func (s *Service) ExchangeToken(ctx context.Context, dbConfig *appconfig.AppConfigModel, token, deviceToken, ipAddress, userAgent, browserToken string, remember bool) (model.User, model.LoginTokens, error) {
	actorID := utils.CreateSha256Hash(utils.NormalizeUnambiguousString(token))

	// Consume the token by invoking its actor: this atomically validates it and, if valid, deletes it.
	// It must happen outside of a DB transaction, since invoking an actor while a transaction is open would deadlock on SQLite.
	res, err := s.actorService.Invoke(ctx, TokenActorType, actorID, tokenMethodConsume, tokenConsumeRequest{
		DeviceToken: utils.CreateSha256Hash(deviceToken),
	})
	if err != nil {
		return model.User{}, model.LoginTokens{}, fmt.Errorf("error invoking one-time access token actor: %w", err)
	}

	var consumeRes tokenConsumeResponse
	err = res.Decode(&consumeRes)
	if err != nil {
		return model.User{}, model.LoginTokens{}, fmt.Errorf("error decoding one-time access token actor response: %w", err)
	}

	switch consumeRes.Status {
	case tokenConsumeNotFound:
		return model.User{}, model.LoginTokens{}, apperror.TokenInvalidOrExpired()
	case tokenConsumeOK:
		// All good, continue below
	default:
		return model.User{}, model.LoginTokens{}, fmt.Errorf("unexpected status from one-time access token actor: %s", consumeRes.Status)
	}

	// The token has now been consumed. From this point on, if we hit an error we compensate by restoring the token (this is best-effort).
	user, tokens, err := s.completeTokenExchange(ctx, dbConfig, consumeRes.State, ipAddress, userAgent, browserToken, remember)
	if err != nil {
		s.restoreToken(ctx, actorID, consumeRes.State)
		return model.User{}, model.LoginTokens{}, err
	}

	return user, tokens, nil
}

// completeTokenExchange performs the work that follows consuming a token: loading the user, validating it, and starting a session.
func (s *Service) completeTokenExchange(ctx context.Context, dbConfig *appconfig.AppConfigModel, state TokenState, ipAddress, userAgent, browserToken string, remember bool) (model.User, model.LoginTokens, error) {
	var user model.User
	err := s.db.
		WithContext(ctx).
		Where("id = ?", state.UserID).
		First(&user).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.User{}, model.LoginTokens{}, apperror.TokenInvalidOrExpired()
	} else if err != nil {
		return model.User{}, model.LoginTokens{}, err
	}

	if user.Disabled {
		return model.User{}, model.LoginTokens{}, apperror.UserDisabled()
	}

	// The code's creator couldn't have created it for an admin, so it must not sign in as one either
	if state.ForbidAdmin && user.IsAdmin {
		return model.User{}, model.LoginTokens{}, apperror.TokenInvalidOrExpired()
	}

	// Only a code the user requested themselves is bound to the browser that asked for it, and it stops working once such codes are turned off for them
	if state.DeviceToken != nil {
		var preference model.UserPreference
		err = s.db.WithContext(ctx).Where("user_id = ?", user.ID).First(&preference).Error
		if err != nil {
			return model.User{}, model.LoginTokens{}, err
		}
		codesOff := dbConfig.EmailLoginCodes.String() == appconfig.EmailLoginCodesDisabled || (user.IsAdmin && !dbConfig.EmailLoginCodesForAdmins.IsTrue())
		if codesOff || !wantsLoginCodes(dbConfig, preference.EmailLoginCodes) {
			return model.User{}, model.LoginTokens{}, apperror.TokenInvalidOrExpired()
		}
	}

	// A mailed code only shows that its holder reads that mailbox, which says nothing about the user once their email is another one
	// This is also how a code sent to a mistyped or abandoned address is withdrawn
	if state.Email != "" && (user.Email == nil || *user.Email != state.Email) {
		return model.User{}, model.LoginTokens{}, apperror.TokenInvalidOrExpired()
	}

	// Recognize the receiving browser after the login code has been consumed and the user validated
	// The entry comes before the session, so a sign-in that can't be recorded leaves no session behind
	signIn := s.auditLog.CreateSignIn(ctx, auditlogs.EventOneTimeAccessTokenSignIn, ipAddress, userAgent, user.ID, browserToken, s.db)
	if !signIn.Created {
		return model.User{}, model.LoginTokens{}, errors.New("failed to create login code sign-in audit log")
	}

	sessionToken, err := s.sessions.Create(ctx, user.ID, authenticationMethodOneTimePassword, ipAddress, userAgent, dbConfig.SessionDuration.AsDurationMinutes(), remember, state.MayEnrollPasskey)
	if err != nil {
		return model.User{}, model.LoginTokens{}, err
	}
	s.auditLog.SendSignInNotification(ctx, signIn)

	return user, model.LoginTokens{SessionToken: sessionToken, KnownBrowserToken: signIn.KnownBrowserToken}, nil
}

// restoreToken restores a token that was consumed but whose exchange could not be completed.
// It's a best-effort compensation: if it fails (or the process crashes before it runs) we accept that the token was consumed unnecessarily.
func (s *Service) restoreToken(parentCtx context.Context, actorID string, state TokenState) {
	// Use a context that is not canceled when the original request ends
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parentCtx), 10*time.Second)
	defer cancel()

	_, err := s.actorService.Invoke(ctx, TokenActorType, actorID, TokenMethodRestore, state)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to restore one-time access token after a failed exchange", slog.Any("error", err))
	}
}

// StoreToken generates a new one-time access token and persists it with the state in the actor state store, with a TTL matching its lifetime
// It sets the state's expiry from the TTL
func StoreToken(ctx context.Context, store TokenStore, state TokenState, ttl time.Duration) (token string, err error) {
	token, err = generateToken(ttl)
	if err != nil {
		return "", err
	}

	state.ExpiresAt = time.Now().Round(time.Second).Add(ttl)
	err = store.SetState(ctx, TokenActorType, utils.CreateSha256Hash(token), state, &actor.SetStateOpts{TTL: ttl})
	if err != nil {
		return "", fmt.Errorf("error saving one-time access token state: %w", err)
	}

	return token, nil
}

// DeleteUserTokens deletes every login code of the user
func DeleteUserTokens(ctx context.Context, actorService *actor.Service, userID string) error {
	var after string
	for {
		res, err := actorService.ListStates(ctx, TokenActorType, &actor.ListStatesOpts{IncludeData: true, After: after})
		if err != nil {
			return fmt.Errorf("error listing one-time access tokens: %w", err)
		}

		for _, st := range res.States {
			if st.Data == nil {
				continue
			}
			var state TokenState
			err = st.Data.Decode(&state)
			if err != nil {
				return fmt.Errorf("error decoding one-time access token state: %w", err)
			}
			if state.UserID != userID {
				continue
			}
			_, err = actorService.Invoke(ctx, TokenActorType, st.ActorID, tokenMethodDelete, nil)
			if err != nil {
				return fmt.Errorf("error deleting one-time access token: %w", err)
			}
		}

		after = res.AfterID()
		if after == "" {
			return nil
		}
	}
}

// adminCodeRestriction checks that the origin may create a login code for the user, since signing in as an admin hands over their access
// It reports whether the code must stop working should the user become an admin before it is used
func adminCodeRestriction(user model.User, origin auditlogs.Origin) (forbidAdmin bool, err error) {
	if user.IsAdmin {
		return false, origin.Principal.RequireAdminAccess()
	}
	return origin.Principal.RequireAdminAccess() != nil, nil
}

// generateToken generates the random token value for a one-time access token.
func generateToken(ttl time.Duration) (string, error) {
	// Use the shorter format only for codes that expire within 15 minutes
	tokenLength := longTokenLength
	if ttl <= 15*time.Minute {
		tokenLength = shortTokenLength
	}

	return utils.GenerateRandomUnambiguousString(tokenLength)
}
