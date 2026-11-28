package customclaims

import (
	"errors"
	"strconv"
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

func TestIsReservedClaimIgnoresUnicodeCase(t *testing.T) {
	for _, key := range []string{"ſub", "groupſ"} {
		require.True(t, isReservedClaim(key), key)
	}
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
