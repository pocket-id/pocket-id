package devicelogin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/italypaleale/francis/actor"
	"github.com/italypaleale/francis/builtin/signal"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/iplocation"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

const (
	RequestDuration     = 5 * time.Minute
	PollingInterval     = 3
	longPollingDuration = 25 * time.Second
	// maxLongPolls stays below the 100 calls one replica may have running on another, so waiting requests can't block the others
	maxLongPolls           = 50
	signalCompleteTimeout  = 10 * time.Second
	codePrefix             = "P"
	codeRandomLength       = 7
	reauthenticationMaxAge = time.Minute
	// authenticationMethodMultipleChannel is the "amr" value of RFC 8176 for a sign-in that another device approved
	authenticationMethodMultipleChannel = "mca"
)

type Service struct {
	actService *actor.Service
	decisions  *signal.SignalService
	db         *gorm.DB
	sessions   Sessions
	reauth     ReauthenticationTokenConsumer
	auditLog   AuditLogger
	ipLocator  iplocation.Resolver
	longPolls  chan struct{}
}

type VerificationInfo struct {
	UserCode  string
	Device    string
	IPAddress string
	Country   string
	City      string
	ExpiresAt datatype.DateTime
}

func NewService(actService *actor.Service, decisions *signal.SignalService, db *gorm.DB, sessions Sessions, reauth ReauthenticationTokenConsumer, auditLog AuditLogger, ipLocator iplocation.Resolver) *Service {
	return &Service{
		actService: actService,
		decisions:  decisions,
		db:         db,
		sessions:   sessions,
		reauth:     reauth,
		auditLog:   auditLog,
		ipLocator:  ipLocator,
		longPolls:  make(chan struct{}, maxLongPolls),
	}
}

func (s *Service) Create(ctx context.Context, dbConfig *appconfig.AppConfigModel, ipAddress, userAgent string) (Request, string, error) {
	if !dbConfig.DeviceLoginEnabled.IsTrue() {
		return Request{}, "", apperror.DeviceLoginDisabled()
	}

	// Bind the public request to a separate high-entropy secret that never enters the QR code
	deviceToken, err := utils.GenerateRandomAlphanumericString(32)
	if err != nil {
		return Request{}, "", err
	}
	deviceTokenHash := utils.CreateSha256Hash(deviceToken)

	// Retry code generation because of the small but non-zero chance of a live actor collision
	for range 3 {
		code, codeErr := newUserCode()
		if codeErr != nil {
			return Request{}, "", codeErr
		}

		result, err := s.invoke(ctx, code, requestActorMethodCreate, requestActorCreateInput{
			Code:            code,
			DeviceTokenHash: deviceTokenHash,
			IPAddress:       ipAddress,
			UserAgent:       utils.TruncateUserAgent(userAgent),
		})
		if err != nil {
			return Request{}, "", err
		}
		if result.Code == requestActorResultCollision {
			continue
		}
		err = actorResultError(result.Code)
		if err != nil {
			return Request{}, "", err
		}

		return Request{
			ID:        code,
			Code:      code,
			Status:    result.Status,
			ExpiresAt: datatype.DateTime(result.ExpiresAt),
		}, deviceToken, nil
	}

	return Request{}, "", errors.New("failed to generate a unique device login code")
}

func (s *Service) Inspect(ctx context.Context, dbConfig *appconfig.AppConfigModel, code string) (VerificationInfo, error) {
	if !dbConfig.DeviceLoginEnabled.IsTrue() {
		return VerificationInfo{}, apperror.DeviceLoginDisabled()
	}

	actorID := normalizeUserCode(code)

	// Read the pending actor state without taking an exclusive actor turn
	result, err := s.peek(ctx, actorID, requestActorMethodInspect, nil)
	if err != nil {
		return VerificationInfo{}, err
	}

	err = actorResultError(result.Code)
	if err != nil {
		return VerificationInfo{}, err
	}

	country, city, err := s.ipLocator.GetLocationByIP(ctx, result.IPAddress)
	if err != nil {
		slog.WarnContext(ctx, "Failed to get device login request IP location", slog.String("ip", result.IPAddress), slog.Any("error", err))
	}

	return VerificationInfo{
		UserCode:  result.UserCode,
		Device:    s.auditLog.DeviceStringFromUserAgent(result.UserAgent),
		IPAddress: result.IPAddress,
		Country:   country,
		City:      city,
		ExpiresAt: datatype.DateTime(result.ExpiresAt),
	}, nil
}

func (s *Service) Decide(ctx context.Context, dbConfig *appconfig.AppConfigModel, code, decision, userID, sessionID, reauthenticationToken string) error {
	if !dbConfig.DeviceLoginEnabled.IsTrue() {
		return apperror.DeviceLoginDisabled()
	}

	actorID := normalizeUserCode(code)

	// Consume the fresh passkey proof outside the actor before approving the request
	if decision == "approve" {
		if err := s.consumeReauthenticationProof(ctx, reauthenticationToken, userID); err != nil {
			return err
		}
	}

	// Let the actor serialize the decision with every competing exchange
	result, err := s.invoke(ctx, actorID, requestActorMethodDecide, requestActorDecisionInput{
		Decision:  decision,
		UserID:    userID,
		SessionID: sessionID,
	})
	if err != nil {
		return err
	}
	err = actorResultError(result.Code)
	if err != nil {
		return err
	}

	// Release the waiting device's long poll, which otherwise only sees the decision on its next poll
	// The signal outlives the request context so an approver disconnecting right after the decision still wakes the waiting device
	completeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), signalCompleteTimeout)
	defer cancel()
	err = s.decisions.Complete(completeCtx, actorID, nil)
	if err != nil {
		slog.WarnContext(ctx, "Failed to signal device login decision", slog.Any("error", err))
	}
	return nil
}

func (s *Service) Exchange(ctx context.Context, dbConfig *appconfig.AppConfigModel, requestID, deviceToken, ipAddress, userAgent, browserToken string, remember bool) (dto.UserDto, model.LoginTokens, RequestStatus, error) {
	// Requests that were opened before the setting was turned off can't be exchanged either
	if !dbConfig.DeviceLoginEnabled.IsTrue() {
		return dto.UserDto{}, model.LoginTokens{}, "", apperror.DeviceLoginDisabled()
	}

	sessionDuration := dbConfig.SessionDuration.AsDurationMinutes()
	if requestID == "" || deviceToken == "" || sessionDuration <= 0 {
		return dto.UserDto{}, model.LoginTokens{}, "", apperror.DeviceLoginRequestInvalidOrExpired()
	}

	deviceTokenHash := utils.CreateSha256Hash(deviceToken)
	result, err := s.poll(ctx, requestID, deviceTokenHash)
	if err != nil {
		return dto.UserDto{}, model.LoginTokens{}, result.Status, err
	}

	// Hold a pending request open until the decision signal fires, so a decision on any replica answers it at once without polling the actor
	if result.Status == RequestStatusPending {
		select {
		case s.longPolls <- struct{}{}:
		default:
			// Too many requests are waiting already, so this one is answered at once and the device asks again after the polling interval
			return dto.UserDto{}, model.LoginTokens{}, RequestStatusPending, nil
		}
		waitCtx, cancel := context.WithTimeout(ctx, min(longPollingDuration, time.Until(result.ExpiresAt)))
		_, err = s.decisions.Wait(waitCtx, requestID)
		cancel()
		<-s.longPolls
		if err != nil && (ctx.Err() != nil || !errors.Is(err, context.DeadlineExceeded)) {
			return dto.UserDto{}, model.LoginTokens{}, "", err
		}

		// Read the request again because the signal only says that it was decided, and a timed out wait may have outlived the request
		result, err = s.poll(ctx, requestID, deviceTokenHash)
		if err != nil {
			return dto.UserDto{}, model.LoginTokens{}, result.Status, err
		}
	}

	switch result.Status {
	case RequestStatusPending:
		return dto.UserDto{}, model.LoginTokens{}, RequestStatusPending, nil
	case RequestStatusDenied:
		return dto.UserDto{}, model.LoginTokens{}, result.Status, apperror.DeviceLoginDenied()
	case RequestStatusApproved:
		// Handled below
	default:
		return dto.UserDto{}, model.LoginTokens{}, "", apperror.DeviceLoginRequestInvalidOrExpired()
	}

	// Validate the approved user before consuming so lookup failures leave the request untouched
	user, userDTO, err := s.loadExchangeUser(ctx, result.UserID)
	if err != nil {
		return dto.UserDto{}, model.LoginTokens{}, result.Status, err
	}

	// Signing out the device that approved, such as a stolen one, must also stop a request it approved shortly before
	active, err := s.sessions.IsActive(ctx, result.UserID, result.SessionID)
	if err != nil {
		return dto.UserDto{}, model.LoginTokens{}, result.Status, err
	}
	if !active {
		return dto.UserDto{}, model.LoginTokens{}, result.Status, apperror.DeviceLoginRequestInvalidOrExpired()
	}

	// Consume inside the actor so only one concurrent exchange can mint a token
	consume, err := s.invoke(ctx, requestID, requestActorMethodConsume, requestActorConsumeInput{
		DeviceTokenHash: deviceTokenHash,
	})
	if err != nil {
		return dto.UserDto{}, model.LoginTokens{}, "", err
	}

	err = actorResultError(consume.Code)
	if err != nil {
		return dto.UserDto{}, model.LoginTokens{}, consume.Status, err
	}

	// The waiting device did not perform WebAuthn itself, so its session must not count as a passkey sign-in
	sessionToken, err := s.sessions.Create(ctx, user.ID, authenticationMethodMultipleChannel, ipAddress, userAgent, sessionDuration, remember, false)
	if err != nil {
		return dto.UserDto{}, model.LoginTokens{}, consume.Status, err
	}

	// Record the successful remote sign-in after the request has been consumed
	signIn := s.auditLog.CreateSignIn(ctx, auditlogs.EventRemoteSignIn, ipAddress, userAgent, user.ID, browserToken, s.db)
	if !signIn.Created {
		return dto.UserDto{}, model.LoginTokens{}, consume.Status, errors.New("failed to create device login audit log")
	}

	s.auditLog.SendSignInNotification(ctx, signIn)
	return userDTO, model.LoginTokens{SessionToken: sessionToken, KnownBrowserToken: signIn.KnownBrowserToken}, consume.Status, nil
}

// poll reads the request from the actor's activation cache and validates the device binding
func (s *Service) poll(ctx context.Context, requestID, deviceTokenHash string) (requestActorResult, error) {
	result, err := s.peek(ctx, requestID, requestActorMethodPoll, requestActorPollInput{DeviceTokenHash: deviceTokenHash})
	if err != nil {
		return requestActorResult{}, err
	}
	return result, actorResultError(result.Code)
}

func (s *Service) consumeReauthenticationProof(ctx context.Context, token, userID string) error {
	if token == "" {
		return apperror.ReauthenticationRequired()
	}

	tx := s.db.WithContext(ctx).Begin()
	if tx.Error != nil {
		return tx.Error
	}
	defer tx.Rollback()

	reauthenticatedAt, err := s.reauth.ConsumeReauthenticationToken(ctx, tx, token, userID)
	if err != nil {
		if apperror.IsCode(err, apperror.CodeReauthenticationRequired) {
			return apperror.ReauthenticationRequired()
		}
		return err
	}
	if time.Since(reauthenticatedAt) > reauthenticationMaxAge {
		return apperror.ReauthenticationRequired()
	}

	if err = tx.Commit().Error; err != nil {
		return fmt.Errorf("error committing database transaction: %w", err)
	}
	return nil
}

func (s *Service) loadExchangeUser(ctx context.Context, userID string) (model.User, dto.UserDto, error) {
	var user model.User
	err := s.db.WithContext(ctx).First(&user, "id = ?", userID).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return model.User{}, dto.UserDto{}, apperror.DeviceLoginRequestInvalidOrExpired()
	case err != nil:
		return model.User{}, dto.UserDto{}, err
	case user.Disabled:
		return model.User{}, dto.UserDto{}, apperror.UserDisabled()
	}

	var userDTO dto.UserDto
	if err = dto.MapStruct(user, &userDTO); err != nil {
		return model.User{}, dto.UserDto{}, fmt.Errorf("failed to map exchanged device login user: %w", err)
	}

	return user, userDTO, nil
}

func normalizeUserCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	return utils.NormalizeUnambiguousString(code)
}

func (s *Service) invoke(ctx context.Context, actorID, method string, input any) (requestActorResult, error) {
	envelope, err := s.actService.Invoke(ctx, requestActorType, actorID, method, input)
	if err != nil {
		return requestActorResult{}, err
	}

	return decodeActorResult(envelope)
}

func (s *Service) peek(ctx context.Context, actorID, method string, input any) (requestActorResult, error) {
	envelope, err := s.actService.Peek(ctx, requestActorType, actorID, method, input)
	if err != nil {
		return requestActorResult{}, err
	}

	return decodeActorResult(envelope)
}

func decodeActorResult(envelope actor.Envelope) (requestActorResult, error) {
	if envelope == nil {
		return requestActorResult{}, errors.New("device login actor returned an empty response")
	}

	var result requestActorResult
	err := envelope.Decode(&result)
	if err != nil {
		return requestActorResult{}, fmt.Errorf("failed to decode device login actor response: %w", err)
	}
	return result, nil
}

func actorResultError(code requestActorResultCode) error {
	switch code {
	case requestActorResultNone:
		return nil
	case requestActorResultCollision:
		return errors.New("unexpected live device login actor collision")
	case requestActorResultInvalid:
		return apperror.DeviceLoginRequestInvalidOrExpired()
	case requestActorResultDenied:
		return apperror.DeviceLoginDenied()
	default:
		return fmt.Errorf("unsupported device login actor result %q", code)
	}
}

func newUserCode() (string, error) {
	randomCode, err := utils.GenerateRandomUppercaseUnambiguousString(codeRandomLength)
	if err != nil {
		return "", err
	}

	return codePrefix + randomCode, nil
}
