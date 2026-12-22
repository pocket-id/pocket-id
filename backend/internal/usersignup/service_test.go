package usersignup

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/customclaims"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

type fakeUserCreator struct {
	err  error
	user model.User
}

func (f fakeUserCreator) CreateUserInternal(_ context.Context, _ *appconfig.AppConfigModel, _ dto.UserCreateDto, _ bool, _ *gorm.DB) (model.User, error) {
	if f.err != nil {
		return model.User{}, f.err
	}
	return f.user, nil
}

// dbUserCreator stores the user in the signup transaction, so changes made later in that transaction can be asserted
type dbUserCreator struct{}

func (dbUserCreator) CreateUserInternal(_ context.Context, _ *appconfig.AppConfigModel, input dto.UserCreateDto, _ bool, tx *gorm.DB) (model.User, error) {
	user := model.User{Username: input.Username, Email: input.Email, EmailVerified: input.EmailVerified}
	err := tx.Create(&user).Error
	return user, err
}

// recordingUserCreator remembers the input of the created user
type recordingUserCreator struct{ input *dto.UserCreateDto }

func (r recordingUserCreator) CreateUserInternal(ctx context.Context, config *appconfig.AppConfigModel, input dto.UserCreateDto, isLdapSync bool, tx *gorm.DB) (model.User, error) {
	*r.input = input
	return dbUserCreator{}.CreateUserInternal(ctx, config, input, isLdapSync, tx)
}

type noUserFields struct{}

func (noUserFields) UpdateUserFieldValues(context.Context, *appconfig.AppConfigModel, string, map[string]string, bool, *gorm.DB) ([]model.CustomClaim, error) {
	return nil, nil
}

type fakeEmailVerificationSender struct {
	err     error
	userIDs []string
}

func (f *fakeEmailVerificationSender) Send(_ context.Context, _ *appconfig.AppConfigModel, userID string) error {
	f.userIDs = append(f.userIDs, userID)
	return f.err
}

type fakeSessionCreator struct{}

func (fakeSessionCreator) Create(_ context.Context, _, _, _, _ string, _ time.Duration, _ bool) (string, error) {
	return "session-token", nil
}

type fakeAuditLogger struct {
	data []auditlogs.Data
}

func (f *fakeAuditLogger) Create(_ context.Context, _ auditlogs.Event, _, _, _ string, data auditlogs.Data, _ *gorm.DB) (auditlogs.AuditLog, bool) {
	f.data = append(f.data, data)
	return auditlogs.AuditLog{}, true
}

func newSignupServiceForTest(t *testing.T, db *gorm.DB, userCreator UserCreator) *Service {
	t.Helper()
	actorService := newSignupTokenActorService(t)
	return newService(Dependencies{
		DB:          db,
		UserCreator: userCreator,
		UserFields:  noUserFields{},
		Sessions:    fakeSessionCreator{},
		AuditLog:    &fakeAuditLogger{},
	}, actorService)
}

func tokenSignupConfig() *appconfig.AppConfigModel {
	config := appconfig.NewTestConfig(nil)
	config.AllowUserSignups = "withToken"
	return config
}

func signupTokenUsageCount(t *testing.T, svc *Service, tokenID string) int {
	t.Helper()
	tokens, _, err := svc.ListSignupTokens(t.Context(), listAllOptions())
	require.NoError(t, err)
	for _, tok := range tokens {
		if tok.ID == tokenID {
			return tok.UsageCount
		}
	}
	t.Fatalf("signup token %q not found", tokenID)
	return 0
}

func TestSignUpConsumesTokenOnSuccess(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc := newSignupServiceForTest(t, db, fakeUserCreator{user: model.User{Base: model.Base{ID: "new-user"}}})

	token, err := svc.CreateSignupToken(t.Context(), tokenSignupConfig(), time.Hour, 2, nil, "")
	require.NoError(t, err)

	config := tokenSignupConfig()
	user, accessToken, err := svc.SignUp(t.Context(), config, signUpDto{
		Username: "newuser",
		Token:    token.Token,
	}, "1.2.3.4", "test-agent")
	require.NoError(t, err)
	require.Equal(t, "new-user", user.ID)
	require.Equal(t, "session-token", accessToken)

	// The token's usage count must have been incremented and not rolled back
	require.Equal(t, 1, signupTokenUsageCount(t, svc, token.ID))
}

func TestSignupTokenIsStoredOnlyAsHash(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc := newSignupServiceForTest(t, db, fakeUserCreator{})

	created, err := svc.CreateSignupToken(t.Context(), tokenSignupConfig(), time.Hour, 1, nil, "")
	require.NoError(t, err)

	// Neither the actor ID nor the listing may reveal the token, only its prefix
	require.Equal(t, []string{utils.CreateSha256Hash(created.Token)}, listSignupTokenIDsForTest(t, svc.actorService))
	tokens, _, err := svc.ListSignupTokens(t.Context(), listAllOptions())
	require.NoError(t, err)
	require.Len(t, tokens, 1)
	require.Empty(t, tokens[0].Token)
	require.Equal(t, created.Token[:signupTokenPrefixLength], tokens[0].Prefix)
}

func TestSignUpAuditsTokenIDInsteadOfValue(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc := newSignupServiceForTest(t, db, fakeUserCreator{user: model.User{Base: model.Base{ID: "new-user"}}})
	auditLog := &fakeAuditLogger{}
	svc.auditLog = auditLog

	token, err := svc.CreateSignupToken(t.Context(), tokenSignupConfig(), time.Hour, 2, nil, "")
	require.NoError(t, err)

	_, _, err = svc.SignUp(t.Context(), tokenSignupConfig(), signUpDto{
		Username: "newuser",
		Token:    token.Token,
	}, "1.2.3.4", "test-agent")
	require.NoError(t, err)

	require.Equal(t, []auditlogs.Data{{"signupTokenID": token.ID}}, auditLog.data)
}

func TestSignUpCompensatesTokenOnFailure(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	boom := errors.New("could not create user")
	svc := newSignupServiceForTest(t, db, fakeUserCreator{err: boom})

	token, err := svc.CreateSignupToken(t.Context(), tokenSignupConfig(), time.Hour, 2, nil, "")
	require.NoError(t, err)

	config := tokenSignupConfig()
	_, _, err = svc.SignUp(t.Context(), config, signUpDto{
		Username: "newuser",
		Token:    token.Token,
	}, "1.2.3.4", "test-agent")
	require.ErrorIs(t, err, boom)

	// The usage count increment must have been compensated (reverted back to 0)
	require.Equal(t, 0, signupTokenUsageCount(t, svc, token.ID))
}

func TestSignUpRejectsInvalidToken(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc := newSignupServiceForTest(t, db, fakeUserCreator{user: model.User{Base: model.Base{ID: "new-user"}}})

	config := tokenSignupConfig()
	_, _, err := svc.SignUp(t.Context(), config, signUpDto{
		Username: "newuser",
		Token:    "not-a-real-token",
	}, "1.2.3.4", "test-agent")

	require.True(t, apperror.IsCode(err, apperror.CodeTokenInvalidOrExpired))
}

// Disabling sign-ups must also close links created before, and no new ones may be created
func TestSignUpWithTokenWhileSignupsDisabled(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc := newSignupServiceForTest(t, db, fakeUserCreator{user: model.User{Base: model.Base{ID: "new-user"}}})

	token, err := svc.CreateSignupToken(t.Context(), tokenSignupConfig(), time.Hour, 2, nil, "")
	require.NoError(t, err)

	disabled := appconfig.NewTestConfig(nil)
	disabled.AllowUserSignups = "disabled"
	_, _, err = svc.SignUp(t.Context(), disabled, signUpDto{
		Username: "newuser",
		Token:    token.Token,
	}, "1.2.3.4", "test-agent")
	require.True(t, apperror.IsCode(err, apperror.CodeSignupDisabled), err)
	require.Equal(t, 0, signupTokenUsageCount(t, svc, token.ID))

	_, err = svc.CreateSignupToken(t.Context(), disabled, time.Hour, 2, nil, "")
	require.True(t, apperror.IsCode(err, apperror.CodeSignupDisabled), err)
}

func TestSignUpInitialAdminCreatesAdmin(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc := newSignupServiceForTest(t, db, fakeUserCreator{user: model.User{Base: model.Base{ID: "new-admin"}}})
	config := appconfig.NewTestConfig(nil)

	// Complete setup and return the generated administrator session
	user, accessToken, err := svc.SignUpInitialAdmin(t.Context(), config, signUpDto{Username: "new-admin"}, "", "")
	require.NoError(t, err)
	require.Equal(t, "new-admin", user.ID)
	require.Equal(t, "session-token", accessToken)
}

func TestSignUpInitialAdminAllowsRetryAfterFailure(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	boom := errors.New("could not create initial admin")
	svc := newSignupServiceForTest(t, db, fakeUserCreator{err: boom})
	config := appconfig.NewTestConfig(nil)

	// Fail the first setup transaction before it can commit
	_, _, err := svc.SignUpInitialAdmin(t.Context(), config, signUpDto{Username: "failed-admin"}, "", "")
	require.ErrorIs(t, err, boom)

	// Confirm a later setup can complete after the failed transaction rolls back
	svc.userCreator = fakeUserCreator{user: model.User{Base: model.Base{ID: "new-admin"}}}
	user, _, err := svc.SignUpInitialAdmin(t.Context(), config, signUpDto{Username: "new-admin"}, "", "")
	require.NoError(t, err)
	require.Equal(t, "new-admin", user.ID)
}

func TestSignUpInitialAdminRejectsExistingInstallation(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, db.Create(&model.User{Username: "existing-admin", IsAdmin: true}).Error)
	svc := newSignupServiceForTest(t, db, fakeUserCreator{user: model.User{Base: model.Base{ID: "new-admin"}}})

	// Reject setup when the installation already contains a user
	_, _, err := svc.SignUpInitialAdmin(t.Context(), appconfig.NewTestConfig(nil), signUpDto{Username: "new-admin"}, "", "")
	require.True(t, apperror.IsCode(err, apperror.CodeSetupAlreadyCompleted))
}

// A sync that deletes every LDAP user must not hand the instance to the next visitor of the setup page
func TestSignUpInitialAdminIsClosedWhileLDAPIsEnabled(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	svc := newSignupServiceForTest(t, db, fakeUserCreator{user: model.User{Base: model.Base{ID: "new-admin"}}})
	config := appconfig.NewTestConfig(nil)
	config.LdapEnabled = "true"

	_, _, err := svc.SignUpInitialAdmin(t.Context(), config, signUpDto{Username: "new-admin"}, "", "")
	require.True(t, apperror.IsCode(err, apperror.CodeSetupAlreadyCompleted))
}

// listAllOptions returns list options that return every token on a single page.
func listAllOptions() utils.ListRequestOptions {
	var opts utils.ListRequestOptions
	opts.Pagination.Page = 1
	opts.Pagination.Limit = 100
	return opts
}

func TestSignUpRequiresEmailVerification(t *testing.T) {
	signUp := func(t *testing.T, mode string, sender *fakeEmailVerificationSender) (*gorm.DB, model.User) {
		t.Helper()

		db := testutils.NewDatabaseForTest(t)
		svc := newSignupServiceForTest(t, db, dbUserCreator{})
		svc.emailVerification = sender

		config := appconfig.NewTestConfig(nil)
		config.AllowUserSignups = "open"
		config.EmailVerification = appconfig.AppConfigValue(mode)
		user, _, err := svc.SignUp(t.Context(), config, signUpDto{
			Username: "newuser",
			Email:    new("newuser@example.com"),
		}, "1.2.3.4", "test-agent")
		require.NoError(t, err)

		return db, user
	}

	t.Run("sets a deadline and sends the verification email when verification is required", func(t *testing.T) {
		sender := &fakeEmailVerificationSender{}
		before := time.Now()
		db, user := signUp(t, appconfig.EmailVerificationRequired, sender)

		require.NotNil(t, user.EmailVerificationDeadline)
		require.WithinDuration(t, before.Add(24*time.Hour), user.EmailVerificationDeadline.ToTime(), time.Minute)

		var stored model.User
		require.NoError(t, db.First(&stored, "id = ?", user.ID).Error)
		require.NotNil(t, stored.EmailVerificationDeadline)
		require.Equal(t, []string{user.ID}, sender.userIDs)
	})

	t.Run("keeps the account without a deadline when verification is optional", func(t *testing.T) {
		sender := &fakeEmailVerificationSender{}
		db, user := signUp(t, appconfig.EmailVerificationOptional, sender)

		var stored model.User
		require.NoError(t, db.First(&stored, "id = ?", user.ID).Error)
		require.Nil(t, stored.EmailVerificationDeadline)
		require.Empty(t, sender.userIDs)
	})

	t.Run("a failed delivery does not fail the signup", func(t *testing.T) {
		sender := &fakeEmailVerificationSender{err: errors.New("smtp unavailable")}
		_, user := signUp(t, appconfig.EmailVerificationRequired, sender)

		require.NotNil(t, user.EmailVerificationDeadline)
		require.Equal(t, []string{user.ID}, sender.userIDs)
	})
}

func TestDeleteSignupTokenRejectsUnknownID(t *testing.T) {
	svc := newSignupServiceForTest(t, testutils.NewDatabaseForTest(t), fakeUserCreator{})

	created, err := svc.CreateSignupToken(t.Context(), tokenSignupConfig(), time.Hour, 1, nil, "")
	require.NoError(t, err)

	require.True(t, apperror.IsCode(svc.DeleteSignupToken(t.Context(), "unknown"), apperror.CodeNotFound))
	require.NoError(t, svc.DeleteSignupToken(t.Context(), created.ID))
	require.True(t, apperror.IsCode(svc.DeleteSignupToken(t.Context(), created.ID), apperror.CodeNotFound))
}

// defaultClaimUserCreator stores the user with the default claim lang=en, like CreateUserInternal applies the signup default claims
type defaultClaimUserCreator struct{}

func (defaultClaimUserCreator) CreateUserInternal(ctx context.Context, config *appconfig.AppConfigModel, input dto.UserCreateDto, isLdapSync bool, tx *gorm.DB) (model.User, error) {
	user, err := dbUserCreator{}.CreateUserInternal(ctx, config, input, isLdapSync, tx)
	if err != nil {
		return user, err
	}
	return user, tx.Create(&model.CustomClaim{Key: "lang", Value: "en", UserID: &user.ID}).Error
}

func newUserFieldsSignup(t *testing.T, userCreator UserCreator, fields string) (*gorm.DB, *Service, *appconfig.AppConfigModel) {
	t.Helper()
	db := testutils.NewDatabaseForTest(t)
	svc := newSignupServiceForTest(t, db, userCreator)
	config := appconfig.NewTestConfig(nil)
	config.AllowUserSignups = "open"
	config.AllowOwnAccountEdit = "false"
	config.UserFields = appconfig.AppConfigValue(fields)
	svc.userFields = customclaims.New(db, appconfig.StaticResolver{Config: config})
	return db, svc, config
}

func userClaims(t *testing.T, db *gorm.DB, userID string) map[string]string {
	t.Helper()
	var claims []model.CustomClaim
	require.NoError(t, db.Where("user_id = ?", userID).Find(&claims).Error)
	values := map[string]string{}
	for _, claim := range claims {
		values[claim.Key] = claim.Value
	}
	return values
}

func TestSignUpRequiresEditableRequiredFields(t *testing.T) {
	db, svc, config := newUserFieldsSignup(t, dbUserCreator{}, `[{"key":"discord","label":"Discord","userAccess":"editable","required":true}]`)

	_, _, err := svc.SignUp(t.Context(), config, signUpDto{Username: "newuser"}, "1.2.3.4", "test-agent")
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
	var count int64
	require.NoError(t, db.Model(&model.User{}).Count(&count).Error)
	require.Zero(t, count)

	user, _, err := svc.SignUp(t.Context(), config, signUpDto{Username: "newuser", CustomFields: map[string]string{"discord": "tim#1"}}, "1.2.3.4", "test-agent")
	require.NoError(t, err)
	require.Equal(t, map[string]string{"discord": "tim#1"}, userClaims(t, db, user.ID))
}

func TestSignUpRejectsCustomFieldsUsersCannotEdit(t *testing.T) {
	_, svc, config := newUserFieldsSignup(t, dbUserCreator{}, `[{"key":"dept","label":"Department","userAccess":"readonly"}]`)

	_, _, err := svc.SignUp(t.Context(), config, signUpDto{Username: "newuser", CustomFields: map[string]string{"dept": "IT"}}, "1.2.3.4", "test-agent")
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
}

func TestSignUpCustomFieldOverridesDefault(t *testing.T) {
	db, svc, config := newUserFieldsSignup(t, defaultClaimUserCreator{}, `[{"key":"lang","label":"Language","type":"select","options":["en","de"],"userAccess":"editable"}]`)

	user, _, err := svc.SignUp(t.Context(), config, signUpDto{Username: "newuser", CustomFields: map[string]string{"lang": "de"}}, "1.2.3.4", "test-agent")
	require.NoError(t, err)
	require.Equal(t, map[string]string{"lang": "de"}, userClaims(t, db, user.ID))
}

func TestSignUpIgnoresLockedBuiltins(t *testing.T) {
	var input dto.UserCreateDto
	_, svc, config := newUserFieldsSignup(t, recordingUserCreator{&input}, `[{"key":"first_name","userAccess":"readonly"},{"key":"email","userAccess":"hidden"}]`)
	config.RequireUserEmail = "false"
	email := "tim@example.com"

	_, _, err := svc.SignUp(t.Context(), config, signUpDto{Username: "newuser", FirstName: "Tim", LastName: "Doe", Email: &email}, "1.2.3.4", "test-agent")
	require.NoError(t, err)
	require.Empty(t, input.FirstName)
	require.Equal(t, "Doe", input.LastName)
	require.Equal(t, "Doe", input.DisplayName)
	require.Nil(t, input.Email)
}
