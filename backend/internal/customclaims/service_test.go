package customclaims

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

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

func TestCustomClaimUpdatesRejectTooManyClaims(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := &Service{db: db}
	group := model.UserGroup{Name: "group", FriendlyName: "Group"}
	require.NoError(t, db.Create(&group).Error)

	claims := make([]CustomClaimCreateDto, 1001)
	for i := range claims {
		claims[i].Key = strconv.Itoa(i)
	}
	_, err := service.UpdateCustomClaimsForUserGroup(t.Context(), group.ID, claims)
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
}

func TestCustomClaimUpdatesRejectOversizedClaims(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := &Service{db: db}
	group := model.UserGroup{Name: "group", FriendlyName: "Group"}
	require.NoError(t, db.Create(&group).Error)

	value := strings.Repeat("a", maxClaimsSize/2-1)
	_, err := service.UpdateCustomClaimsForUserGroup(t.Context(), group.ID, []CustomClaimCreateDto{{Key: "a", Value: value}, {Key: "b", Value: value}})
	require.NoError(t, err)
	_, err = service.UpdateCustomClaimsForUserGroup(t.Context(), group.ID, []CustomClaimCreateDto{{Key: "a", Value: value}, {Key: "bc", Value: value}})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
}

func TestIsReservedClaimIgnoresUnicodeCase(t *testing.T) {
	for _, key := range []string{"ſub", "groupſ"} {
		require.True(t, isReservedClaim(key), key)
	}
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
