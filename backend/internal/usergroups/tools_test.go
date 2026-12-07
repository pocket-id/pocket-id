package usergroups

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestGroupMemberToolsRejectUnknownUsers(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	groupService := newService(db, nil, nil, &fakeAuditLogger{}, noPocketIDClients{})
	h := newHandler(nil, groupService)
	group, err := groupService.Create(t.Context(), dto.UserGroupCreateDto{Name: "family", FriendlyName: "Family"}, auditlogs.Origin{})
	require.NoError(t, err)
	anna := model.User{Username: "anna"}
	require.NoError(t, db.Create(&anna).Error)
	ben := model.User{Username: "ben"}
	require.NoError(t, db.Create(&ben).Error)

	// One ID without a user fails the call, so the known user isn't added either
	_, err = h.addGroupMembersTool(t.Context(), mcp.Call{}, groupMembersInput{ID: group.ID, UserIDs: []string{anna.ID, "missing-user"}})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
	require.ErrorContains(t, err, "missing-user")
	memberIDs, err := groupService.memberIDs(t.Context(), db, group.ID)
	require.NoError(t, err)
	require.Empty(t, memberIDs)

	_, err = h.addGroupMembersTool(t.Context(), mcp.Call{}, groupMembersInput{ID: group.ID, UserIDs: []string{anna.ID}})
	require.NoError(t, err)

	// Removing a user who isn't a member fails the call, so the member stays
	_, err = h.removeGroupMembersTool(t.Context(), mcp.Call{}, groupMembersInput{ID: group.ID, UserIDs: []string{anna.ID, ben.ID}})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
	require.ErrorContains(t, err, ben.ID)
	require.NotContains(t, err.Error(), anna.ID)
	memberIDs, err = groupService.memberIDs(t.Context(), db, group.ID)
	require.NoError(t, err)
	require.Equal(t, []string{anna.ID}, memberIDs)

	output, err := h.removeGroupMembersTool(t.Context(), mcp.Call{}, groupMembersInput{ID: group.ID, UserIDs: []string{anna.ID}})
	require.NoError(t, err)
	require.Empty(t, output.(groupResult).Users)
}
