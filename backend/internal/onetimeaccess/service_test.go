package onetimeaccess

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/italypaleale/francis/actor"
	"github.com/italypaleale/francis/host/local"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/background"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

type fakeSessionCreator struct {
	created          int
	mayEnrollPasskey bool
}

func (f *fakeSessionCreator) Create(_ context.Context, _, _, _, _ string, _ time.Duration, _, mayEnrollPasskey bool) (string, error) {
	f.created++
	f.mayEnrollPasskey = mayEnrollPasskey
	return "session-token", nil
}

// fakeAuditLogger is safe to call from the background work that sends login codes
type fakeAuditLogger struct {
	mu            sync.Mutex
	events        []auditlogs.Event
	notifications []auditlogs.SignInResult
	createFails   bool
}

func (f *fakeAuditLogger) Record(_ context.Context, event auditlogs.Event, _ auditlogs.Origin, _ string, _ auditlogs.Data, _ *gorm.DB) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, event)
}

type fakeUserProvider struct {
	db *gorm.DB
}

func (f fakeUserProvider) GetUser(ctx context.Context, userID string) (model.User, error) {
	var user model.User
	err := f.db.WithContext(ctx).Where("id = ?", userID).First(&user).Error
	return user, err
}

// fakeEmailSender records each email as its kind and recipient, and is safe to call from the background work that sends them
type fakeEmailSender struct {
	mu       sync.Mutex
	sent     []string
	lastCode string
}

func (f *fakeEmailSender) SendOneTimeAccessEmail(_ context.Context, _ *appconfig.AppConfigModel, _, userEmail string, _ *string, code, _, _ string, _ time.Duration) error {
	f.record("code to " + userEmail)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lastCode = code
	return nil
}

func (f *fakeEmailSender) SendLoginCodesOff(_ context.Context, _ *appconfig.AppConfigModel, _, userEmail string, _ *string, forAdmin bool) error {
	if forAdmin {
		f.record("admin codes off to " + userEmail)
		return nil
	}
	f.record("codes off to " + userEmail)
	return nil
}

// SendUnconfirmed makes the fake the email verification module as well
func (f *fakeEmailSender) SendUnconfirmed(_ context.Context, _ *appconfig.AppConfigModel, user model.User) error {
	f.record("unconfirmed to " + *user.Email)
	return nil
}

func (f *fakeEmailSender) record(email string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, email)
}

// newServiceForTest sets up a Service backed by an in-memory test actor host, and returns it together with the host and the audit logger it records into
func newServiceForTest(t *testing.T, db *gorm.DB) (*Service, *local.Host, *fakeAuditLogger) {
	t.Helper()

	auditLog := &fakeAuditLogger{}
	emailSender := &fakeEmailSender{}

	var svc *Service
	host := testutils.NewActorHostForTest(t, func(t *testing.T, h *local.Host) {
		err := h.RegisterActor(TokenActorType, NewTokenActor)
		require.NoError(t, err)

		svc = newService(Dependencies{
			DB:                db,
			Sessions:          &fakeSessionCreator{},
			AuditLog:          auditLog,
			UserProvider:      fakeUserProvider{db: db},
			EmailSender:       emailSender,
			EmailVerification: emailSender,
		}, h.Service())
	})
	require.NotNil(t, svc)

	return svc, host, auditLog
}

type blockingUserProvider struct {
	release chan struct{}
}

func (p blockingUserProvider) GetUser(context.Context, string) (model.User, error) {
	<-p.release
	return model.User{}, errors.New("released")
}

func TestRequestOneTimeAccessEmailDoesNotWaitForRegisteredUser(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, _, _ := newServiceForTest(t, db)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	svc.userProvider = blockingUserProvider{release: release}
	testutils.CreateUser(t, db, &model.User{Username: "registered", Email: new("registered@example.com")})

	dbConfig := appconfig.NewTestConfig(nil)
	dbConfig.EmailLoginCodes = appconfig.EmailLoginCodesEnabled
	done := make(chan error)
	go func() {
		_, err := svc.RequestOneTimeAccessEmailAsUnauthenticatedUser(t.Context(), dbConfig, "registered@example.com", "", auditlogs.Origin{})
		done <- err
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the response waited for the registered user to be loaded")
	}
}

func TestGenerateTokenLength(t *testing.T) {
	for _, test := range []struct {
		name       string
		ttl        time.Duration
		wantLength int
	}{
		{name: "short-lived", ttl: 15 * time.Minute, wantLength: shortTokenLength},
		{name: "long-lived", ttl: time.Hour, wantLength: longTokenLength},
	} {
		t.Run(test.name, func(t *testing.T) {
			token, err := generateToken(test.ttl)

			require.NoError(t, err)
			require.Len(t, token, test.wantLength)
		})
	}
}

func TestExchangeTokenSuccess(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, host, auditLog := newServiceForTest(t, db)

	user := model.User{
		Base:     model.Base{ID: "enabled-user"},
		Username: "enabled-user",
	}
	require.NoError(t, db.Create(&user).Error)

	token, err := StoreToken(t.Context(), svc.actorService, TokenState{UserID: user.ID}, time.Minute)
	require.NoError(t, err)

	dbConfig := appconfig.NewTestConfig(nil)
	exchangedUser, accessToken, err := svc.ExchangeToken(t.Context(), dbConfig, token, "", "1.2.3.4", "test-agent", "", true)
	require.NoError(t, err)
	require.Equal(t, user.ID, exchangedUser.ID)
	require.NotEmpty(t, accessToken.SessionToken)
	require.Len(t, auditLog.notifications, 1)
	require.True(t, auditLog.notifications[0].Notify)
	require.Equal(t, auditlogs.EventOneTimeAccessTokenSignIn, auditLog.notifications[0].AuditLog.Event)

	// The token must have been consumed
	var state TokenState
	err = host.GetState(t.Context(), TokenActorType, utils.CreateSha256Hash(token), &state)
	require.ErrorIs(t, err, actor.ErrStateNotFound)

	// A sign-in audit log must have been created
	require.Equal(t, []auditlogs.Event{auditlogs.EventOneTimeAccessTokenSignIn}, auditLog.events)
}

func TestDeleteUserTokensDeletesOnlyTheCodesOfTheUser(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service, host, _ := newServiceForTest(t, db)
	store := func(userID string) string {
		token, err := StoreToken(t.Context(), host.Service(), TokenState{UserID: userID}, time.Hour)
		require.NoError(t, err)
		return token
	}
	exchange := func(token string) error {
		_, _, err := service.ExchangeToken(t.Context(), &appconfig.AppConfigModel{SessionDuration: "60"}, token, "", "", "", "", true)
		return err
	}
	signedOut, other := model.User{Username: "signed-out"}, model.User{Username: "other"}
	require.NoError(t, db.Create(&signedOut).Error)
	require.NoError(t, db.Create(&other).Error)
	first, second, kept := store(signedOut.ID), store(signedOut.ID), store(other.ID)

	require.NoError(t, DeleteUserTokens(t.Context(), host.Service(), signedOut.ID))

	require.True(t, apperror.IsCode(exchange(first), apperror.CodeTokenInvalidOrExpired))
	require.True(t, apperror.IsCode(exchange(second), apperror.CodeTokenInvalidOrExpired))
	require.NoError(t, exchange(kept))
}

// canonicalUserProvider finds a user under any spelling of their ID, like the uuid column on Postgres does
type canonicalUserProvider struct {
	fakeUserProvider
}

func (p canonicalUserProvider) GetUser(ctx context.Context, userID string) (model.User, error) {
	return p.fakeUserProvider.GetUser(ctx, strings.ToLower(userID))
}

func TestDeleteUserTokensDeletesCodesCreatedWithAnotherSpellingOfTheUserID(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service, host, _ := newServiceForTest(t, db)
	service.userProvider = canonicalUserProvider{fakeUserProvider{db: db}}
	user := model.User{Username: "user"}
	require.NoError(t, db.Create(&user).Error)

	token, err := service.CreateToken(t.Context(), strings.ToUpper(user.ID), time.Hour, auditlogs.Origin{})
	require.NoError(t, err)
	require.NoError(t, DeleteUserTokens(t.Context(), host.Service(), user.ID))

	err = host.GetState(t.Context(), TokenActorType, utils.CreateSha256Hash(token), &TokenState{})
	require.ErrorIs(t, err, actor.ErrStateNotFound)
}

func TestExchangeTokenAcceptsAmbiguousAliases(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, host, _ := newServiceForTest(t, db)

	user := model.User{
		Base:     model.Base{ID: "alias-user"},
		Username: "alias-user",
	}
	require.NoError(t, db.Create(&user).Error)

	require.NoError(t, host.SetState(t.Context(), TokenActorType, utils.CreateSha256Hash("a10bc2"), TokenState{
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(time.Minute),
	}, &actor.SetStateOpts{TTL: time.Minute}))

	dbConfig := appconfig.NewTestConfig(nil)
	exchangedUser, _, err := svc.ExchangeToken(t.Context(), dbConfig, "aIObc2", "", "", "", "", true)
	require.NoError(t, err)
	require.Equal(t, user.ID, exchangedUser.ID)
}

func TestExchangeTokenInvalidToken(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, _, _ := newServiceForTest(t, db)

	dbConfig := appconfig.NewTestConfig(nil)
	_, _, err := svc.ExchangeToken(t.Context(), dbConfig, "does-not-exist", "", "", "", "", true)

	require.True(t, apperror.IsCode(err, apperror.CodeTokenInvalidOrExpired))
}

func TestExchangeTokenDeviceMismatch(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, host, _ := newServiceForTest(t, db)

	user := model.User{
		Base:     model.Base{ID: "device-user"},
		Username: "device-user",
	}
	require.NoError(t, db.Create(&user).Error)

	// Store a token that requires a device token
	token, err := StoreToken(t.Context(), svc.actorService, TokenState{UserID: user.ID, DeviceToken: new(utils.CreateSha256Hash("device-token"))}, time.Minute)
	require.NoError(t, err)

	dbConfig := appconfig.NewTestConfig(nil)
	_, _, err = svc.ExchangeToken(t.Context(), dbConfig, token, "wrong-device-token", "", "", "", true)

	require.True(t, apperror.IsCode(err, apperror.CodeTokenInvalidOrExpired))

	// The token must not have been consumed on a device-token mismatch
	var state TokenState
	err = host.GetState(t.Context(), TokenActorType, utils.CreateSha256Hash(token), &state)
	require.NoError(t, err)
	require.Equal(t, user.ID, state.UserID)

	// The state store must hold neither the token nor the device token, so reading it doesn't hand out a working login code
	require.Equal(t, utils.CreateSha256Hash("device-token"), *state.DeviceToken)
	err = host.GetState(t.Context(), TokenActorType, token, &TokenState{})
	require.ErrorIs(t, err, actor.ErrStateNotFound)
}

// A code in a mailbox the user no longer has, or never had, must not sign anyone in as them
func TestExchangeTokenRejectsMailedCodeAfterEmailChange(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, _, _ := newServiceForTest(t, db)
	user := model.User{Username: "moved", Email: new("old@example.com")}
	require.NoError(t, db.Create(&user).Error)

	token, err := StoreToken(t.Context(), svc.actorService, TokenState{UserID: user.ID, Email: "old@example.com"}, time.Minute)
	require.NoError(t, err)
	require.NoError(t, db.Model(&user).Update("email", "new@example.com").Error)

	_, _, err = svc.ExchangeToken(t.Context(), appconfig.NewTestConfig(nil), token, "", "", "", "", false)
	require.True(t, apperror.IsCode(err, apperror.CodeTokenInvalidOrExpired))
}

func TestExchangeTokenRejectsRequestedCodeOnceCodesAreTurnedOff(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, _, _ := newServiceForTest(t, db)
	user := model.User{Username: "user"}
	require.NoError(t, db.Create(&user).Error)
	admin := model.User{Username: "admin", IsAdmin: true}
	require.NoError(t, db.Create(&admin).Error)
	optedOut := model.User{Username: "opted-out"}
	require.NoError(t, db.Create(&optedOut).Error)
	for userID, preference := range map[string]*bool{user.ID: nil, admin.ID: nil, optedOut.ID: new(false)} {
		require.NoError(t, db.Create(&model.UserPreference{UserID: userID, SignInNotifications: model.SignInNotificationsUnrecognizedBrowser, EmailLoginCodes: preference}).Error)
	}

	for _, tc := range []struct {
		name      string
		userID    string
		requested bool
		mode      appconfig.AppConfigValue
		allowed   bool
	}{
		{"requested while codes are on", user.ID, true, appconfig.EmailLoginCodesEnabled, true},
		{"requested before codes were turned off", user.ID, true, appconfig.EmailLoginCodesDisabled, false},
		{"requested before the user turned codes off for themselves", optedOut.ID, true, appconfig.EmailLoginCodesEnabled, false},
		{"requested before codes became opt-in", user.ID, true, appconfig.EmailLoginCodesOptIn, false},
		{"requested by an admin while admins are left out", admin.ID, true, appconfig.EmailLoginCodesEnabled, false},
		{"created by an admin while codes are off", admin.ID, false, appconfig.EmailLoginCodesDisabled, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := TokenState{UserID: tc.userID}
			if tc.requested {
				state.DeviceToken = new(utils.CreateSha256Hash("device-token"))
			}
			token, err := StoreToken(t.Context(), svc.actorService, state, time.Minute)
			require.NoError(t, err)

			dbConfig := appconfig.NewTestConfig(nil)
			dbConfig.EmailLoginCodes = tc.mode
			_, _, err = svc.ExchangeToken(t.Context(), dbConfig, token, "device-token", "", "", "", false)
			if tc.allowed {
				require.NoError(t, err)
			} else {
				require.True(t, apperror.IsCode(err, apperror.CodeTokenInvalidOrExpired))
			}
		})
	}
}

// Whoever can read an admin's mailbox could otherwise request a code and keep the account with a passkey of their own
func TestExchangeTokenAllowsPasskeyEnrollmentOnlyForCodesTheUserDidNotRequest(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, _, _ := newServiceForTest(t, db)
	user := model.User{Username: "admin", Email: new("admin@example.com"), IsAdmin: true}
	testutils.CreateUser(t, db, &user)
	origin := auditlogs.Origin{Principal: authz.Principal{Scopes: authz.NewScopeSet(authz.AdminAccessWrite)}}
	dbConfig := appconfig.NewTestConfig(nil)
	dbConfig.SmtpEnabled = "true"
	dbConfig.EmailLoginCodes = appconfig.EmailLoginCodesEnabled
	dbConfig.EmailLoginCodesForAdmins = "true"
	mayEnrollPasskey := func(token, deviceToken string) bool {
		_, _, err := svc.ExchangeToken(t.Context(), dbConfig, token, deviceToken, "", "", "", false)
		require.NoError(t, err)
		return svc.sessions.(*fakeSessionCreator).mayEnrollPasskey
	}

	token, err := svc.CreateToken(t.Context(), user.ID, time.Minute, origin)
	require.NoError(t, err)
	require.True(t, mayEnrollPasskey(token, ""))

	require.NoError(t, svc.RequestOneTimeAccessEmailAsAdmin(t.Context(), dbConfig, user.ID, time.Minute, origin))
	require.NoError(t, background.Wait(t.Context()))
	require.True(t, mayEnrollPasskey(svc.emailSender.(*fakeEmailSender).lastCode, ""))

	deviceToken, err := svc.RequestOneTimeAccessEmailAsUnauthenticatedUser(t.Context(), dbConfig, *user.Email, "", auditlogs.Origin{})
	require.NoError(t, err)
	require.NoError(t, background.Wait(t.Context()))
	require.False(t, mayEnrollPasskey(svc.emailSender.(*fakeEmailSender).lastCode, deviceToken))
}

// A sign-in that can't be recorded must not happen, as with passkeys and device logins
func TestExchangeTokenFailsWithoutAuditEntry(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, _, auditLog := newServiceForTest(t, db)
	auditLog.createFails = true
	user := model.User{Username: "unrecorded"}
	require.NoError(t, db.Create(&user).Error)

	token, err := StoreToken(t.Context(), svc.actorService, TokenState{UserID: user.ID}, time.Minute)
	require.NoError(t, err)

	_, _, err = svc.ExchangeToken(t.Context(), appconfig.NewTestConfig(nil), token, "", "", "", "", false)
	require.Error(t, err)
	require.Zero(t, svc.sessions.(*fakeSessionCreator).created)
}

func TestExchangeTokenRejectsDisabledUser(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, host, auditLog := newServiceForTest(t, db)

	user := model.User{
		Base:     model.Base{ID: "disabled-user"},
		Username: "disabled-user",
		Disabled: true,
	}
	require.NoError(t, db.Create(&user).Error)

	// Store a one-time access token for the disabled user in the actor state store
	token, err := StoreToken(t.Context(), svc.actorService, TokenState{UserID: user.ID}, time.Minute)
	require.NoError(t, err)

	dbConfig := appconfig.NewTestConfig(nil)
	exchangedUser, accessToken, err := svc.ExchangeToken(t.Context(), dbConfig, token, "", "", "", "", true)

	require.True(t, apperror.IsCode(err, apperror.CodeUserDisabled))
	require.Empty(t, exchangedUser.ID)
	require.Empty(t, accessToken)

	// The token must have been restored (not consumed), since the exchange failed because the user is disabled
	var state TokenState
	err = host.GetState(t.Context(), TokenActorType, utils.CreateSha256Hash(token), &state)
	require.NoError(t, err)
	require.Equal(t, user.ID, state.UserID)

	require.Empty(t, auditLog.events)
	require.Empty(t, auditLog.notifications)
}

func (f *fakeAuditLogger) CreateSignIn(_ context.Context, event auditlogs.Event, _, _, _, _ string, _ *gorm.DB) auditlogs.SignInResult {
	if !f.createFails {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.events = append(f.events, event)
	}
	return auditlogs.SignInResult{AuditLog: auditlogs.AuditLog{Event: event}, Created: !f.createFails, Notify: true, KnownBrowserToken: "recognized-browser"}
}

func (f *fakeAuditLogger) SendSignInNotification(_ context.Context, result auditlogs.SignInResult) {
	f.notifications = append(f.notifications, result)
}

func TestLoginCodesForAdminsRequireAdminAccess(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, _, _ := newServiceForTest(t, db)
	admin := model.User{Username: "admin", Email: new("admin@example.com"), IsAdmin: true}
	require.NoError(t, db.Create(&admin).Error)
	member := model.User{Username: "member"}
	require.NoError(t, db.Create(&member).Error)
	loginCodes := auditlogs.Origin{Principal: authz.Principal{Scopes: authz.NewScopeSet(authz.UsersLoginCodes)}}
	dbConfig := appconfig.NewTestConfig(nil)
	dbConfig.SmtpEnabled = "true"

	// Neither a link nor an emailed code may be created for an admin
	_, err := svc.CreateToken(t.Context(), admin.ID, time.Minute, loginCodes)
	require.True(t, apperror.IsCode(err, apperror.CodeForbidden), err)
	err = svc.RequestOneTimeAccessEmailAsAdmin(t.Context(), dbConfig, admin.ID, time.Minute, loginCodes)
	require.True(t, apperror.IsCode(err, apperror.CodeForbidden), err)

	// A code created for a regular user stops working once they become an admin
	token, err := svc.CreateToken(t.Context(), member.ID, time.Minute, loginCodes)
	require.NoError(t, err)
	require.NoError(t, db.Model(&member).Update("is_admin", true).Error)
	_, _, err = svc.ExchangeToken(t.Context(), dbConfig, token, "", "1.2.3.4", "test-agent", "", false)
	require.True(t, apperror.IsCode(err, apperror.CodeTokenInvalidOrExpired), err)
}

func TestLoginCodesForAdminsRequireSudoModeFromSessions(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, _, _ := newServiceForTest(t, db)
	admin := model.User{Username: "admin", IsAdmin: true}
	require.NoError(t, db.Create(&admin).Error)
	member := model.User{Username: "member"}
	require.NoError(t, db.Create(&member).Error)

	// Signing in as an admin hands over their access, while a code for a regular user is everyday admin work
	session := auditlogs.Origin{Principal: authz.Principal{Kind: authz.KindSession, Scopes: authz.NewScopeSet(authz.UsersLoginCodes, authz.AdminAccessWrite)}}
	_, err := svc.CreateToken(t.Context(), admin.ID, time.Minute, session)
	require.True(t, apperror.IsCode(err, apperror.CodeSudoRequired), err)
	token, err := svc.CreateToken(t.Context(), member.ID, time.Minute, session)
	require.NoError(t, err)

	// Without sudo mode the code for a regular user stops working once they become an admin
	require.NoError(t, db.Model(&member).Update("is_admin", true).Error)
	_, _, err = svc.ExchangeToken(t.Context(), appconfig.NewTestConfig(nil), token, "", "1.2.3.4", "test-agent", "", false)
	require.True(t, apperror.IsCode(err, apperror.CodeTokenInvalidOrExpired), err)

	session.Principal.SudoUntil = time.Now().Add(time.Minute)
	_, err = svc.CreateToken(t.Context(), admin.ID, time.Minute, session)
	require.NoError(t, err)
}

func TestRequestOneTimeAccessEmailTellsUserWhoTurnedOffEmailCodes(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, _, auditLog := newServiceForTest(t, db)
	testutils.CreateUser(t, db, &model.User{Username: "allowed", Email: new("allowed@example.com")})
	passkeysOnly := model.User{Username: "passkeys-only", Email: new("passkeys-only@example.com")}
	require.NoError(t, db.Create(&passkeysOnly).Error)
	require.NoError(t, db.Create(&model.UserPreference{UserID: passkeysOnly.ID, SignInNotifications: model.SignInNotificationsUnrecognizedBrowser, APIKeyExpiryEmails: true, EmailLoginCodes: new(false)}).Error)

	dbConfig := appconfig.NewTestConfig(nil)
	dbConfig.EmailLoginCodes = appconfig.EmailLoginCodesEnabled
	for _, email := range []string{"allowed@example.com", "passkeys-only@example.com"} {
		_, err := svc.RequestOneTimeAccessEmailAsUnauthenticatedUser(t.Context(), dbConfig, email, "", auditlogs.Origin{})
		require.NoError(t, err)
	}
	require.NoError(t, background.Wait(t.Context()))

	// Only the user who still allows email login codes gets one, and the other learns that someone asked
	require.Equal(t, []auditlogs.Event{auditlogs.EventLoginCodeCreated}, auditLog.events)
	require.ElementsMatch(t, []string{"code to allowed@example.com", "codes off to passkeys-only@example.com"}, svc.emailSender.(*fakeEmailSender).sent)
}

// Someone may have signed up with another person's email, so a code would sign that person in to an account they share with a stranger
func TestRequestOneTimeAccessEmailSendsNoCodeToAnUnconfirmedEmail(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, _, auditLog := newServiceForTest(t, db)
	testutils.CreateUser(t, db, &model.User{Username: "squatter", Email: new("victim@example.com"), EmailUnconfirmed: true})

	dbConfig := appconfig.NewTestConfig(nil)
	dbConfig.EmailLoginCodes = appconfig.EmailLoginCodesEnabled
	_, err := svc.RequestOneTimeAccessEmailAsUnauthenticatedUser(t.Context(), dbConfig, "victim@example.com", "", auditlogs.Origin{})
	require.NoError(t, err)
	require.NoError(t, background.Wait(t.Context()))

	require.Empty(t, auditLog.events)
	require.Equal(t, []string{"unconfirmed to victim@example.com"}, svc.emailSender.(*fakeEmailSender).sent)
}

func TestRequestOneTimeAccessEmailSendsNothingToADisabledUser(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc, _, auditLog := newServiceForTest(t, db)
	testutils.CreateUser(t, db, &model.User{Username: "disabled", Email: new("disabled@example.com"), Disabled: true})

	dbConfig := appconfig.NewTestConfig(nil)
	dbConfig.EmailLoginCodes = appconfig.EmailLoginCodesEnabled
	_, err := svc.RequestOneTimeAccessEmailAsUnauthenticatedUser(t.Context(), dbConfig, "disabled@example.com", "", auditlogs.Origin{})
	require.NoError(t, err)
	require.NoError(t, background.Wait(t.Context()))

	require.Empty(t, auditLog.events)
	require.Empty(t, svc.emailSender.(*fakeEmailSender).sent)
}

// A user who never chose follows the mode, while an admin gets the admin notice instead of a code as long as admins are left out
func TestRequestOneTimeAccessEmailFollowsTheMode(t *testing.T) {
	for _, tt := range []struct {
		mode      string
		forAdmins bool
		want      []string
	}{
		{appconfig.EmailLoginCodesEnabled, false, []string{"admin codes off to admin@example.com", "code to user@example.com", "code to opted-in@example.com"}},
		{appconfig.EmailLoginCodesOptIn, false, []string{"admin codes off to admin@example.com", "codes off to user@example.com", "code to opted-in@example.com"}},
		{appconfig.EmailLoginCodesOptIn, true, []string{"codes off to admin@example.com", "codes off to user@example.com", "code to opted-in@example.com"}},
	} {
		t.Run(fmt.Sprintf("%s for admins %t", tt.mode, tt.forAdmins), func(t *testing.T) {
			db := testutils.NewDatabaseForTest(t)
			svc, _, _ := newServiceForTest(t, db)
			testutils.CreateUser(t, db, &model.User{Username: "admin", Email: new("admin@example.com"), IsAdmin: true})
			testutils.CreateUser(t, db, &model.User{Username: "user", Email: new("user@example.com")})
			optedIn := model.User{Username: "opted-in", Email: new("opted-in@example.com")}
			testutils.CreateUser(t, db, &optedIn)
			require.NoError(t, db.Model(&model.UserPreference{}).Where("user_id = ?", optedIn.ID).Update("email_login_codes", true).Error)

			dbConfig := appconfig.NewTestConfig(nil)
			dbConfig.EmailLoginCodes = appconfig.AppConfigValue(tt.mode)
			dbConfig.EmailLoginCodesForAdmins = appconfig.AppConfigValue(strconv.FormatBool(tt.forAdmins))
			for _, email := range []string{"admin@example.com", "user@example.com", "opted-in@example.com"} {
				_, err := svc.RequestOneTimeAccessEmailAsUnauthenticatedUser(t.Context(), dbConfig, email, "", auditlogs.Origin{})
				require.NoError(t, err)
			}
			require.NoError(t, background.Wait(t.Context()))

			require.ElementsMatch(t, tt.want, svc.emailSender.(*fakeEmailSender).sent)
		})
	}
}
