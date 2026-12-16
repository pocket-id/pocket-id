package customclaims

import (
	"errors"
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestCustomClaimUpdatesRejectMissingOwner(t *testing.T) {
	service := &Service{db: testutils.NewDatabaseForTest(t)}

	_, err := service.UpdateCustomClaimsForUser(t.Context(), "missing-user", nil)
	require.True(t, apperror.IsCode(err, apperror.CodeUserNotFound))

	_, err = service.UpdateCustomClaimsForUserGroup(t.Context(), "missing-group", nil)
	require.True(t, apperror.IsCode(err, apperror.CodeNotFound))
}

func TestGetCustomClaimsForUserWithUserGroupsKeepsEveryGroupValue(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := &Service{db: db}

	// The user is in two groups that both set roles
	user := model.User{Username: "tim"}
	require.NoError(t, db.Create(&user).Error)
	for _, name := range []string{"opencloud", "ocis"} {
		group := model.UserGroup{Name: name, FriendlyName: name}
		require.NoError(t, db.Create(&group).Error)
		require.NoError(t, db.Model(&user).Association("UserGroups").Append(&group))
		_, err := service.UpdateCustomClaimsForUserGroup(t.Context(), group.ID, []CustomClaimCreateDto{{Key: "roles", Value: name + "Admin"}})
		require.NoError(t, err)
	}

	// Both group values come back in group name order
	claims, err := service.GetCustomClaimsForUserWithUserGroups(t.Context(), user.ID, db)
	require.NoError(t, err)
	require.Equal(t, []string{"ocisAdmin", "opencloudAdmin"}, claimValues(claims))

	// A claim set on the user shadows the key in every group
	_, err = service.UpdateCustomClaimsForUser(t.Context(), user.ID, []CustomClaimCreateDto{{Key: "roles", Value: "viewer"}})
	require.NoError(t, err)
	claims, err = service.GetCustomClaimsForUserWithUserGroups(t.Context(), user.ID, db)
	require.NoError(t, err)
	require.Equal(t, []string{"viewer"}, claimValues(claims))
}

func TestGetCustomClaimsForUserWithUserGroupsPrefersGroupValues(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := &Service{db: db, appConfig: appconfig.StaticResolver{Config: &appconfig.AppConfigModel{PreferGroupCustomClaims: "true"}}}

	user := model.User{Username: "tim"}
	require.NoError(t, db.Create(&user).Error)
	_, err := service.UpdateCustomClaimsForUser(t.Context(), user.ID, []CustomClaimCreateDto{{Key: "roles", Value: "viewer"}, {Key: "team", Value: "red"}})
	require.NoError(t, err)
	group := model.UserGroup{Name: "ops", FriendlyName: "ops"}
	require.NoError(t, db.Create(&group).Error)
	require.NoError(t, db.Model(&user).Association("UserGroups").Append(&group))
	_, err = service.UpdateCustomClaimsForUserGroup(t.Context(), group.ID, []CustomClaimCreateDto{{Key: "roles", Value: "admin"}})
	require.NoError(t, err)
	second := model.UserGroup{Name: "audit", FriendlyName: "audit"}
	require.NoError(t, db.Create(&second).Error)
	require.NoError(t, db.Model(&user).Association("UserGroups").Append(&second))
	_, err = service.UpdateCustomClaimsForUserGroup(t.Context(), second.ID, []CustomClaimCreateDto{{Key: "roles", Value: "auditor"}})
	require.NoError(t, err)

	// Both group values replace the user value, keys no group sets stay
	claims, err := service.GetCustomClaimsForUserWithUserGroups(t.Context(), user.ID, db)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"admin", "auditor", "red"}, claimValues(claims))
}

func claimValues(claims []model.CustomClaim) []string {
	values := make([]string, len(claims))
	for i, claim := range claims {
		values[i] = claim.Value
	}
	return values
}

func TestCustomClaimConcurrentUpdates(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		service := &Service{db: db}
		user := model.User{Username: "test-user"}
		require.NoError(t, db.Create(&user).Error)

		// Admins saving the same claim at the same time leave a single row behind
		var wg sync.WaitGroup
		errs := make([]error, 10)
		for i := range errs {
			wg.Go(func() {
				_, errs[i] = service.UpdateCustomClaimsForUser(t.Context(), user.ID, []CustomClaimCreateDto{{Key: "dept", Value: strconv.Itoa(i)}})
			})
		}
		wg.Wait()
		require.NoError(t, errors.Join(errs...))

		var count int64
		require.NoError(t, db.Model(&model.CustomClaim{}).Where("user_id = ? AND key = ?", user.ID, "dept").Count(&count).Error)
		require.EqualValues(t, 1, count)
	})
}

func newUserFieldsService(t *testing.T, db *gorm.DB, fields string) *Service {
	t.Helper()
	return &Service{db: db, appConfig: appconfig.StaticResolver{Config: &appconfig.AppConfigModel{UserFields: appconfig.AppConfigValue(fields)}}}
}

func TestUserFieldValueRejected(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newUserFieldsService(t, db, `[{"key":"dept","label":"Department","type":"select","options":["IT"]}]`)
	user := model.User{Username: "tim"}
	require.NoError(t, db.Create(&user).Error)

	_, err := service.UpdateCustomClaimsForUser(t.Context(), user.ID, []CustomClaimCreateDto{{Key: "dept", Value: "HR"}})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))

	_, err = service.UpdateCustomClaimsForUser(t.Context(), user.ID, []CustomClaimCreateDto{{Key: "dept", Value: "IT"}})
	require.NoError(t, err)
}

func TestUnchangedInvalidValueKept(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newUserFieldsService(t, db, `[{"key":"dept","label":"Department","type":"select","options":["IT"]}]`)
	user := model.User{Username: "tim"}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&model.CustomClaim{Key: "dept", Value: "HR", UserID: &user.ID}).Error)

	_, err := service.UpdateCustomClaimsForUser(t.Context(), user.ID, []CustomClaimCreateDto{{Key: "dept", Value: "HR"}, {Key: "foo", Value: "bar"}})
	require.NoError(t, err)
}

func TestRequiredFieldCannotBeCleared(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newUserFieldsService(t, db, `[{"key":"dept","label":"Department","required":true,"userAccess":"editable"}]`)
	user := model.User{Username: "tim"}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&model.CustomClaim{Key: "dept", Value: "IT", UserID: &user.ID}).Error)

	_, err := service.UpdateCustomClaimsForUser(t.Context(), user.ID, nil)
	require.Error(t, err)
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))

	_, err = service.UpdateCustomClaimsForUser(t.Context(), user.ID, []CustomClaimCreateDto{{Key: "dept", Value: ""}})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
}

func TestGroupClaimsNotValidated(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newUserFieldsService(t, db, `[{"key":"dept","label":"Department","type":"select","options":["IT"]}]`)
	group := model.UserGroup{Name: "g", FriendlyName: "g"}
	require.NoError(t, db.Create(&group).Error)

	_, err := service.UpdateCustomClaimsForUserGroup(t.Context(), group.ID, []CustomClaimCreateDto{{Key: "dept", Value: "HR"}})
	require.NoError(t, err)
}

func newUserFieldValuesTest(t *testing.T, fields string) (*Service, *appconfig.AppConfigModel, model.User) {
	t.Helper()
	db := testutils.NewDatabaseForTest(t)
	cfg := appconfig.NewTestConfig(nil)
	cfg.UserFields = appconfig.AppConfigValue(fields)
	service := &Service{db: db, appConfig: appconfig.StaticResolver{Config: cfg}}
	user := model.User{Username: "tim"}
	require.NoError(t, db.Create(&user).Error)
	return service, cfg, user
}

func TestUpdateUserFieldValuesRejectsNotEditable(t *testing.T) {
	service, cfg, user := newUserFieldValuesTest(t, `[{"key":"ssh","label":"SSH","userAccess":"editable"},{"key":"dept","label":"Department","userAccess":"readonly"}]`)
	require.NoError(t, service.db.Create(&model.CustomClaim{Key: "other", Value: "1", UserID: &user.ID}).Error)

	for _, values := range []map[string]string{{"dept": "IT"}, {"unknown": "x"}, {"ssh": "ssh-ed25519 A", "dept": "IT"}} {
		_, err := service.UpdateUserFieldValues(t.Context(), cfg, user.ID, values, false, nil)
		require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), "values %v", values)
	}

	claims, err := service.UpdateUserFieldValues(t.Context(), cfg, user.ID, map[string]string{"ssh": "ssh-ed25519 A"}, false, nil)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"1", "ssh-ed25519 A"}, claimValues(claims))
}

func TestUpdateUserFieldValuesHonorsAllowOwnAccountEdit(t *testing.T) {
	service, cfg, user := newUserFieldValuesTest(t, `[{"key":"ssh","label":"SSH","userAccess":"editable"}]`)
	cfg.AllowOwnAccountEdit = "false"

	_, err := service.UpdateUserFieldValues(t.Context(), cfg, user.ID, map[string]string{"ssh": "ssh-ed25519 A"}, false, nil)
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
}

func TestUpdateUserFieldValuesEmptyDeletes(t *testing.T) {
	service, cfg, user := newUserFieldValuesTest(t, `[{"key":"ssh","label":"SSH","userAccess":"editable"}]`)
	require.NoError(t, service.db.Create(&model.CustomClaim{Key: "ssh", Value: "ssh-ed25519 A", UserID: &user.ID}).Error)

	claims, err := service.UpdateUserFieldValues(t.Context(), cfg, user.ID, map[string]string{"ssh": ""}, false, nil)
	require.NoError(t, err)
	require.Empty(t, claims)

	service, cfg, user = newUserFieldValuesTest(t, `[{"key":"ssh","label":"SSH","userAccess":"editable","required":true}]`)
	require.NoError(t, service.db.Create(&model.CustomClaim{Key: "ssh", Value: "ssh-ed25519 A", UserID: &user.ID}).Error)

	_, err = service.UpdateUserFieldValues(t.Context(), cfg, user.ID, map[string]string{"ssh": ""}, false, nil)
	var appErr *apperror.Error
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "required", appErr.Fields()[0].Code)
}

func TestUpdateUserFieldValuesValidatesValues(t *testing.T) {
	service, cfg, user := newUserFieldValuesTest(t, `[{"key":"lang","label":"Language","type":"select","options":["en"],"userAccess":"editable"}]`)

	_, err := service.UpdateUserFieldValues(t.Context(), cfg, user.ID, map[string]string{"lang": "de"}, false, nil)
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
}

func TestUpdateUserFieldValuesRequiresAllRequiredAtSignup(t *testing.T) {
	service, cfg, user := newUserFieldValuesTest(t, `[{"key":"discord","label":"Discord","userAccess":"editable","required":true}]`)
	cfg.AllowOwnAccountEdit = "false"

	_, err := service.UpdateUserFieldValues(t.Context(), cfg, user.ID, map[string]string{}, true, service.db)
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))

	claims, err := service.UpdateUserFieldValues(t.Context(), cfg, user.ID, map[string]string{"discord": "tim#1"}, true, service.db)
	require.NoError(t, err)
	require.Equal(t, []string{"tim#1"}, claimValues(claims))
}

func TestUserFieldValuesWithoutValuesKeepClaims(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newUserFieldsService(t, db, `[]`)
	user := model.User{Username: "tim"}
	require.NoError(t, db.Create(&user).Error)
	// A reserved key would be rejected if the claims were written again
	require.NoError(t, db.Create(&model.CustomClaim{Key: "email", Value: "x", UserID: &user.ID}).Error)

	claims, err := service.UpdateUserFieldValues(t.Context(), &appconfig.AppConfigModel{}, user.ID, nil, true, nil)
	require.NoError(t, err)
	require.Len(t, claims, 1)
}

func TestUpdateUserFieldValuesResolvesGroupAccess(t *testing.T) {
	service, cfg, user := newUserFieldValuesTest(t, "")
	editors := model.UserGroup{Name: "editors", FriendlyName: "Editors"}
	readers := model.UserGroup{Name: "readers", FriendlyName: "Readers"}
	require.NoError(t, service.db.Create(&editors).Error)
	require.NoError(t, service.db.Create(&readers).Error)
	cfg.UserFields = appconfig.AppConfigValue(`[{"key":"dept","label":"Department","groupAccess":[{"groupId":"` + editors.ID + `","userAccess":"editable"}]},{"key":"ssh","label":"SSH","userAccess":"editable","groupAccess":[{"groupId":"` + readers.ID + `","userAccess":"readonly"}]}]`)
	require.NoError(t, service.db.Model(&user).Association("UserGroups").Append(&editors, &readers))

	claims, err := service.UpdateUserFieldValues(t.Context(), cfg, user.ID, map[string]string{"dept": "IT"}, false, nil)
	require.NoError(t, err)
	require.Equal(t, []string{"IT"}, claimValues(claims))

	_, err = service.UpdateUserFieldValues(t.Context(), cfg, user.ID, map[string]string{"ssh": "ssh-ed25519 A"}, false, nil)
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))

	// Signup uses the defaults
	_, err = service.UpdateUserFieldValues(t.Context(), cfg, user.ID, map[string]string{"dept": "Sales"}, true, service.db)
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
	_, err = service.UpdateUserFieldValues(t.Context(), cfg, user.ID, map[string]string{"ssh": "ssh-ed25519 A"}, true, service.db)
	require.NoError(t, err)
}
