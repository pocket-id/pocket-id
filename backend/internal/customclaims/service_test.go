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
