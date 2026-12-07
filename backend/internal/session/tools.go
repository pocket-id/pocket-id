package session

import (
	"context"

	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
)

// AdminAccessCheck rejects a principal without admin access that acts on the user when that user is an admin
type AdminAccessCheck func(ctx context.Context, principal authz.Principal, userID string) error

// RegisterTools registers the MCP tools that list and revoke the sessions of any user
// requireAdminAccessFor repeats the check that protectAdmins does for the revoke routes
func (m *Module) RegisterTools(t *mcp.Tools, requireAdminAccessFor AdminAccessCheck) {
	h := &toolHandler{service: m.service, requireAdminAccessFor: requireAdminAccessFor}
	mcp.AddTool(t, mcp.Tool{
		Name:        "list_user_sessions",
		Description: "List the browsers a user is signed in to Pocket ID with, most recently active first, including their IP address, location and device.",
		Effect:      mcp.ReadOnly,
	}, authz.UsersRead, h.listUserSessionsTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "revoke_user_session",
		Description: "Sign a user out of one session. This also revokes what apps were granted in that session, except offline_access grants, and sends back-channel logout to those apps, so an assistant connected with that user's own token may lose its access. Needs admin-access:write when the user is an admin.",
		Effect:      mcp.Destructive,
	}, authz.UsersWrite, h.revokeUserSessionTool)
	mcp.AddTool(t, mcp.Tool{
		Name:        "revoke_all_user_sessions",
		Description: "Sign a user out of every session and revoke every grant their apps hold, offline_access ones included, with back-channel logout to those apps. An assistant connected with that user's own token loses its access. Needs admin-access:write when the user is an admin.",
		Effect:      mcp.Destructive,
	}, authz.UsersWrite, h.revokeAllUserSessionsTool)
}

type toolHandler struct {
	service               *Service
	requireAdminAccessFor AdminAccessCheck
}

type userIDInput struct {
	UserID string `json:"userId" jsonschema:"ID of the user"`
}

type userSessionInput struct {
	UserID    string `json:"userId" jsonschema:"ID of the user"`
	SessionID string `json:"sessionId" jsonschema:"ID of the session, from list_user_sessions"`
}

// sessionResult hides current, which is always false for an MCP caller because only browser sessions have one
// The shallower field shadows the one of sessionDto in JSON and is always omitted
type sessionResult struct {
	sessionDto
	Current *bool `json:"current,omitempty"`
}

func (h *toolHandler) listUserSessionsTool(ctx context.Context, _ mcp.Call, input userIDInput) (any, error) {
	sessions, err := h.service.List(ctx, input.UserID)
	if err != nil {
		return nil, err
	}

	dtos := toSessionDtos(sessions, "")
	results := make([]sessionResult, len(dtos))
	for i, dto := range dtos {
		results[i] = sessionResult{sessionDto: dto}
	}
	return results, nil
}

func (h *toolHandler) revokeUserSessionTool(ctx context.Context, call mcp.Call, input userSessionInput) (any, error) {
	if err := h.requireAdminAccessFor(ctx, call.Principal, input.UserID); err != nil {
		return nil, err
	}
	if err := h.service.Revoke(ctx, input.UserID, input.SessionID, auditlogs.OriginFromMCP(call)); err != nil {
		return nil, err
	}
	return mcp.Deleted, nil
}

func (h *toolHandler) revokeAllUserSessionsTool(ctx context.Context, call mcp.Call, input userIDInput) (any, error) {
	if err := h.requireAdminAccessFor(ctx, call.Principal, input.UserID); err != nil {
		return nil, err
	}
	if err := h.service.SignOutEverywhere(ctx, input.UserID, auditlogs.OriginFromMCP(call)); err != nil {
		return nil, err
	}
	return mcp.Deleted, nil
}
