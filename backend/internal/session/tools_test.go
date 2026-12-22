package session

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestRevokeToolsRequireAdminAccessForAdmins(t *testing.T) {
	service, _ := newServiceForTest(t)
	errNoAdminAccess := errors.New("no admin access")
	h := &toolHandler{service: service, requireAdminAccessFor: func(_ context.Context, _ authz.Principal, userID string) error {
		if userID == testutils.UserID("admin") {
			return errNoAdminAccess
		}
		return nil
	}}

	token, err := service.Create(t.Context(), testutils.UserID("admin"), "phr", "", "browser", time.Hour, true, false)
	require.NoError(t, err)
	_, session, err := service.Validate(t.Context(), token)
	require.NoError(t, err)

	// Neither tool signs the admin out without admin access
	_, err = h.revokeUserSessionTool(t.Context(), mcp.Call{}, userSessionInput{UserID: testutils.UserID("admin"), SessionID: session.ID})
	require.ErrorIs(t, err, errNoAdminAccess)
	_, err = h.revokeAllUserSessionsTool(t.Context(), mcp.Call{}, userIDInput{UserID: testutils.UserID("admin")})
	require.ErrorIs(t, err, errNoAdminAccess)
	_, _, err = service.Validate(t.Context(), token)
	require.NoError(t, err)

	// The listed sessions leave out current, which an MCP caller never has
	output, err := h.listUserSessionsTool(t.Context(), mcp.Call{}, userIDInput{UserID: testutils.UserID("admin")})
	require.NoError(t, err)
	encoded, err := json.Marshal(output)
	require.NoError(t, err)
	var listed []map[string]any
	require.NoError(t, json.Unmarshal(encoded, &listed))
	require.Len(t, listed, 1)
	require.Equal(t, session.ID, listed[0]["id"])
	require.NotContains(t, listed[0], "current")
}
