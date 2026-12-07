package auditlogs

import (
	"context"
	"slices"
	"strings"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
)

// RegisterTools registers the MCP tool that searches the audit log of every user
func (m *Module) RegisterTools(t *mcp.Tools) {
	eventNames := make([]string, len(allEvents))
	for i, event := range allEvents {
		eventNames[i] = string(event)
	}

	mcp.AddTool(t, mcp.Tool{
		Name:        "search_audit_logs",
		Description: "Search the audit log of all users, newest first unless oldestFirst is set. Each entry names the user it is about, who acted and what they signed in with, and the IP address, location and device. The events are " + strings.Join(eventNames, ", ") + ".",
		Effect:      mcp.ReadOnly,
	}, authz.AuditLogsRead, m.handler.searchAuditLogsTool)
}

type searchAuditLogsInput struct {
	UserID      string  `json:"userId,omitempty" jsonschema:"Only entries about this user or actions they took"`
	Events      []Event `json:"events,omitempty" jsonschema:"Only entries of these events, such as SIGN_IN, TOKEN_SIGN_IN and REMOTE_SIGN_IN for every kind of sign-in"`
	ClientName  string  `json:"clientName,omitempty" jsonschema:"Only entries of the OIDC client with this name"`
	From        string  `json:"from,omitempty" jsonschema:"Only entries created at or after this RFC 3339 time"`
	To          string  `json:"to,omitempty" jsonschema:"Only entries created before this RFC 3339 time"`
	OldestFirst bool    `json:"oldestFirst,omitempty" jsonschema:"List the oldest entries first"`
	mcp.ListInput
}

func (h *handler) searchAuditLogsTool(ctx context.Context, _ mcp.Call, input searchAuditLogsInput) (any, error) {
	dateRange, err := parseDateRange(input.From, input.To)
	if err != nil {
		return nil, err
	}

	// A misspelled event would match no entry, so reject it instead of returning an empty page
	var unknownEvents []string
	for _, event := range input.Events {
		if !slices.Contains(allEvents, event) {
			unknownEvents = append(unknownEvents, string(event))
		}
	}
	if len(unknownEvents) > 0 {
		return nil, apperror.InvalidField("events", "invalid", "contains unknown events: "+strings.Join(unknownEvents, ", "))
	}

	options := input.Options()
	options.Sort.Column = "createdAt"
	options.Sort.Direction = "desc"
	if input.OldestFirst {
		options.Sort.Direction = "asc"
	}
	options.Filters = make(map[string][]any)
	if input.UserID != "" {
		options.Filters["userID"] = []any{input.UserID}
	}
	for _, event := range input.Events {
		options.Filters["event"] = append(options.Filters["event"], event)
	}
	if input.ClientName != "" {
		options.Filters["clientName"] = []any{input.ClientName}
	}

	return h.listAllAuditLogs(ctx, dateRange, options)
}
