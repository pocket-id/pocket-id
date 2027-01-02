package emailverification

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/italypaleale/francis/actor"
	"github.com/italypaleale/francis/host/local"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/internaltoken"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

type testEmailSender struct {
	err          error
	sent         []sentVerificationEmail
	releaseLinks []string
}

func (s *testEmailSender) SendEmailUnconfirmed(_ context.Context, _ *appconfig.AppConfigModel, _, _ string, _ *string, releaseLink string, _ time.Duration) error {
	s.releaseLinks = append(s.releaseLinks, releaseLink)
	return nil
}

type sentVerificationEmail struct {
	username         string
	userEmail        string
	verificationLink string
}

func (s *testEmailSender) SendEmailVerification(_ context.Context, _ *appconfig.AppConfigModel, username, userEmail string, _ *string, verificationLink string, _ time.Duration) error {
	if s.err != nil {
		return s.err
	}

	s.sent = append(s.sent, sentVerificationEmail{
		username:         username,
		userEmail:        userEmail,
		verificationLink: verificationLink,
	})
	return nil
}

type exhaustedSendLimiter struct{}

func (exhaustedSendLimiter) Allow(_ context.Context, _ string) (bool, time.Duration, error) {
	return false, time.Minute, nil
}

type fakeAuditLogger struct {
	events []auditlogs.Event
	data   []auditlogs.Data
}

func (f *fakeAuditLogger) Record(_ context.Context, event auditlogs.Event, _ auditlogs.Origin, _ string, data auditlogs.Data, _ *gorm.DB) {
	f.events = append(f.events, event)
	f.data = append(f.data, data)
}

type fakeScimSync struct {
	scheduled int
}

func (f *fakeScimSync) ScheduleSync(context.Context) {
	f.scheduled++
}

func newServiceForTest(t *testing.T, emailSender *testEmailSender) (*Service, *local.Host, *gorm.DB) {
	t.Helper()

	db := testutils.NewDatabaseForTest(t)
	service, host := newServiceWithDatabaseForTest(t, db, emailSender)
	return service, host, db
}

func newServiceWithDatabaseForTest(t *testing.T, db *gorm.DB, emailSender *testEmailSender) (*Service, *local.Host) {
	t.Helper()

	releaseKey, err := internaltoken.NewKeysFromSecret(make([]byte, 32)).Key(internaltoken.PurposeEmailRelease, "https://id.example.test")
	require.NoError(t, err)

	var service *Service
	host := testutils.NewActorHostForTest(t, func(t *testing.T, host *local.Host) {
		require.NoError(t, host.RegisterActor(ActorType, NewActor))
		service = newService(db, host.Service(), emailSender, nil, nil, &fakeAuditLogger{}, releaseKey, "https://id.example.test")
	})
	require.NotNil(t, service)

	return service, host
}

func createTestUser(t *testing.T, db *gorm.DB, userID, address string) model.User {
	t.Helper()

	user := model.User{
		ID:        userID,
		Username:  userID,
		Email:     &address,
		FirstName: "Test",
		LastName:  "User",
	}
	require.NoError(t, db.Create(&user).Error)

	return user
}

func verificationTokenFromEmail(t *testing.T, sentEmail sentVerificationEmail) string {
	t.Helper()

	verificationURL, err := url.Parse(sentEmail.verificationLink)
	require.NoError(t, err)

	token := verificationURL.Query().Get("token")
	require.NotEmpty(t, token)
	return token
}

func TestSendBindsAddressAndReplacesOutstandingToken(t *testing.T) {
	emailSender := &testEmailSender{}
	service, host, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-1", "user@example.test")

	require.NoError(t, service.Send(t.Context(), &appconfig.AppConfigModel{}, user.ID))
	require.Equal(t, user.Username, emailSender.sent[0].username, "the user's own choice of name must not reach an address nobody has confirmed")
	firstToken := verificationTokenFromEmail(t, emailSender.sent[0])
	require.NoError(t, service.Send(t.Context(), &appconfig.AppConfigModel{}, user.ID))
	secondToken := verificationTokenFromEmail(t, emailSender.sent[1])

	var state State
	require.NoError(t, host.GetState(t.Context(), ActorType, user.ID, &state))
	require.Equal(t, "user@example.test", state.Email)
	require.Equal(t, utils.CreateSha256Hash(secondToken), state.TokenHash)
	require.NotEqual(t, firstToken, secondToken)
	require.Len(t, emailSender.sent, 2)
}

func TestSendIsRejectedWhenVerificationIsDisabled(t *testing.T) {
	emailSender := &testEmailSender{}
	service, _, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-disabled", "user@example.test")

	config := &appconfig.AppConfigModel{EmailVerification: appconfig.EmailVerificationDisabled, EmailLoginCodes: appconfig.EmailLoginCodesDisabled}
	err := service.Send(t.Context(), config, user.ID)
	require.True(t, apperror.IsCode(err, apperror.CodeEmailVerificationDisabled))
	require.Empty(t, emailSender.sent)

	// Login codes only go to a confirmed email, so users can confirm theirs while codes are on
	config.EmailLoginCodes = appconfig.EmailLoginCodesEnabled
	require.NoError(t, service.Send(t.Context(), config, user.ID))
	require.Len(t, emailSender.sent, 1)
}

func TestVerifyConsumesTokenAndMarksBoundAddressVerified(t *testing.T) {
	emailSender := &testEmailSender{}
	service, host, db := newServiceForTest(t, emailSender)
	scimSync := &fakeScimSync{}
	service.scimSync = scimSync
	user := createTestUser(t, db, "user-2", "user@example.test")

	require.NoError(t, service.Send(t.Context(), &appconfig.AppConfigModel{}, user.ID))
	token := verificationTokenFromEmail(t, emailSender.sent[0])
	require.NoError(t, service.Verify(t.Context(), user.ID, token, auditlogs.Origin{}))

	var updated model.User
	require.NoError(t, db.Where("id = ?", user.ID).First(&updated).Error)
	require.True(t, updated.EmailVerified)

	// Service providers hold the account back until its email is verified, so they have to learn that it is
	require.Equal(t, 1, scimSync.scheduled)
	auditLog := service.auditLog.(*fakeAuditLogger)
	require.Equal(t, []auditlogs.Event{auditlogs.EventEmailVerified}, auditLog.events)
	require.Equal(t, auditlogs.Data{"email": "user@example.test"}, auditLog.data[0])

	var state State
	require.ErrorIs(t, host.GetState(t.Context(), ActorType, user.ID, &state), actor.ErrStateNotFound)
}

func TestVerifyClearsSignupDeadline(t *testing.T) {
	emailSender := &testEmailSender{}
	service, _, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-deadline", "user@example.test")
	require.NoError(t, db.Model(&user).Update("email_verification_deadline", datatype.DateTime(time.Now().Add(time.Hour))).Error)

	require.NoError(t, service.Send(t.Context(), &appconfig.AppConfigModel{}, user.ID))
	token := verificationTokenFromEmail(t, emailSender.sent[0])
	require.NoError(t, service.Verify(t.Context(), user.ID, token, auditlogs.Origin{}))

	var updated model.User
	require.NoError(t, db.Where("id = ?", user.ID).First(&updated).Error)
	require.True(t, updated.EmailVerified)
	require.Nil(t, updated.EmailVerificationDeadline)
}

func TestVerifyRejectsTokenAfterAddressChanges(t *testing.T) {
	emailSender := &testEmailSender{}
	service, host, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-3", "attacker-controlled@example.test")

	require.NoError(t, service.Send(t.Context(), &appconfig.AppConfigModel{}, user.ID))
	token := verificationTokenFromEmail(t, emailSender.sent[0])
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", user.ID).Updates(map[string]any{
		"email":          "victim@example.test",
		"email_verified": false,
	}).Error)

	err := service.Verify(t.Context(), user.ID, token, auditlogs.Origin{})
	require.True(t, apperror.IsCode(err, apperror.CodeEmailVerificationTokenInvalid))

	var updated model.User
	require.NoError(t, db.Where("id = ?", user.ID).First(&updated).Error)
	require.Equal(t, "victim@example.test", *updated.Email)
	require.False(t, updated.EmailVerified)

	var state State
	require.ErrorIs(t, host.GetState(t.Context(), ActorType, user.ID, &state), actor.ErrStateNotFound)
}

// Postgres treats İ and i as the same letter, although they are different domains with different mailboxes
func TestVerifyRejectsTokenOfLookalikeAddress(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		emailSender := &testEmailSender{}
		service, _ := newServiceWithDatabaseForTest(t, db, emailSender)
		user := createTestUser(t, db, "7f1c0f6e-3f0b-4c36-9d57-0c6d6a2f4a11", "victim@gmaİl.test")

		require.NoError(t, service.Send(t.Context(), &appconfig.AppConfigModel{}, user.ID))
		token := verificationTokenFromEmail(t, emailSender.sent[0])
		require.NoError(t, db.Model(&user).Update("email", "victim@gmail.test").Error)
		require.True(t, apperror.IsCode(service.Verify(t.Context(), user.ID, token, auditlogs.Origin{}), apperror.CodeEmailVerificationTokenInvalid))
	})
}

func TestVerifyDoesNotConsumeStateForWrongToken(t *testing.T) {
	emailSender := &testEmailSender{}
	service, host, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-4", "user@example.test")

	require.NoError(t, service.Send(t.Context(), &appconfig.AppConfigModel{}, user.ID))

	err := service.Verify(t.Context(), user.ID, "wrong-verification-code", auditlogs.Origin{})
	require.True(t, apperror.IsCode(err, apperror.CodeEmailVerificationTokenInvalid))

	var state State
	require.NoError(t, host.GetState(t.Context(), ActorType, user.ID, &state))
	require.NotEmpty(t, state.TokenHash)
}

func TestVerifyRejectsExpiredToken(t *testing.T) {
	emailSender := &testEmailSender{}
	service, host, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-expired", "user@example.test")
	token := "expired-verification-token"

	require.NoError(t, host.SetState(t.Context(), ActorType, user.ID, State{
		TokenHash: utils.CreateSha256Hash(token),
		Email:     *user.Email,
		ExpiresAt: time.Now().Add(time.Hour),
	}, &actor.SetStateOpts{TTL: time.Millisecond}))
	require.Eventually(t, func() bool {
		var state State
		return errors.Is(host.GetState(t.Context(), ActorType, user.ID, &state), actor.ErrStateNotFound)
	}, time.Second, time.Millisecond)

	err := service.Verify(t.Context(), user.ID, token, auditlogs.Origin{})
	require.True(t, apperror.IsCode(err, apperror.CodeEmailVerificationTokenInvalid))

	var updated model.User
	require.NoError(t, db.Where("id = ?", user.ID).First(&updated).Error)
	require.False(t, updated.EmailVerified)
}

func TestVerifyRestoresActorStateAfterDatabaseWriteFailure(t *testing.T) {
	emailSender := &testEmailSender{}
	service, host, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-restore", "user@example.test")

	require.NoError(t, service.Send(t.Context(), &appconfig.AppConfigModel{}, user.ID))
	token := verificationTokenFromEmail(t, emailSender.sent[0])

	forcedError := errors.New("forced database write failure")
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register("test:fail-email-verification-update", func(tx *gorm.DB) {
		_ = tx.AddError(forcedError)
	}))

	require.ErrorIs(t, service.Verify(t.Context(), user.ID, token, auditlogs.Origin{}), forcedError)

	var state State
	require.NoError(t, host.GetState(t.Context(), ActorType, user.ID, &state))
	require.Equal(t, utils.CreateSha256Hash(token), state.TokenHash)
	require.Equal(t, *user.Email, state.Email)
}

func TestVerifyPreservesNewActorStateAfterDatabaseWriteFailure(t *testing.T) {
	emailSender := &testEmailSender{}
	service, host, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-concurrent-issue", "user@example.test")

	require.NoError(t, service.Send(t.Context(), &appconfig.AppConfigModel{}, user.ID))
	token := verificationTokenFromEmail(t, emailSender.sent[0])
	replacement := State{
		TokenHash: "new-token-hash",
		Email:     *user.Email,
		ExpiresAt: time.Now().Add(time.Hour),
	}

	forcedError := errors.New("forced database write failure")
	require.NoError(t, db.Callback().Update().Before("gorm:update").Register("test:issue-token-before-email-verification-update-fails", func(tx *gorm.DB) {
		_, err := host.Service().Invoke(tx.Statement.Context, ActorType, user.ID, MethodIssue, replacement)
		if err != nil {
			_ = tx.AddError(err)
			return
		}
		_ = tx.AddError(forcedError)
	}))

	require.ErrorIs(t, service.Verify(t.Context(), user.ID, token, auditlogs.Origin{}), forcedError)

	var state State
	require.NoError(t, host.GetState(t.Context(), ActorType, user.ID, &state))
	require.Equal(t, replacement.TokenHash, state.TokenHash)
	require.Equal(t, replacement.Email, state.Email)
	require.True(t, replacement.ExpiresAt.Equal(state.ExpiresAt))
}

func TestSendDiscardsTokenWhenEmailDeliveryFails(t *testing.T) {
	emailSender := &testEmailSender{err: errors.New("delivery failed")}
	service, host, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-5", "user@example.test")

	require.ErrorContains(t, service.Send(t.Context(), &appconfig.AppConfigModel{}, user.ID), "delivery failed")

	var state State
	require.ErrorIs(t, host.GetState(t.Context(), ActorType, user.ID, &state), actor.ErrStateNotFound)
}

func TestSendRejectsThrottledUserWithoutIssuingToken(t *testing.T) {
	emailSender := &testEmailSender{}
	service, host, db := newServiceForTest(t, emailSender)
	service.sendLimiter = exhaustedSendLimiter{}
	user := createTestUser(t, db, "user-throttled", "user@example.test")

	err := service.Send(t.Context(), &appconfig.AppConfigModel{}, user.ID)
	require.True(t, apperror.IsCode(err, apperror.CodeRateLimited))
	require.Empty(t, emailSender.sent)

	var state State
	require.ErrorIs(t, host.GetState(t.Context(), ActorType, user.ID, &state), actor.ErrStateNotFound)
}

func TestRequestEmailChangeSendsLinkToNewAddressAndKeepsCurrentEmail(t *testing.T) {
	emailSender := &testEmailSender{}
	service, _, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-change", "old@example.test")
	require.NoError(t, db.Model(&user).Update("email_verified", true).Error)

	require.NoError(t, service.RequestEmailChange(t.Context(), &appconfig.AppConfigModel{}, user.ID, "new@example.test"))
	require.Len(t, emailSender.sent, 1)
	require.Equal(t, "new@example.test", emailSender.sent[0].userEmail)

	pending, err := service.PendingEmailChange(t.Context(), user.ID)
	require.NoError(t, err)
	require.NotNil(t, pending)
	require.Equal(t, "new@example.test", pending.Email)

	var unchanged model.User
	require.NoError(t, db.Where("id = ?", user.ID).First(&unchanged).Error)
	require.Equal(t, "old@example.test", *unchanged.Email)
	require.True(t, unchanged.EmailVerified)
}

func TestVerifyEmailChangeReplacesEmail(t *testing.T) {
	emailSender := &testEmailSender{}
	service, _, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-confirm", "old@example.test")

	require.NoError(t, service.RequestEmailChange(t.Context(), &appconfig.AppConfigModel{}, user.ID, "new@example.test"))
	token := verificationTokenFromEmail(t, emailSender.sent[0])
	require.NoError(t, service.Verify(t.Context(), user.ID, token, auditlogs.Origin{}))

	var updated model.User
	require.NoError(t, db.Where("id = ?", user.ID).First(&updated).Error)
	require.Equal(t, "new@example.test", *updated.Email)
	require.True(t, updated.EmailVerified)
	auditLog := service.auditLog.(*fakeAuditLogger)
	require.Equal(t, []auditlogs.Event{auditlogs.EventEmailChanged}, auditLog.events)
	require.Equal(t, auditlogs.Data{"email": "new@example.test", "previousEmail": "old@example.test"}, auditLog.data[0])

	pending, err := service.PendingEmailChange(t.Context(), user.ID)
	require.NoError(t, err)
	require.Nil(t, pending)
}

func TestVerifyEmailChangeRejectsTokenAfterEmailChangedElsewhere(t *testing.T) {
	emailSender := &testEmailSender{}
	service, _, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-admin-changed", "old@example.test")

	require.NoError(t, service.RequestEmailChange(t.Context(), &appconfig.AppConfigModel{}, user.ID, "new@example.test"))
	token := verificationTokenFromEmail(t, emailSender.sent[0])

	// An admin sets a different email before the user confirms their change, and that one must win
	require.NoError(t, db.Model(&user).Update("email", "admin-set@example.test").Error)

	err := service.Verify(t.Context(), user.ID, token, auditlogs.Origin{})
	require.True(t, apperror.IsCode(err, apperror.CodeEmailVerificationTokenInvalid))

	var updated model.User
	require.NoError(t, db.Where("id = ?", user.ID).First(&updated).Error)
	require.Equal(t, "admin-set@example.test", *updated.Email)
}

func TestVerifyEmailChangeRejectsTokenAfterUserBecameAdmin(t *testing.T) {
	emailSender := &testEmailSender{}
	service, _, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-promoted", "old@example.test")

	require.NoError(t, service.RequestEmailChange(t.Context(), &appconfig.AppConfigModel{}, user.ID, "new@example.test"))
	token := verificationTokenFromEmail(t, emailSender.sent[0])
	require.NoError(t, db.Model(&user).Update("is_admin", true).Error)

	err := service.Verify(t.Context(), user.ID, token, auditlogs.Origin{})
	require.True(t, apperror.IsCode(err, apperror.CodeEmailVerificationTokenInvalid))

	var unchanged model.User
	require.NoError(t, db.Where("id = ?", user.ID).First(&unchanged).Error)
	require.Equal(t, "old@example.test", *unchanged.Email)
}

func TestVerifyEmailChangeRejectsAddressTakenInTheMeantime(t *testing.T) {
	emailSender := &testEmailSender{}
	service, _, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-race", "old@example.test")

	require.NoError(t, service.RequestEmailChange(t.Context(), &appconfig.AppConfigModel{}, user.ID, "new@example.test"))
	token := verificationTokenFromEmail(t, emailSender.sent[0])
	createTestUser(t, db, "user-taker", "new@example.test")

	err := service.Verify(t.Context(), user.ID, token, auditlogs.Origin{})
	require.True(t, apperror.IsCode(err, apperror.CodeAlreadyInUse))

	var unchanged model.User
	require.NoError(t, db.Where("id = ?", user.ID).First(&unchanged).Error)
	require.Equal(t, "old@example.test", *unchanged.Email)
}

func TestCancelEmailChangeOnlyDropsPendingChange(t *testing.T) {
	emailSender := &testEmailSender{}
	service, host, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "user-cancel", "old@example.test")

	t.Run("cancels a pending change and invalidates its link", func(t *testing.T) {
		require.NoError(t, service.RequestEmailChange(t.Context(), &appconfig.AppConfigModel{}, user.ID, "new@example.test"))
		token := verificationTokenFromEmail(t, emailSender.sent[len(emailSender.sent)-1])

		require.NoError(t, service.CancelEmailChange(t.Context(), user.ID))

		pending, err := service.PendingEmailChange(t.Context(), user.ID)
		require.NoError(t, err)
		require.Nil(t, pending)
		require.True(t, apperror.IsCode(service.Verify(t.Context(), user.ID, token, auditlogs.Origin{}), apperror.CodeEmailVerificationTokenInvalid))
	})

	t.Run("keeps a verification of the current email", func(t *testing.T) {
		require.NoError(t, service.Send(t.Context(), &appconfig.AppConfigModel{}, user.ID))

		require.NoError(t, service.CancelEmailChange(t.Context(), user.ID))

		var state State
		require.NoError(t, host.GetState(t.Context(), ActorType, user.ID, &state))
		require.Equal(t, "old@example.test", state.Email)
	})
}

func TestSendUnconfirmedDropsThrottledEmails(t *testing.T) {
	emailSender := &testEmailSender{}
	service, _, db := newServiceForTest(t, emailSender)
	service.sendLimiter = exhaustedSendLimiter{}
	user := createTestUser(t, db, "squatter", "victim@example.test")

	require.NoError(t, service.SendUnconfirmed(t.Context(), &appconfig.AppConfigModel{}, user))
	require.Empty(t, emailSender.releaseLinks)
}

func TestReleaseRemovesOnlyAnUnconfirmedEmail(t *testing.T) {
	emailSender := &testEmailSender{}
	service, _, db := newServiceForTest(t, emailSender)
	user := createTestUser(t, db, "squatter", "victim@example.test")
	require.NoError(t, db.Model(&user).Update("email_unconfirmed", true).Error)

	require.NoError(t, service.SendUnconfirmed(t.Context(), &appconfig.AppConfigModel{}, user))
	releaseURL, err := url.Parse(emailSender.releaseLinks[0])
	require.NoError(t, err)
	releaseToken := releaseURL.Query().Get("token")

	// Once the account's user confirmed the email, an old link must not take it away from them
	require.NoError(t, service.Send(t.Context(), &appconfig.AppConfigModel{}, user.ID))
	require.NoError(t, service.Verify(t.Context(), user.ID, verificationTokenFromEmail(t, emailSender.sent[0]), auditlogs.Origin{}))
	err = service.Release(t.Context(), releaseToken)
	require.True(t, apperror.IsCode(err, apperror.CodeTokenInvalidOrExpired))

	// While the email is unconfirmed, the link frees it for another account
	require.NoError(t, db.Model(&user).Update("email_unconfirmed", true).Error)
	require.NoError(t, service.Release(t.Context(), releaseToken))
	var released model.User
	require.NoError(t, db.First(&released, "id = ?", user.ID).Error)
	require.Nil(t, released.Email)
	require.False(t, released.EmailUnconfirmed)
	createTestUser(t, db, "victim", "victim@example.test")
}
