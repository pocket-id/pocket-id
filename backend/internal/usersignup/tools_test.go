package usersignup

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestCreateSignupLinkToolRejectsEmailWhileEmailIsOff(t *testing.T) {
	svc := newSignupServiceForTest(t, testutils.NewDatabaseForTest(t), fakeUserCreator{})
	h := newHandler(svc, appconfig.StaticResolver{Config: tokenSignupConfig()})

	_, err := h.createSignupLinkTool(t.Context(), mcp.Call{}, createSignupLinkInput{Email: "new@example.com"})
	require.True(t, apperror.IsCode(err, apperror.CodeEmailDisabled))

	// No link may be left behind that nobody received
	tokens, _, err := svc.ListSignupTokens(t.Context(), listAllOptions())
	require.NoError(t, err)
	require.Empty(t, tokens)
}

func TestCreateSignupLinkToolRequiresGroupAccessForGroups(t *testing.T) {
	svc := newSignupServiceForTest(t, testutils.NewDatabaseForTest(t), fakeUserCreator{})
	h := newHandler(svc, appconfig.StaticResolver{Config: tokenSignupConfig()})
	create := func(userGroupIDs []string, scopes ...authz.Scope) error {
		call := mcp.Call{Principal: authz.Principal{Scopes: authz.NewScopeSet(scopes...)}}
		_, err := h.createSignupLinkTool(t.Context(), call, createSignupLinkInput{UserGroupIDs: userGroupIDs})
		return err
	}

	groups := []string{"00000000-0000-0000-0000-000000000001"}
	require.ErrorIs(t, create(groups, authz.UsersInvite), apperror.MissingScope(string(authz.GroupsWrite)))
	require.NoError(t, create(groups, authz.UsersInvite, authz.GroupsWrite))
	require.NoError(t, create(groups, authz.UsersInvite, authz.UsersWrite))
	require.NoError(t, create(nil, authz.UsersInvite))
}
