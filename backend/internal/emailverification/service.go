package emailverification

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/italypaleale/francis/actor"
	"github.com/lestrrat-go/jwx/v4/jwt"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/internaltoken"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// TokenLifetime is how long a verification link stays valid
const TokenLifetime = 24 * time.Hour

// emailClaim holds the email that a release link removes from the account
const emailClaim = "email"

type EmailSender interface {
	SendEmailVerification(ctx context.Context, dbConfig *appconfig.AppConfigModel, username, userEmail string, userLocale *string, verificationLink string, expiration time.Duration) error
	SendEmailUnconfirmed(ctx context.Context, dbConfig *appconfig.AppConfigModel, username, userEmail string, userLocale *string, releaseLink string, expiration time.Duration) error
}

// SendLimiter limits how many emails one key, which contains the user's ID, may trigger
type SendLimiter interface {
	Allow(ctx context.Context, key string) (allowed bool, retryAfter time.Duration, err error)
}

// ScimSyncScheduler schedules a SCIM sync after a confirmed email change replaced a user's address
type ScimSyncScheduler interface {
	ScheduleSync(ctx context.Context)
}

type Service struct {
	db          *gorm.DB
	actors      *actor.Service
	emailSender EmailSender
	scimSync    ScimSyncScheduler
	sendLimiter SendLimiter
	auditLog    AuditLogger
	// releaseKey signs the links that remove an unconfirmed email from its account
	releaseKey *internaltoken.Key
	appURL     string
}

func newService(db *gorm.DB, actors *actor.Service, emailSender EmailSender, scimSync ScimSyncScheduler, sendLimiter SendLimiter, auditLog AuditLogger, releaseKey *internaltoken.Key, appURL string) *Service {
	return &Service{
		db:          db,
		actors:      actors,
		emailSender: emailSender,
		scimSync:    scimSync,
		sendLimiter: sendLimiter,
		auditLog:    auditLog,
		releaseKey:  releaseKey,
		appURL:      appURL,
	}
}

func (s *Service) loadUser(ctx context.Context, userID string) (model.User, error) {
	var user model.User
	err := s.db.
		WithContext(ctx).
		Where("id = ?", userID).
		First(&user).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.User{}, apperror.UserNotFound()
	}
	return user, err
}

// Send emails a verification link for the user's current email
func (s *Service) Send(ctx context.Context, dbConfig *appconfig.AppConfigModel, userID string) error {
	// Login codes need a confirmed email even while verification is disabled
	if dbConfig.EmailVerification.String() == appconfig.EmailVerificationDisabled && dbConfig.EmailLoginCodes.String() == appconfig.EmailLoginCodesDisabled {
		return apperror.EmailVerificationDisabled()
	}

	user, err := s.loadUser(ctx, userID)
	if err != nil {
		return err
	}
	if user.Email == nil {
		return apperror.UserEmailNotSet()
	}

	err = s.AllowSend(ctx, userID)
	if err != nil {
		return err
	}

	return s.issue(ctx, dbConfig, user, State{Email: *user.Email})
}

// RequestEmailChange emails a verification link to a new address, which replaces the user's current email once the link is used
// Until then the current email stays in effect, so a mistyped address never restricts the account
// It doesn't consume a send itself, the caller calls AllowSend first, so a throttled change can be rejected before anything is saved
func (s *Service) RequestEmailChange(ctx context.Context, dbConfig *appconfig.AppConfigModel, userID, newEmail string) error {
	user, err := s.loadUser(ctx, userID)
	if err != nil {
		return err
	}
	if user.Email == nil {
		return apperror.UserEmailNotSet()
	}

	return s.issue(ctx, dbConfig, user, State{Email: newEmail, ReplacesEmail: *user.Email})
}

// AllowSend consumes one of the user's verification emails, so a single account can't flood an inbox with links
// The limit is per user rather than per IP, so profile edits that send no email are never throttled
func (s *Service) AllowSend(ctx context.Context, userID string) error {
	if s.sendLimiter == nil {
		return nil
	}

	allowed, retryAfter, err := s.sendLimiter.Allow(ctx, userID)
	if err != nil {
		// Fail open like the rate-limit middleware, so a limiter error does not block verification
		slog.WarnContext(ctx, "Rate limiter unavailable, allowing verification email", slog.String("userID", userID), slog.Any("error", err))
		return nil
	}
	if !allowed {
		return apperror.TooManyRequests().WithRetryAfter(retryAfter)
	}

	return nil
}

// PendingEmailChange returns the email change the user still has to confirm, or nil if there is none
func (s *Service) PendingEmailChange(ctx context.Context, userID string) (*EmailChange, error) {
	response, err := s.actors.Peek(ctx, ActorType, userID, methodPendingChange, nil)
	if err != nil {
		return nil, fmt.Errorf("error reading pending email change: %w", err)
	}
	if response == nil {
		return nil, errors.New("email verification actor returned an empty response")
	}

	var pending EmailChange
	err = response.Decode(&pending)
	if err != nil {
		return nil, fmt.Errorf("error decoding pending email change: %w", err)
	}
	if pending.Email == "" {
		return nil, nil
	}

	return &pending, nil
}

// CancelEmailChange drops a pending email change, so its verification link stops working
func (s *Service) CancelEmailChange(ctx context.Context, userID string) error {
	_, err := s.actors.Invoke(ctx, ActorType, userID, methodCancelChange, nil)
	if err != nil {
		return fmt.Errorf("error canceling email change: %w", err)
	}
	return nil
}

// issue stores a new verification token for the state's email and emails the verification link to that address
// Issuing replaces any outstanding token, so only the most recent link works
func (s *Service) issue(ctx context.Context, dbConfig *appconfig.AppConfigModel, user model.User, state State) error {
	token, err := utils.GenerateRandomAlphanumericString(32)
	if err != nil {
		return err
	}

	// Persist the token hash in the email verification actor for this user
	state.TokenHash = utils.CreateSha256Hash(token)
	state.ExpiresAt = time.Now().Add(TokenLifetime)
	_, err = s.actors.Invoke(ctx, ActorType, user.ID, MethodIssue, state)
	if err != nil {
		return fmt.Errorf("error issuing email verification token: %w", err)
	}

	// Send the email verification message to the address being verified
	err = s.emailSender.SendEmailVerification(
		ctx,
		dbConfig,
		user.Username,
		state.Email,
		user.Locale,
		s.appURL+"/verify-email?token="+token,
		TokenLifetime,
	)
	if err != nil {
		// If the email delivery fails, discard the token in the actor to avoid leaving a valid token in the system
		s.discardAfterSendFailure(ctx, user.ID, state.TokenHash)
		return err
	}

	return nil
}

func (s *Service) Verify(ctx context.Context, userID, token string, origin auditlogs.Origin) error {
	// Consume the token in the email verification actor for this user
	response, err := s.actors.Invoke(ctx, ActorType, userID, methodConsume, tokenRequest{
		TokenHash: utils.CreateSha256Hash(token),
	})
	if err != nil {
		return fmt.Errorf("error consuming email verification token: %w", err)
	}

	var result consumeResponse
	if response == nil {
		return errors.New("email verification actor returned an empty response")
	}
	err = response.Decode(&result)
	if err != nil {
		return fmt.Errorf("error decoding email verification actor response: %w", err)
	}
	if result.Status != consumeOK {
		return apperror.InvalidEmailVerificationToken()
	}

	// Mark the email as verified
	// A verified account is no longer deleted for missing the signup verification deadline
	updates := map[string]any{
		"email_verified":              true,
		"email_verification_deadline": nil,
		"email_unconfirmed":           false,
		"updated_at":                  new(datatype.DateTime(time.Now())),
	}
	query := s.db.
		WithContext(ctx).
		Model(&model.User{}).
		Where("id = ?", userID)

	// A token for an email change also moves the new address into place, unless the email was changed another way in the meantime
	// A token for the current email only applies while the email is still the one the token was issued for
	isEmailChange := result.State.ReplacesEmail != ""
	if isEmailChange {
		updates["email"] = result.State.Email
		// An admin's email only changes with admin access, so a change requested before the user became an admin no longer applies
		query = query.Where("email = ? AND is_admin = ?", result.State.ReplacesEmail, false)
	} else {
		// Postgres compares the email column after lowercasing, which turns the İ of another domain into i, so it has to compare plain text
		query = query.Where("CAST(email AS TEXT) = ?", result.State.Email)
	}

	update := query.Updates(updates)
	if errors.Is(update.Error, gorm.ErrDuplicatedKey) {
		// Another account took the new address while the change was waiting for confirmation
		return apperror.AlreadyInUse("email")
	}
	if update.Error != nil {
		// If the database update fails, restore the token in the actor to allow the user to retry verification
		s.restoreAfterDatabaseFailure(ctx, userID, result.State)
		return update.Error
	}
	if update.RowsAffected != 1 {
		return apperror.InvalidEmailVerificationToken()
	}

	if isEmailChange {
		s.auditLog.Record(ctx, auditlogs.EventEmailChanged, origin, userID, auditlogs.Data{"email": result.State.Email, "previousEmail": result.State.ReplacesEmail}, nil)
	} else {
		s.auditLog.Record(ctx, auditlogs.EventEmailVerified, origin, userID, auditlogs.Data{"email": result.State.Email}, nil)
	}

	// Service providers have to learn about the new address, or that the account may sign in now
	if s.scimSync != nil {
		s.scimSync.ScheduleSync(ctx)
	}

	return nil
}

// SendUnconfirmed tells the owner of a mailbox that a login code was requested for an account whose email was never confirmed
// The email links to the account settings, where the account's user can confirm it, and to a page where anyone else who owns the mailbox can remove it from the account
func (s *Service) SendUnconfirmed(ctx context.Context, dbConfig *appconfig.AppConfigModel, user model.User) error {
	// Anyone can request login codes from many addresses, which must not flood a stranger's mailbox
	// No sign-in depends on this email, so the ones over the limit are dropped, and it has a budget of its own so that it can't use up the verification emails
	err := s.AllowSend(ctx, "unconfirmed-"+user.ID)
	if err != nil {
		return nil //nolint:nilerr
	}

	token, err := jwt.NewBuilder().
		Subject(user.ID).
		Claim(emailClaim, *user.Email).
		Expiration(time.Now().Add(TokenLifetime)).
		Build()
	if err != nil {
		return fmt.Errorf("failed to build email release token: %w", err)
	}
	signed, err := s.releaseKey.Sign(token)
	if err != nil {
		return fmt.Errorf("failed to sign email release token: %w", err)
	}

	return s.emailSender.SendEmailUnconfirmed(ctx, dbConfig, user.Username, *user.Email, user.Locale, s.appURL+"/release-email?token="+signed, TokenLifetime)
}

// Release removes the email named by the token from its account, so the owner of the mailbox can use it for their own
func (s *Service) Release(ctx context.Context, token string) error {
	parsed, err := s.releaseKey.Parse(token)
	if err != nil {
		return apperror.TokenInvalidOrExpired()
	}
	userID, _ := parsed.Subject()
	email, err := jwt.Get[string](parsed, emailClaim)
	if err != nil {
		return apperror.TokenInvalidOrExpired()
	}

	// An email that was confirmed or replaced since the link was sent stays
	update := s.db.
		WithContext(ctx).
		Model(&model.User{}).
		Where("id = ? AND email = ? AND email_unconfirmed = ?", userID, email, true).
		Updates(map[string]any{
			"email":             nil,
			"email_unconfirmed": false,
			"updated_at":        new(datatype.DateTime(time.Now())),
		})
	if update.Error != nil {
		return update.Error
	}
	if update.RowsAffected != 1 {
		return apperror.TokenInvalidOrExpired()
	}

	// The account's user can read this entry, so it leaves out the IP address and browser of the person who owns the mailbox
	s.auditLog.Record(ctx, auditlogs.EventEmailChanged, auditlogs.Origin{}, userID, auditlogs.Data{"previousEmail": email}, nil)

	if s.scimSync != nil {
		s.scimSync.ScheduleSync(ctx)
	}

	return nil
}

func (s *Service) discardAfterSendFailure(parentCtx context.Context, userID, tokenHash string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parentCtx), 10*time.Second)
	defer cancel()

	_, err := s.actors.Invoke(ctx, ActorType, userID, methodDiscard, tokenRequest{TokenHash: tokenHash})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to discard email verification token after email delivery failed", slog.Any("error", err))
	}
}

func (s *Service) restoreAfterDatabaseFailure(parentCtx context.Context, userID string, state State) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parentCtx), 10*time.Second)
	defer cancel()

	_, err := s.actors.Invoke(ctx, ActorType, userID, methodRestore, state)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to restore email verification token after the database update failed", slog.Any("error", err))
	}
}
