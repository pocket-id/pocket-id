package usersignup

import (
	"context"
	"fmt"
	"time"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/httpserver"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// RegisterTools registers the MCP tools that invite people to create their own account
func (m *Module) RegisterTools(t *mcp.Tools) {
	mcp.AddTool(t, mcp.Tool{
		Name:        "list_signup_links",
		Description: "List the signup links that haven't expired, oldest first. The links themselves can't be returned, since only a hash of each is stored; the prefix is the start of the link's token.",
		Effect:      mcp.ReadOnly,
	}, authz.UsersInvite, m.handler.listSignupLinksTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "create_signup_link",
		Description: "Create a link that lets people create their own account, unless sign-up is disabled. Users who sign up through it join the given groups, which requires the users:write or groups:write scope. With email, the link is also emailed to that address, which requires email to be turned on.",
		Effect:      mcp.Write,
	}, authz.UsersInvite, m.handler.createSignupLinkTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "delete_signup_link",
		Description: "Delete a signup link so nobody can create an account with it anymore. Accounts already created through it stay.",
		Effect:      mcp.Destructive,
	}, authz.UsersInvite, m.handler.deleteSignupLinkTool)
}

type createSignupLinkInput struct {
	ExpiresInMinutes int      `json:"expiresInMinutes,omitempty" jsonschema:"Minutes until the link expires, 60 by default and at most 44640 (31 days)"`
	UsageLimit       int      `json:"usageLimit,omitempty" jsonschema:"How many accounts the link can create, 1 by default and at most 100"`
	UserGroupIDs     []string `json:"userGroupIds,omitempty" jsonschema:"IDs of the groups new users join, the default groups when none are given"`
	Email            string   `json:"email,omitempty" jsonschema:"Email address to send the link to"`
}

type signupLinkIDInput struct {
	ID string `json:"id" jsonschema:"ID of the signup link"`
}

type signupLinkResult struct {
	ID         string                `json:"id"`
	URL        string                `json:"url,omitempty"`
	Prefix     string                `json:"prefix"`
	ExpiresAt  datatype.DateTime     `json:"expiresAt"`
	UsageLimit int                   `json:"usageLimit"`
	UsageCount int                   `json:"usageCount"`
	UserGroups []dto.UserGroupRefDto `json:"userGroups"`
	SentTo     string                `json:"sentTo,omitempty"`
	CreatedAt  datatype.DateTime     `json:"createdAt"`
}

func (h *handler) listSignupLinksTool(ctx context.Context, _ mcp.Call, input mcp.ListInput) (any, error) {
	tokens, pagination, err := h.service.ListSignupTokens(ctx, input.Options())
	if err != nil {
		return nil, err
	}

	var results []signupLinkResult
	if err := dto.MapStructList(tokens, &results); err != nil {
		return nil, err
	}
	return dto.Paginated[signupLinkResult]{Data: results, Pagination: pagination}, nil
}

func (h *handler) createSignupLinkTool(ctx context.Context, call mcp.Call, input createSignupLinkInput) (any, error) {
	if err := requireGroupAccess(call.Principal, input.UserGroupIDs); err != nil {
		return nil, err
	}

	createDto := signupTokenCreateDto{
		TTL:          utils.JSONDuration{Duration: time.Duration(input.ExpiresInMinutes) * time.Minute},
		UsageLimit:   max(input.UsageLimit, 1),
		UserGroupIDs: input.UserGroupIDs,
		Email:        input.Email,
	}
	if createDto.TTL.Duration <= 0 {
		createDto.TTL.Duration = defaultSignupTokenDuration
	}
	if err := httpserver.Validate(&createDto); err != nil {
		return nil, err
	}

	dbConfig, err := h.appConfig.GetConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("error loading app configuration: %w", err)
	}

	// The invitation goes out in the background, so turned-off emails would otherwise look like a sent invitation
	if createDto.Email != "" && !dbConfig.SmtpEnabled.IsTrue() {
		return nil, apperror.EmailDisabled()
	}

	signupToken, err := h.service.CreateSignupToken(ctx, dbConfig, createDto.TTL.Duration, createDto.UsageLimit, createDto.UserGroupIDs, createDto.Email)
	if err != nil {
		return nil, err
	}
	if createDto.Email != "" {
		h.service.SendSignupInvitation(ctx, dbConfig, signupToken, createDto.Email, createDto.TTL.Duration)
	}

	result := signupLinkResult{URL: common.EnvConfig.AppURL + "/st/" + signupToken.Token}
	if err := dto.MapStruct(signupToken, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func (h *handler) deleteSignupLinkTool(ctx context.Context, _ mcp.Call, input signupLinkIDInput) (any, error) {
	if err := h.service.DeleteSignupToken(ctx, input.ID); err != nil {
		return nil, err
	}
	return mcp.Deleted, nil
}
