package auditlogs

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/italypaleale/francis/host/local"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/internaltoken"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestAuditLogRoutesPreservePermissionsAndResponses(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	var module *Module
	testutils.NewActorHostForTest(t, func(t *testing.T, h *local.Host) {
		var err error
		module, err = New(t.Context(), Dependencies{DB: db, Actors: h, EnvConfig: &common.EnvConfigSchema{}, AppURL: testAppURL, InternalTokenKeys: internaltoken.NewKeysFromSecret([]byte(testInternalTokenSecret)), CleanupDisabled: true})
		require.NoError(t, err)
	})

	// Alice's own activity leaves out what she did to Bob's account, which the admin list shows, while Carol's entry makes accidental loss of the current-user filter visible
	for id, actor := range map[string]string{"alice": "alice", "bob": "alice", "carol": "carol"} {
		require.NoError(t, db.Create(&model.User{Base: model.Base{ID: id}, Username: id}).Error)
		require.NoError(t, db.Create(&AuditLog{
			Base: model.Base{ID: id + "-log"}, UserID: id, Event: EventSignIn,
			IpAddress: new("192.0.2.1"), UserAgent: "Firefox", Country: "Switzerland", City: "Zurich",
			Data:      Data{"clientName": id + "-client"},
			ActorType: ActorUser, ActorID: actor, ActorName: actor,
		}).Error)
	}

	// Keep authentication lightweight while exercising which scope each route requires
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 {
			return
		}
		status := http.StatusInternalServerError
		if appErr, ok := errors.AsType[*apperror.Error](c.Errors.Last().Err); ok {
			status = appErr.HTTPStatus()
		}
		c.JSON(status, gin.H{"error": c.Errors.String()})
	})
	module.RegisterRoutes(authz.NewMiddleware(nil, auditLogTestAuthenticator{}).Router(router.Group("/api")))

	for _, path := range []string{"/audit-logs", "/admin/audit-logs", "/admin/audit-logs/filters/client-names", "/admin/audit-logs/filters/users"} {
		for _, role := range []string{"", "user", "admin"} {
			t.Run(path+"/"+role, func(t *testing.T) {
				request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api"+path, nil)
				request.Header.Set("X-Test-Role", role)
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				status := http.StatusOK
				if role == "" {
					status = http.StatusUnauthorized
				} else if role != "admin" && path != "/audit-logs" {
					status = http.StatusForbidden
				}
				require.Equal(t, status, response.Code, response.Body.String())
				if status != http.StatusOK {
					return
				}

				assertAuditLogRouteResponse(t, path, response)
			})
		}
	}
}

func TestOwnAuditLogHidesWhereOtherActorsWere(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	h := &handler{service: newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})}
	require.NoError(t, db.Create(&model.User{Base: model.Base{ID: "alice"}, Username: "alice"}).Error)

	for id, actor := range map[string]AuditLog{
		"own":       {ActorType: ActorUser, ActorID: "alice", ActorName: "alice"},
		"admin":     {ActorType: ActorUser, ActorID: "admin", ActorName: "admin"},
		"anonymous": {},
	} {
		actor.ID, actor.UserID, actor.Event = id, "alice", EventLoginCodeCreated
		actor.IpAddress, actor.Country, actor.City, actor.UserAgent = new("192.0.2.1"), "Switzerland", "Zurich", "Firefox"
		actor.Data = Data{"viaName": "key"}
		require.NoError(t, db.Create(&actor).Error)
	}

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/audit-logs", nil)
	authz.SetPrincipal(c, &authz.Principal{UserID: "alice"})
	logs, err := h.listAuditLogsForUserHandler(c)
	require.NoError(t, err)
	require.Len(t, logs.Data, 3)

	for _, log := range logs.Data {
		details := []string{log.IpAddress, log.Country, log.City, log.Data["viaName"]}
		if log.ID == "admin" {
			require.Equal(t, []string{"", "", "", ""}, details)
			require.Empty(t, log.Device)
			require.Equal(t, "admin", log.ActorName)
		} else {
			require.Equal(t, []string{"192.0.2.1", "Switzerland", "Zurich", "key"}, details, log.ID)
			require.NotEmpty(t, log.Device)
		}
	}
}

func TestOwnAuditLogIsNotSortedByHiddenDetails(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
	require.NoError(t, db.Create(&model.User{Base: model.Base{ID: "alice"}, Username: "alice"}).Error)
	require.NoError(t, db.Create(&AuditLog{Base: model.Base{ID: "old"}, UserID: "alice", UserAgent: "Z"}).Error)
	require.NoError(t, db.Model(&AuditLog{}).Where("id = ?", "old").Update("created_at", datatype.DateTime(time.Now().Add(-time.Hour))).Error)
	require.NoError(t, db.Create(&AuditLog{Base: model.Base{ID: "new"}, UserID: "alice", UserAgent: "A"}).Error)

	var options utils.ListRequestOptions
	options.Sort.Column, options.Sort.Direction = "userAgent", "desc"
	logs, _, err := service.ListAuditLogsForUser(t.Context(), "alice", DateRange{}, options)
	require.NoError(t, err)
	require.Len(t, logs, 2)
	require.Equal(t, "new", logs[0].ID)
}

// auditLogTestAuthenticator signs in as alice with the role named in the X-Test-Role header
type auditLogTestAuthenticator struct{}

func (auditLogTestAuthenticator) Kinds() authz.PrincipalKind {
	return authz.KindSession
}

func (auditLogTestAuthenticator) Present(c *gin.Context) bool {
	return c.GetHeader("X-Test-Role") != ""
}

func (auditLogTestAuthenticator) Authenticate(c *gin.Context) (*authz.Principal, error) {
	isAdmin := c.GetHeader("X-Test-Role") == "admin"
	return &authz.Principal{
		Kind:   authz.KindSession,
		UserID: "alice",
		Scopes: authz.UserScopes(isAdmin, authz.KindSession),
	}, nil
}

func assertAuditLogRouteResponse(t *testing.T, path string, response *httptest.ResponseRecorder) {
	t.Helper()
	switch path {
	case "/audit-logs", "/admin/audit-logs":
		var body struct {
			Data       []map[string]any `json:"data"`
			Pagination map[string]any   `json:"pagination"`
		}
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
		require.NotEmpty(t, body.Pagination)
		count := 1
		if path == "/admin/audit-logs" {
			count = 3
		}
		require.Len(t, body.Data, count)
		for _, entry := range body.Data {
			require.Equal(t, "SIGN_IN", entry["event"])
			require.Equal(t, "192.0.2.1", entry["ipAddress"])
			require.Equal(t, "user", entry["actorType"])
			require.Equal(t, entry["actorID"], entry["actorName"])
			require.Equal(t, entry["userID"], entry["username"])
			require.Contains(t, entry, "device")
			require.Contains(t, entry, "createdAt")
			require.NotContains(t, entry, "userAgent")
			if path == "/audit-logs" {
				require.Equal(t, "alice", entry["userID"])
			}
		}
	case "/admin/audit-logs/filters/client-names":
		var names []string
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &names))
		require.ElementsMatch(t, []string{"alice-client", "bob-client", "carol-client"}, names)
	case "/admin/audit-logs/filters/users":
		var users map[string]string
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &users))
		require.Equal(t, map[string]string{"alice": "alice", "bob": "bob", "carol": "carol"}, users)
	}
}
