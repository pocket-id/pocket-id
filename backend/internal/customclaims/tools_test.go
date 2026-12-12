package customclaims

import (
	"strconv"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestSetCustomClaimsToolKeepsOtherClaims(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	h := &handler{service: &Service{db: db}}
	user := model.User{Username: "anna"}
	require.NoError(t, db.Create(&user).Error)
	_, err := h.service.UpdateCustomClaimsForUser(t.Context(), user.ID, []CustomClaimCreateDto{{Key: "department", Value: "sales"}, {Key: "role", Value: "viewer"}})
	require.NoError(t, err)

	// The key arrives decomposed and must still overwrite the composed key that was saved
	_, err = h.service.UpdateCustomClaimsForUser(t.Context(), user.ID, []CustomClaimCreateDto{{Key: "café", Value: "espresso"}, {Key: "role", Value: "viewer"}})
	require.NoError(t, err)
	output, err := h.setUserCustomClaimsTool(t.Context(), mcp.Call{}, setUserCustomClaimsInput{
		UserID: user.ID,
		Claims: []CustomClaimCreateDto{{Key: "café", Value: "latte"}, {Key: "team", Value: "platform"}},
	})
	require.NoError(t, err)
	require.ElementsMatch(t, []dto.CustomClaimDto{
		{Key: "café", Value: "latte"},
		{Key: "role", Value: "viewer"},
		{Key: "team", Value: "platform"},
	}, output.(customClaimsResult).CustomClaims)
}

func TestSetCustomClaimsToolRejectsInvalidClaims(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	h := &handler{service: &Service{db: db}}
	group := model.UserGroup{Name: "developers", FriendlyName: "Developers"}
	require.NoError(t, db.Create(&group).Error)

	_, err := h.setGroupCustomClaimsTool(t.Context(), mcp.Call{}, setGroupCustomClaimsInput{GroupID: group.ID, Claims: []CustomClaimCreateDto{{Key: "role", Value: ""}}})
	require.Equal(t, apperror.CodeValidationFailed, httpserver.ClassifyError(err).Code)

	_, err = h.setGroupCustomClaimsTool(t.Context(), mcp.Call{}, setGroupCustomClaimsInput{GroupID: group.ID, Claims: []CustomClaimCreateDto{{Key: "role", Value: "a"}, {Key: "role", Value: "b"}}})
	require.Error(t, err)

	_, err = h.setGroupCustomClaimsTool(t.Context(), mcp.Call{}, setGroupCustomClaimsInput{GroupID: group.ID, Claims: []CustomClaimCreateDto{{Key: "email", Value: "a@example.com"}}})
	require.Error(t, err)

	var count int64
	require.NoError(t, db.Model(&model.CustomClaim{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestRemoveCustomClaimsToolRejectsUnknownKeys(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	h := &handler{service: &Service{db: db}}
	group := model.UserGroup{Name: "developers", FriendlyName: "Developers"}
	require.NoError(t, db.Create(&group).Error)
	_, err := h.service.UpdateCustomClaimsForUserGroup(t.Context(), group.ID, []CustomClaimCreateDto{{Key: "department", Value: "engineering"}, {Key: "role", Value: "editor"}})
	require.NoError(t, err)

	// A single unknown key fails the whole call, so no claim is removed
	_, err = h.removeGroupCustomClaimsTool(t.Context(), mcp.Call{}, removeGroupCustomClaimsInput{GroupID: group.ID, Keys: []string{"role", "roles"}})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
	require.ErrorContains(t, err, "roles")

	output, err := h.removeGroupCustomClaimsTool(t.Context(), mcp.Call{}, removeGroupCustomClaimsInput{GroupID: group.ID, Keys: []string{"role"}})
	require.NoError(t, err)
	require.Equal(t, []dto.CustomClaimDto{{Key: "department", Value: "engineering"}}, output.(customClaimsResult).CustomClaims)

	output, err = h.removeGroupCustomClaimsTool(t.Context(), mcp.Call{}, removeGroupCustomClaimsInput{GroupID: group.ID, Keys: []string{"department"}})
	require.NoError(t, err)
	require.Empty(t, output.(customClaimsResult).CustomClaims)
	require.NotNil(t, output.(customClaimsResult).CustomClaims)
}

func TestSetCustomClaimsToolKeepsConcurrentChanges(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		h := &handler{service: &Service{db: db}}
		user := model.User{Username: "anna"}
		require.NoError(t, db.Create(&user).Error)

		var wg sync.WaitGroup
		for i := range 10 {
			wg.Go(func() {
				_, err := h.setUserCustomClaimsTool(t.Context(), mcp.Call{}, setUserCustomClaimsInput{
					UserID: user.ID,
					Claims: []CustomClaimCreateDto{{Key: "key" + strconv.Itoa(i), Value: "value"}},
				})
				assert.NoError(t, err)
			})
		}
		wg.Wait()

		var count int64
		require.NoError(t, db.Model(&model.CustomClaim{}).Where("user_id = ?", user.ID).Count(&count).Error)
		require.EqualValues(t, 10, count)
	})
}
