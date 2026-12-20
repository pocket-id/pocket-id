package users

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
	"github.com/pocket-id/pocket-id/backend/internal/model"
)

type fakeAppConfigResolver struct {
	config *appconfig.AppConfigModel
}

func (f fakeAppConfigResolver) GetConfig(context.Context) (*appconfig.AppConfigModel, error) {
	return f.config, nil
}

func TestSearchUsersToolFiltersAndSortsByUsername(t *testing.T) {
	service := newTestUserService(t)
	h := &handler{service: service}

	for _, user := range []model.User{
		{Username: "carol", IsAdmin: true},
		{Username: "alice", IsAdmin: true, EmailVerified: true},
		{Username: "bob", IsAdmin: true, Disabled: true},
		{Username: "dave"},
	} {
		require.NoError(t, service.db.Create(&user).Error)
	}

	search := func(input searchUsersInput) []string {
		output, err := h.searchUsersTool(t.Context(), mcp.Call{}, input)
		require.NoError(t, err)
		var usernames []string
		for _, user := range output.(dto.Paginated[dto.UserSummaryDto]).Data {
			usernames = append(usernames, user.Username)
		}
		return usernames
	}

	require.Equal(t, []string{"alice", "bob", "carol", "dave"}, search(searchUsersInput{}))
	require.Equal(t, []string{"alice", "bob", "carol"}, search(searchUsersInput{IsAdmin: new(true)}))
	require.Equal(t, []string{"alice", "carol"}, search(searchUsersInput{IsAdmin: new(true), Disabled: new(false)}))
	require.Equal(t, []string{"bob", "carol", "dave"}, search(searchUsersInput{EmailVerified: new(false)}))
}

func TestUpdateUserToolRejectsProfileChangesOfLdapUsers(t *testing.T) {
	service := newTestUserService(t)
	h := &handler{service: service, appConfig: fakeAppConfigResolver{config: &appconfig.AppConfigModel{LdapEnabled: "true"}}}

	user := model.User{Username: "ldap-user", LdapID: new("uid=ldap-user")}
	require.NoError(t, service.db.Create(&user).Error)

	_, err := h.updateUserTool(t.Context(), mcp.Call{}, updateUserInput{ID: user.ID, Disabled: new(true), Locale: new("de")})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed), err)

	// The locale stays editable, since the directory doesn't manage it
	output, err := h.updateUserTool(t.Context(), mcp.Call{}, updateUserInput{ID: user.ID, Locale: new("de")})
	require.NoError(t, err)
	require.Equal(t, new("de"), output.(userResult).Locale)
	require.False(t, output.(userResult).Disabled)
}

func TestUserToolsRejectUnknownLocales(t *testing.T) {
	service := newTestUserService(t)
	h := &handler{service: service, appConfig: fakeAppConfigResolver{config: &appconfig.AppConfigModel{}}}

	_, err := h.createUserTool(t.Context(), mcp.Call{}, createUserInput{Username: "alice", Locale: new("klingon")})
	require.ErrorContains(t, err, "'locale' tag")

	user := model.User{Username: "bob"}
	require.NoError(t, service.db.Create(&user).Error)
	_, err = h.updateUserTool(t.Context(), mcp.Call{}, updateUserInput{ID: user.ID, Locale: new("pt-br")})
	require.ErrorContains(t, err, "'locale' tag")
}
