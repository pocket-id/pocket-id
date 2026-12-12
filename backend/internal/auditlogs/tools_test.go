package auditlogs

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/mcp"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestSearchAuditLogsToolFiltersEventsAndOrder(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	h := newHandler(newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{}))
	require.NoError(t, db.Create(&model.User{Base: model.Base{ID: "alice"}, Username: "alice"}).Error)

	start := time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC)
	for i, event := range []Event{EventSignIn, EventPasskeyAdded, EventRemoteSignIn, EventOneTimeAccessTokenSignIn} {
		id := string(rune('a' + i))
		require.NoError(t, db.Create(&AuditLog{Base: model.Base{ID: id}, UserID: "alice", Event: event}).Error)
		// Creating always stamps the current time, so the test time is set afterwards
		require.NoError(t, db.Model(&AuditLog{}).Where("id = ?", id).Update("created_at", datatype.DateTime(start.Add(time.Duration(i)*time.Hour))).Error)
	}

	ids := func(output any) []string {
		logs := output.(dto.Paginated[auditLogDto]).Data
		out := make([]string, len(logs))
		for i, l := range logs {
			out[i] = l.ID
		}
		return out
	}
	signIns := []Event{EventSignIn, EventRemoteSignIn, EventOneTimeAccessTokenSignIn}

	output, err := h.searchAuditLogsTool(t.Context(), mcp.Call{}, searchAuditLogsInput{Events: signIns})
	require.NoError(t, err)
	require.Equal(t, []string{"d", "c", "a"}, ids(output))

	output, err = h.searchAuditLogsTool(t.Context(), mcp.Call{}, searchAuditLogsInput{Events: signIns, OldestFirst: true})
	require.NoError(t, err)
	require.Equal(t, []string{"a", "c", "d"}, ids(output))

	_, err = h.searchAuditLogsTool(t.Context(), mcp.Call{}, searchAuditLogsInput{Events: []Event{EventSignIn, "SIGNIN"}})
	require.True(t, apperror.IsCode(err, apperror.CodeValidationFailed))
	require.ErrorContains(t, err, "SIGNIN")
}

func TestAllEventsListsEveryEvent(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "model.go", nil, 0)
	require.NoError(t, err)

	// Collect every constant declared with the Event type, so a new event can't be left out of the tool's list
	var declared []string
	ast.Inspect(file, func(node ast.Node) bool {
		spec, ok := node.(*ast.ValueSpec)
		if ok && spec.Type != nil && types.ExprString(spec.Type) == "Event" {
			declared = append(declared, spec.Values[0].(*ast.BasicLit).Value)
		}
		return true
	})

	listed := make([]string, len(allEvents))
	for i, event := range allEvents {
		listed[i] = strconv.Quote(string(event))
	}
	require.ElementsMatch(t, declared, listed)
}
