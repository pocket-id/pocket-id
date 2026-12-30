package oidc

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pocket-id/fosite/v2"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/dto"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

type fakeAuditLogger struct {
	events []auditlogs.Event
	data   []auditlogs.Data
}

func (f *fakeAuditLogger) Create(_ context.Context, event auditlogs.Event, _, _, _ string, data auditlogs.Data, _ *gorm.DB) (auditlogs.AuditLog, bool) {
	f.events = append(f.events, event)
	f.data = append(f.data, data)
	return auditlogs.AuditLog{}, true
}

func (f *fakeAuditLogger) Record(_ context.Context, event auditlogs.Event, _ auditlogs.Origin, _ string, data auditlogs.Data, _ *gorm.DB) {
	f.events = append(f.events, event)
	f.data = append(f.data, data)
}

func TestAuthorizationServiceAuthorizeLogsClientAuthorization(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	auditLogger := &fakeAuditLogger{}
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, auditLogger, nil)

	const (
		userID   = "test-user"
		clientID = "test-client"
	)

	require.NoError(t, db.Create(&model.User{
		ID: userID,
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{
		UserID:   userID,
		ClientID: clientID,
		Scope:    datatype.StringList{"openid"},
	}).Error)

	authorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: time.Now().UTC(),
		requester:          newTestAuthorizeRequester("audit-request", clientID, ""),
		meta:               requestMeta{IPAddress: "203.0.113.1", UserAgent: "test-agent"},
	})
	require.NoError(t, err)
	require.False(t, authorization.RequiresInteraction)

	require.Equal(t, []auditlogs.Event{auditlogs.EventClientAuthorization}, auditLogger.events)
	require.Equal(t, auditlogs.Data{"clientID": clientID, "clientName": "Test Client"}, auditLogger.data[0])
}

func TestAuthorizationServiceRejectsCustomScopeWithoutResource(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID   = "test-user"
		clientID = "test-client"
	)
	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)

	// A custom permission requested with no resource must be rejected at the
	// authorize endpoint, not displayed on the consent screen.
	requester := newTestAuthorizeRequesterWithForm("bad-scope-request", clientID, url.Values{})
	requester.(*fosite.AuthorizeRequest).RequestedScope = fosite.Arguments{"openid", "users:read"}

	_, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: time.Now().UTC(),
		requester:          requester,
		meta:               requestMeta{},
	})
	require.Error(t, err)

	var rfcErr *fosite.RFC6749Error
	require.ErrorAs(t, err, &rfcErr)
	require.Equal(t, "invalid_scope", rfcErr.ErrorField)
}

// TestAuthorizationServiceCollapsesResourceErrorsBeforeAuthentication guards the pre-authentication resource validation against API enumeration.
// An unknown API and an API the client is simply not granted are different backend states, but the authorize endpoint runs before the user logs in, so both must surface the exact same generic error; otherwise anyone holding a public client_id could diff the responses to map which API audiences exist and which ones the client may request.
func TestAuthorizationServiceCollapsesResourceErrorsBeforeAuthentication(t *testing.T) {
	const (
		clientID   = "test-client"
		knownAPI   = "https://api.orders.example.com"
		unknownAPI = "https://api.unknown.example.com"
	)

	authorizeWithResource := func(t *testing.T, apiAccess APIAccessProvider, resource string) error {
		t.Helper()
		db := testutils.NewDatabaseForTest(t)
		require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)
		service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, apiAccess)

		requester := newTestAuthorizeRequesterWithForm("resource-probe", clientID, url.Values{"resource": {resource}})
		_, err := service.authorize(t.Context(), authorizeInput{
			userID:             "test-user",
			authenticationTime: time.Now().UTC(),
			requester:          requester,
		})
		return err
	}

	// The targeted API does not exist at all
	unknownErr := authorizeWithResource(t, userAccess(map[string][]string{}), unknownAPI)
	// The targeted API exists but this client has not been granted access to it
	ungrantedErr := authorizeWithResource(t, fakeAPIAccess{allowed: map[string]map[SubjectType][]string{knownAPI: {}}}, knownAPI)

	require.Error(t, unknownErr)
	require.Error(t, ungrantedErr)

	var unknownRFC, ungrantedRFC *fosite.RFC6749Error
	require.ErrorAs(t, unknownErr, &unknownRFC)
	require.ErrorAs(t, ungrantedErr, &ungrantedRFC)

	// Both states collapse to the identical generic error, so an anonymous caller cannot tell an unknown API from an ungranted one
	require.Equal(t, "invalid_request", unknownRFC.ErrorField)
	require.Equal(t, unknownRFC.ErrorField, ungrantedRFC.ErrorField)
	require.Equal(t, unknownRFC.GetDescription(), ungrantedRFC.GetDescription())
	// The ungranted case must not leak fosite's access_denied, which would reveal that the API exists
	require.NotEqual(t, "access_denied", ungrantedRFC.ErrorField)
}

func TestAuthorizationServiceConsentStepLogsNewClientAuthorization(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	auditLogger := &fakeAuditLogger{}
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, auditLogger, nil)

	const (
		userID        = "test-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.User{
		ID: userID,
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:              interactionID,
		Scopes:          datatype.StringList{"openid"},
		ClientID:        clientID,
		ConsentRequired: true,
		RequestedAt:     datatype.DateTime(time.Now().UTC()),
		Parameters:      map[string]string{},
	}).Error)

	response, err := service.completeInteractionStep(t.Context(), interactionID, userID, "test-session", interactionStepConsent, nil, "", time.Now().UTC(), requestMeta{})
	require.NoError(t, err)
	require.NotEmpty(t, response.RedirectURL)

	require.Equal(t, []auditlogs.Event{auditlogs.EventNewClientAuthorization}, auditLogger.events)
	require.Equal(t, auditlogs.Data{"clientID": clientID, "clientName": "Test Client"}, auditLogger.data[0])
}

// TestAuthorizationServiceConsentStepGrantsOnlyApprovedScopes guards that scopes the user deselects on the consent screen are neither consented to nor granted when the request resumes
func TestAuthorizationServiceConsentStepGrantsOnlyApprovedScopes(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))

	const (
		userID        = "test-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
		api           = "https://api.example.com"
	)

	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, userAccess(map[string][]string{
		api: {"users.read", "users.write"},
	}))

	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)
	// The user approved every scope before, also one of another API
	otherAPIKey := consentScopeKey("https://other.example.com", "users.write")
	require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID, Scope: datatype.StringList{"openid", "email", consentScopeKey(api, "users.read"), consentScopeKey(api, "users.write"), otherAPIKey}}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:              interactionID,
		Scopes:          datatype.StringList{"openid", "email", "users.read", "users.write"},
		ClientID:        clientID,
		ConsentRequired: true,
		RequestedAt:     datatype.DateTime(time.Now().UTC()),
		Parameters:      map[string]string{"scope": "openid email users.read users.write", "resource": api},
	}).Error)

	// The user deselects users.write and does not send openid, which must still be kept
	response, err := service.completeInteractionStep(t.Context(), interactionID, userID, "test-session", interactionStepConsent, []string{"email", "users.read"}, "", time.Now().UTC(), requestMeta{})
	require.NoError(t, err)
	require.NotEmpty(t, response.RedirectURL)

	// The interaction session and the parameters the resumed request is rebuilt from only carry the approved scopes
	var interactionSession InteractionSession
	require.NoError(t, db.First(&interactionSession, "id = ?", interactionID).Error)
	require.Equal(t, datatype.StringList{"openid", "email", "users.read"}, interactionSession.Scopes)
	require.Equal(t, "openid email users.read", interactionSession.Parameters["scope"])

	// The earlier consent for the deselected scope is gone, or the next request would get it without asking
	var authorizedClient model.UserAuthorizedClient
	require.NoError(t, db.First(&authorizedClient, "user_id = ? AND client_id = ?", userID, clientID).Error)
	require.Contains(t, authorizedClient.Scope, consentScopeKey(api, "users.read"))
	require.NotContains(t, authorizedClient.Scope, consentScopeKey(api, "users.write"))
	require.Contains(t, authorizedClient.Scope, otherAPIKey)

	authorize := func(scopes ...string) (fosite.AuthorizeRequester, authorizationResult, error) {
		requester := newTestAuthorizeRequesterWithForm("resumed-request", clientID, url.Values{"resource": {api}})
		requester.(*fosite.AuthorizeRequest).RequestedScope = fosite.Arguments(scopes)
		authorization, err := service.authorize(t.Context(), authorizeInput{
			userID:             userID,
			authenticationTime: time.Now().UTC(),
			requester:          requester,
			interactionID:      interactionID,
		})
		return requester, authorization, err
	}

	// Replaying the original scopes must not grant the deselected one
	_, _, err = authorize("openid", "email", "users.read", "users.write")
	require.ErrorIs(t, err, fosite.ErrInvalidRequest)

	// The resumed request grants exactly the approved scopes
	requester, authorization, err := authorize("openid", "email", "users.read")
	require.NoError(t, err)
	require.False(t, authorization.RequiresInteraction)
	require.ElementsMatch(t, []string{"openid", "email", "users.read"}, []string(requester.GetGrantedScopes()))
}

// TestAuthorizationServiceHidesScopesTheUserCantHold guards that a scope the user's role lacks is neither shown on the consent screen, consented to, nor granted
func TestAuthorizationServiceHidesScopesTheUserCantHold(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))

	const (
		userID        = "test-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
		api           = "https://id.example.com/api"
	)

	apiAccess := userAccess(map[string][]string{api: {"users:read", "users:write"}})
	apiAccess.unheld = []string{"users:write"}
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, apiAccess)

	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:              interactionID,
		Scopes:          datatype.StringList{"openid", "users:read", "users:write"},
		ClientID:        clientID,
		ConsentRequired: true,
		RequestedAt:     datatype.DateTime(time.Now().UTC()),
		Parameters:      map[string]string{"scope": "openid users:read users:write", "resource": api},
	}).Error)

	interaction, err := service.getInteractionSession(t.Context(), interactionID, userID)
	require.NoError(t, err)
	require.Equal(t, []string{"openid", "users:read"}, interaction.Scopes)
	require.Len(t, interaction.ScopeInfo, 1)

	_, err = service.completeInteractionStep(t.Context(), interactionID, userID, "test-session", interactionStepConsent, nil, "", time.Now().UTC(), requestMeta{})
	require.NoError(t, err)

	var authorizedClient model.UserAuthorizedClient
	require.NoError(t, db.First(&authorizedClient, "user_id = ? AND client_id = ?", userID, clientID).Error)
	require.NotContains(t, authorizedClient.Scope, consentScopeKey(api, "users:write"))

	requester := newTestAuthorizeRequesterWithForm("resumed-request", clientID, url.Values{"resource": {api}})
	requester.(*fosite.AuthorizeRequest).RequestedScope = fosite.Arguments{"openid", "users:read", "users:write"}
	authorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: time.Now().UTC(),
		requester:          requester,
		interactionID:      interactionID,
	})
	require.NoError(t, err)
	require.False(t, authorization.RequiresInteraction)
	require.ElementsMatch(t, []string{"openid", "users:read"}, []string(requester.GetGrantedScopes()))
}

func TestAuthorizationServiceConsentStepRejectsUnrequestedScopes(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID        = "test-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:              interactionID,
		Scopes:          datatype.StringList{"openid", "email"},
		ClientID:        clientID,
		ConsentRequired: true,
		RequestedAt:     datatype.DateTime(time.Now().UTC()),
		Parameters:      map[string]string{"scope": "openid email"},
	}).Error)

	// The approval may only remove scopes, so a scope the client never requested is rejected
	_, err := service.completeInteractionStep(t.Context(), interactionID, userID, "test-session", interactionStepConsent, []string{"email", "groups"}, "", time.Now().UTC(), requestMeta{})
	require.Error(t, err)

	// Nothing is consented to and the interaction is left untouched
	var interactionSession InteractionSession
	require.NoError(t, db.First(&interactionSession, "id = ?", interactionID).Error)
	require.True(t, interactionSession.ConsentRequired)
	require.Equal(t, datatype.StringList{"openid", "email"}, interactionSession.Scopes)
	require.ErrorIs(t, db.First(&model.UserAuthorizedClient{}, "user_id = ? AND client_id = ?", userID, clientID).Error, gorm.ErrRecordNotFound)
}

func TestNarrowInteractionScopes(t *testing.T) {
	newSession := func() *InteractionSession {
		return &InteractionSession{
			Scopes:     datatype.StringList{"openid", "profile", "email", "offline_access"},
			Parameters: map[string]string{"scope": "openid profile email offline_access"},
		}
	}

	t.Run("nil approval keeps every requested scope", func(t *testing.T) {
		session := newSession()
		require.NoError(t, narrowInteractionScopes(session, nil))
		require.Equal(t, datatype.StringList{"openid", "profile", "email", "offline_access"}, session.Scopes)
		require.Equal(t, "openid profile email offline_access", session.Parameters["scope"])
	})

	t.Run("empty approval keeps only the required scopes", func(t *testing.T) {
		session := newSession()
		require.NoError(t, narrowInteractionScopes(session, []string{}))
		require.Equal(t, datatype.StringList{"openid"}, session.Scopes)
		require.Equal(t, "openid", session.Parameters["scope"])
	})

	t.Run("approval keeps the requested order", func(t *testing.T) {
		session := newSession()
		require.NoError(t, narrowInteractionScopes(session, []string{"offline_access", "profile"}))
		require.Equal(t, datatype.StringList{"openid", "profile", "offline_access"}, session.Scopes)
		require.Equal(t, "openid profile offline_access", session.Parameters["scope"])
	})

	t.Run("approval of an unrequested scope is rejected", func(t *testing.T) {
		session := newSession()
		require.Error(t, narrowInteractionScopes(session, []string{"groups"}))
		require.Equal(t, datatype.StringList{"openid", "profile", "email", "offline_access"}, session.Scopes)
	})

	t.Run("nil parameters are initialized", func(t *testing.T) {
		session := &InteractionSession{Scopes: datatype.StringList{"openid", "email"}}
		require.NoError(t, narrowInteractionScopes(session, []string{}))
		require.Equal(t, "openid", session.Parameters["scope"])
	})
}

func TestAuthorizationServiceConcurrentConsents(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		user := model.User{Username: "test-user"}
		require.NoError(t, db.Create(&user).Error)
		client := model.Client{Name: "Test Client"}
		require.NoError(t, db.Create(&client).Error)
		service := newAuthorizationService(db, newInteractionSessionService(db), nil, &fakeAuditLogger{}, userAccess(nil))

		// Consents of the same user in several tabs all succeed and keep every scope
		scopes := make([]string, 10)
		var wg sync.WaitGroup
		errs := make([]error, len(scopes))
		for i := range scopes {
			scopes[i] = fmt.Sprintf("scope-%d", i)
			wg.Go(func() {
				_, errs[i] = service.consent(t.Context(), user.ID, client.ID, []string{scopes[i]}, nil)
			})
		}
		wg.Wait()
		require.NoError(t, errors.Join(errs...))

		var authorizedClient model.UserAuthorizedClient
		require.NoError(t, db.First(&authorizedClient, "user_id = ? AND client_id = ?", user.ID, client.ID).Error)
		require.ElementsMatch(t, scopes, authorizedClient.Scope)
	})
}

func TestAuthorizationServiceConsentMergesAudienceQualifiedScopeKeys(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	auditLogger := &fakeAuditLogger{}

	const (
		userID   = "test-user"
		clientID = "test-client"
		apiA     = "https://api-a.example.com"
		apiB     = "https://api-b.example.com"
	)

	service := newAuthorizationService(db, newInteractionSessionService(db), nil, auditLogger, userAccess(map[string][]string{
		apiA: {"read"},
		apiB: {"read"},
	}))

	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)

	apiAConsent := consentKeysForGrant(apiA, apiA, []string{"openid", "read"})
	apiBConsent := consentKeysForGrant(apiB, apiB, []string{"openid", "read"})

	hasAlreadyAuthorized, err := service.consent(t.Context(), userID, clientID, apiAConsent, nil)
	require.NoError(t, err)
	require.False(t, hasAlreadyAuthorized)

	hasAlreadyAuthorized, err = service.consent(t.Context(), userID, clientID, apiBConsent, nil)
	require.NoError(t, err)
	require.False(t, hasAlreadyAuthorized)

	var authorizedClient model.UserAuthorizedClient
	require.NoError(t, db.First(&authorizedClient, "user_id = ? AND client_id = ?", userID, clientID).Error)
	require.ElementsMatch(t, []string{
		"openid",
		consentScopeKey(apiA, "read"), consentAudienceKey(apiA),
		consentScopeKey(apiB, "read"), consentAudienceKey(apiB),
	}, authorizedClient.Scope)

	hasAuthorizedAPIA, err := service.hasAuthorizedClient(t.Context(), clientID, userID, apiAConsent)
	require.NoError(t, err)
	require.True(t, hasAuthorizedAPIA)
	hasAuthorizedAPIB, err := service.hasAuthorizedClient(t.Context(), clientID, userID, apiBConsent)
	require.NoError(t, err)
	require.True(t, hasAuthorizedAPIB)

	form := url.Values{
		"prompt":   {"none"},
		"resource": {apiA},
	}
	requester := newTestAuthorizeRequesterWithForm("silent-api-a-request", clientID, form)
	requester.(*fosite.AuthorizeRequest).RequestedScope = fosite.Arguments{"openid", "read"}

	authorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: time.Now().UTC(),
		requester:          requester,
		meta:               requestMeta{IPAddress: "203.0.113.1", UserAgent: "test-agent"},
	})
	require.NoError(t, err)
	require.False(t, authorization.RequiresInteraction)
	require.Equal(t, []auditlogs.Event{auditlogs.EventClientAuthorization}, auditLogger.events)
}

// TestAuthorizationServiceRequiresConsentForScopelessAPIAccess guards that a token audienced to a custom API always needs
// its own consent, even when the grant carries no custom scope and the user already consented to a plain login.
func TestAuthorizationServiceRequiresReauthenticationForAdminAccess(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))

	const (
		userID   = "test-user"
		clientID = "test-client"
	)
	pocketIDAPI := authz.ResourceURI(common.EnvConfig.AppURL)
	otherAPI := "https://api-a.example.com"

	// Another API may name a permission like Pocket ID's admin access scope without it meaning anything there
	scopes := []string{string(authz.UsersRead), string(authz.AdminAccessWrite)}
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, userAccess(map[string][]string{
		pocketIDAPI: scopes,
		otherAPI:    scopes,
	}))

	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)

	tests := []struct {
		name                 string
		resource             string
		scope                authz.Scope
		wantReauthentication bool
	}{
		{name: "a grant with admin access to Pocket ID", resource: pocketIDAPI, scope: authz.AdminAccessWrite, wantReauthentication: true},
		{name: "a grant requested through the MCP endpoint", resource: authz.MCPResourceURI(common.EnvConfig.AppURL), scope: authz.AdminAccessWrite, wantReauthentication: true},
		{name: "a grant without admin access", resource: pocketIDAPI, scope: authz.UsersRead},
		{name: "a grant for another API", resource: otherAPI, scope: authz.AdminAccessWrite},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The consent is already on record, so only the reauthentication can still ask for an interaction
			_, err := service.consent(t.Context(), userID, clientID, consentKeysForGrant(canonicalResource(tt.resource), tt.resource, []string{string(tt.scope)}), nil)
			require.NoError(t, err)

			requester := newTestAuthorizeRequesterWithForm(tt.name, clientID, url.Values{"resource": {tt.resource}})
			requester.(*fosite.AuthorizeRequest).RequestedScope = fosite.Arguments{string(tt.scope)}
			authorization, err := service.authorize(t.Context(), authorizeInput{
				userID:             userID,
				authenticationTime: time.Now().UTC(),
				requester:          requester,
				meta:               requestMeta{IPAddress: "203.0.113.1", UserAgent: "test-agent"},
			})
			require.NoError(t, err)
			require.Equal(t, tt.wantReauthentication, authorization.RequiresInteraction)
		})
	}
}

func TestAuthorizationServiceRequiresReauthenticationForAdminAccessGainedDuringTheInteraction(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))

	const (
		userID    = "test-user"
		clientID  = "test-client"
		sessionID = "session"
	)
	pocketIDAPI := authz.ResourceURI(common.EnvConfig.AppURL)
	scope := string(authz.AdminAccessWrite)
	apiAccess := userAccess(map[string][]string{pocketIDAPI: {scope}})
	apiAccess.unheld = []string{scope}
	reauth := &fakeReauthenticationConsumer{token: testReauthenticationToken, userID: userID, reauthenticatedAt: time.Now().UTC()}
	service := newAuthorizationService(db, newInteractionSessionService(db), reauth, nil, apiAccess)
	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)

	parameters := map[string]string{"resource": pocketIDAPI, "prompt": "consent", "scope": "openid " + scope}
	authorize := func(interactionID string) (authorizationResult, fosite.AuthorizeRequester) {
		requester := newTestAuthorizeRequesterWithForm("request", clientID, url.Values{"resource": {pocketIDAPI}, "prompt": {"consent"}})
		requester.(*fosite.AuthorizeRequest).RequestedScope = fosite.Arguments{"openid", scope}
		result, err := service.authorize(t.Context(), authorizeInput{
			userID:             userID,
			sessionID:          sessionID,
			authenticationTime: time.Now().UTC(),
			requester:          requester,
			interactionID:      interactionID,
			requestParams:      parameters,
		})
		require.NoError(t, err)
		return result, requester
	}
	complete := func(interactionID string, step interactionStep, reauthenticationToken string) {
		_, err := service.completeInteractionStep(t.Context(), interactionID, userID, sessionID, step, nil, reauthenticationToken, time.Now().UTC(), requestMeta{})
		require.NoError(t, err)
	}

	// The user can't grant admin access when the interaction starts, so it only asks for the consent
	started, _ := authorize("")
	require.True(t, started.RequiresInteraction)

	// The user becomes an admin before finishing it
	service.apiAccess = userAccess(map[string][]string{pocketIDAPI: {scope}})
	complete(started.InteractionID, interactionStepConsent, "")
	resumed, _ := authorize(started.InteractionID)
	require.True(t, resumed.RequiresInteraction)
	interaction, err := service.getInteractionSession(t.Context(), started.InteractionID, userID)
	require.NoError(t, err)
	require.Equal(t, interactionStepReauthenticate, interaction.CurrentStep)

	// The passkey completes it
	complete(started.InteractionID, interactionStepReauthenticate, testReauthenticationToken)
	granted, requester := authorize(started.InteractionID)
	require.False(t, granted.RequiresInteraction)
	require.Contains(t, requester.GetGrantedScopes(), scope)
}

func TestAuthorizationServiceNamesTheRequestedAPI(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	const (
		userID   = "test-user"
		clientID = "test-client"
		api      = "https://api-a.example.com"
	)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, userAccess(map[string][]string{api: {}}))
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)

	// A request for an API without any of its permissions would otherwise look like a plain sign-in
	for id, parameters := range map[string]map[string]string{
		"with-api":      {"scope": "openid", "resource": api},
		"plain-sign-in": {"scope": "openid"},
	} {
		require.NoError(t, db.Create(&InteractionSession{
			ID:              id,
			Scopes:          datatype.StringList{"openid"},
			ClientID:        clientID,
			ConsentRequired: true,
			RequestedAt:     datatype.DateTime(time.Now().UTC()),
			Parameters:      parameters,
		}).Error)
	}

	interaction, err := service.getInteractionSession(t.Context(), "with-api", userID)
	require.NoError(t, err)
	require.Equal(t, &dto.RequestedAPIDto{Name: "API " + api, Audience: api}, interaction.API)

	interaction, err = service.getInteractionSession(t.Context(), "plain-sign-in", userID)
	require.NoError(t, err)
	require.Nil(t, interaction.API)
}

func TestAuthorizationServiceRequiresConsentForScopelessAPIAccess(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))

	const (
		userID   = "test-user"
		clientID = "test-client"
		api      = "https://api-a.example.com"
	)

	// The client may reach the API but was granted none of its permissions, which is the MCP-style scopeless grant
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, userAccess(map[string][]string{
		api: {},
	}))

	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)

	// The user has already signed in to this client, so a bare identity consent is on record
	_, err := service.consent(t.Context(), userID, clientID, []string{"openid"}, nil)
	require.NoError(t, err)

	// That consent must not carry over to a request audienced at the API
	form := url.Values{"prompt": {"none"}, "resource": {api}}
	requester := newTestAuthorizeRequesterWithForm("silent-api-request", clientID, form)
	requester.(*fosite.AuthorizeRequest).RequestedScope = fosite.Arguments{"openid"}

	_, err = service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: time.Now().UTC(),
		requester:          requester,
		meta:               requestMeta{IPAddress: "203.0.113.1", UserAgent: "test-agent"},
	})
	require.Error(t, err)

	// Once the API access itself is consented to, the same silent request goes through
	_, err = service.consent(t.Context(), userID, clientID, consentKeysForGrant(api, api, []string{"openid"}), nil)
	require.NoError(t, err)

	requester = newTestAuthorizeRequesterWithForm("silent-api-request-2", clientID, form)
	requester.(*fosite.AuthorizeRequest).RequestedScope = fosite.Arguments{"openid"}
	authorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: time.Now().UTC(),
		requester:          requester,
		meta:               requestMeta{IPAddress: "203.0.113.1", UserAgent: "test-agent"},
	})
	require.NoError(t, err)
	require.False(t, authorization.RequiresInteraction)
}

func TestAuthorizationServiceAuthorizeConsumesInteractionSession(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID        = "test-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.User{
		ID: userID,
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{
		UserID:   userID,
		ClientID: clientID,
		Scope:    datatype.StringList{"openid"},
	}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:          interactionID,
		Scopes:      datatype.StringList{"openid"},
		ClientID:    clientID,
		RequestedAt: datatype.DateTime(time.Now().UTC()),
		Parameters:  map[string]string{},
	}).Error)

	authorize := func() (authorizationResult, error) {
		return service.authorize(t.Context(), authorizeInput{
			userID:             userID,
			authenticationTime: time.Now().UTC(),
			requester:          newTestAuthorizeRequester("consume-request", clientID, ""),
			interactionID:      interactionID,
		})
	}

	authorization, err := authorize()
	require.NoError(t, err)
	require.False(t, authorization.RequiresInteraction)

	// The interaction session is consumed together with the grant and must be single-use
	var count int64
	require.NoError(t, db.Model(&InteractionSession{}).Where("id = ?", interactionID).Count(&count).Error)
	require.Zero(t, count)

	_, err = authorize()
	require.ErrorIs(t, err, fosite.ErrInvalidRequest)
}

func TestInteractionSessionServiceGetRejectsExpiredSession(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newInteractionSessionService(db)

	const (
		clientID      = "test-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:          interactionID,
		Scopes:      datatype.StringList{"openid"},
		ClientID:    clientID,
		RequestedAt: datatype.DateTime(time.Now().UTC()),
		Parameters:  map[string]string{},
	}).Error)

	_, err := service.get(t.Context(), interactionID)
	require.NoError(t, err)

	// Backdate the session past its lifetime; BeforeCreate stamps CreatedAt, so update directly
	expiredCreatedAt := datatype.DateTime(time.Now().Add(-interactionSessionLifetime - time.Minute))
	require.NoError(t, db.Model(&InteractionSession{}).Where("id = ?", interactionID).Update("created_at", expiredCreatedAt).Error)

	_, err = service.get(t.Context(), interactionID)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func TestAuthorizationServiceCompleteInteractionRejectsDisabledClient(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID        = "test-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:              interactionID,
		Scopes:          datatype.StringList{"openid"},
		ClientID:        clientID,
		ConsentRequired: true,
		RequestedAt:     datatype.DateTime(time.Now().UTC()),
		Parameters:      map[string]string{},
	}).Error)

	// The admin disables the client while the user is on the consent screen
	require.NoError(t, db.Model(&model.Client{}).Where("id = ?", clientID).Update("disabled", true).Error)

	_, err := service.getInteractionSession(t.Context(), interactionID, "")
	require.True(t, apperror.IsCode(err, apperror.CodeClientDisabled), "expected a disabled client error, got %v", err)

	_, err = service.completeInteractionStep(t.Context(), interactionID, userID, "test-session", interactionStepConsent, nil, "", time.Now().UTC(), requestMeta{})
	require.True(t, apperror.IsCode(err, apperror.CodeClientDisabled), "expected a disabled client error, got %v", err)

	var authorizations int64
	require.NoError(t, db.Model(&model.UserAuthorizedClient{}).Where("client_id = ?", clientID).Count(&authorizations).Error)
	require.Zero(t, authorizations)
}

func TestInteractionAPIClassifiesMissingSession(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	_, err := service.getInteractionSession(t.Context(), "missing-interaction", "")
	require.True(t, apperror.IsCode(err, apperror.CodeNotFound))

	_, err = service.completeInteractionStep(t.Context(), "missing-interaction", "user", "test-session", interactionStepConsent, nil, "", time.Now().UTC(), requestMeta{})
	require.True(t, apperror.IsCode(err, apperror.CodeNotFound))
}

func TestAuthorizationServiceAuthorizeBindsScopesToInteractionSession(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID   = "test-user"
		clientID = "test-client"
	)

	require.NoError(t, db.Create(&model.User{
		ID: userID,
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID, Scope: datatype.StringList{"openid"}}).Error)

	newInteractionSession := func(id string) {
		require.NoError(t, db.Create(&InteractionSession{
			ID:          id,
			Scopes:      datatype.StringList{"openid"},
			ClientID:    clientID,
			RequestedAt: datatype.DateTime(time.Now().UTC()),
			Parameters:  map[string]string{},
		}).Error)
	}

	authorize := func(interactionID string, scopes ...string) (authorizationResult, error) {
		requester := newTestAuthorizeRequester("scope-binding-request", clientID, "")
		requester.(*fosite.AuthorizeRequest).RequestedScope = fosite.Arguments(scopes)
		return service.authorize(t.Context(), authorizeInput{
			userID:             userID,
			authenticationTime: time.Now().UTC(),
			requester:          requester,
			interactionID:      interactionID,
		})
	}

	// Scopes matching the consented interaction session are granted
	newInteractionSession("matching-interaction")
	authorization, err := authorize("matching-interaction", "openid")
	require.NoError(t, err)
	require.False(t, authorization.RequiresInteraction)

	// Scopes added to the URL after consent must not be granted silently
	newInteractionSession("escalated-interaction")
	_, err = authorize("escalated-interaction", "openid", "profile", "email", "groups")
	require.ErrorIs(t, err, fosite.ErrInvalidRequest)

	// The user must not have been recorded as having authorized the escalated scopes
	var authorizedClient model.UserAuthorizedClient
	require.NoError(t, db.First(&authorizedClient, "user_id = ? AND client_id = ?", userID, clientID).Error)
	require.Equal(t, datatype.StringList{"openid"}, authorizedClient.Scope)
}

func TestAuthorizationServiceAuthorizeAsksAgainForConsentRevokedDuringTheInteraction(t *testing.T) {
	const (
		userID    = "test-user"
		clientID  = "test-client"
		sessionID = "session"
	)
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	reauth := &fakeReauthenticationConsumer{token: testReauthenticationToken, userID: userID, reauthenticatedAt: time.Now().UTC()}
	service := newAuthorizationService(db, newInteractionSessionService(db), reauth, nil, nil)
	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID, Scope: datatype.StringList{"openid"}}).Error)

	authorize := func(interactionID string) authorizationResult {
		result, err := service.authorize(t.Context(), authorizeInput{
			userID:             userID,
			sessionID:          sessionID,
			authenticationTime: time.Now().UTC(),
			requester:          newTestAuthorizeRequester("request", clientID, "login"),
			interactionID:      interactionID,
			requestParams:      map[string]string{"prompt": "login", "scope": "openid"},
		})
		require.NoError(t, err)
		return result
	}

	// The user already consented, so the interaction only asks for the passkey
	started := authorize("")
	require.True(t, started.RequiresInteraction)
	_, err := service.completeInteractionStep(t.Context(), started.InteractionID, userID, sessionID, interactionStepReauthenticate, nil, testReauthenticationToken, time.Now().UTC(), requestMeta{})
	require.NoError(t, err)

	// A metadata document client that changes its redirect URIs loses every consent
	_, err = NewStore(db, nil).revokeClientGrants(t.Context(), clientID)
	require.NoError(t, err)

	// The resumed request must not grant and record the consent that is gone
	require.True(t, authorize(started.InteractionID).RequiresInteraction)
	interaction, err := service.getInteractionSession(t.Context(), started.InteractionID, userID)
	require.NoError(t, err)
	require.Equal(t, interactionStepConsent, interaction.CurrentStep)

	// Consenting again completes the request
	_, err = service.completeInteractionStep(t.Context(), started.InteractionID, userID, sessionID, interactionStepConsent, nil, "", time.Now().UTC(), requestMeta{})
	require.NoError(t, err)
	require.False(t, authorize(started.InteractionID).RequiresInteraction)
}

func TestAuthorizationServiceAuthorizeRejectsInteractionSessionOfOtherClient(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID        = "test-user"
		clientID      = "test-client"
		otherClientID = "other-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.User{
		ID: userID,
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   otherClientID,
		Name: "Other Client",
	}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:          interactionID,
		Scopes:      datatype.StringList{"openid"},
		ClientID:    clientID,
		RequestedAt: datatype.DateTime(time.Now().UTC()),
		Parameters:  map[string]string{},
	}).Error)

	_, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: time.Now().UTC(),
		requester:          newTestAuthorizeRequester("other-client-request", otherClientID, ""),
		interactionID:      interactionID,
	})
	require.ErrorIs(t, err, fosite.ErrInvalidRequest)
}

func TestAuthorizationServiceAuthorizeSwitchesUserAndResetsRequirements(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID        = "test-user"
		otherUserID   = "other-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.User{
		ID:       userID,
		Username: "test-user",
	}).Error)
	require.NoError(t, db.Create(&model.User{
		ID:       otherUserID,
		Username: "other-user",
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{
		UserID:   userID,
		ClientID: clientID,
		Scope:    datatype.StringList{"openid"},
	}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:                       interactionID,
		Scopes:                   datatype.StringList{"openid"},
		ClientID:                 clientID,
		SessionID:                new("first-session"),
		ReauthenticatedAt:        new(datatype.DateTime(time.Now().Add(-time.Minute).UTC())),
		ReauthenticationRequired: false,
		RequestedAt:              datatype.DateTime(time.Now().UTC()),
		Parameters: map[string]string{
			"prompt": "login",
		},
	}).Error)

	authorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             otherUserID,
		sessionID:          "other-session",
		authenticationTime: time.Now().UTC(),
		requester:          newTestAuthorizeRequester("other-user-request", clientID, ""),
		interactionID:      interactionID,
	})
	require.NoError(t, err)
	require.True(t, authorization.RequiresInteraction)
	require.Equal(t, interactionID, authorization.InteractionID)

	var interactionSession InteractionSession
	require.NoError(t, db.First(&interactionSession, "id = ?", interactionID).Error)
	require.NotNil(t, interactionSession.SessionID)
	require.Equal(t, "other-session", *interactionSession.SessionID)
	require.True(t, interactionSession.ConsentRequired)
	require.True(t, interactionSession.ReauthenticationRequired)
	require.Nil(t, interactionSession.ReauthenticatedAt)
}

// The completed steps are stored on the interaction, so without the session check a second session of the same user could collect the grant that the first one proved the passkey for
func TestAuthorizationServiceAuthorizeCountsCompletedStepsOnlyForTheirSession(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID        = "test-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:                interactionID,
		Scopes:            datatype.StringList{"openid"},
		ClientID:          clientID,
		SessionID:         new("first-session"),
		ReauthenticatedAt: new(datatype.DateTime(time.Now().UTC())),
		RequestedAt:       datatype.DateTime(time.Now().UTC()),
		Parameters:        map[string]string{"prompt": "login"},
	}).Error)

	authorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		sessionID:          "second-session",
		authenticationTime: time.Now().UTC(),
		requester:          newTestAuthorizeRequester("second-session-request", clientID, "login"),
		interactionID:      interactionID,
	})
	require.NoError(t, err)
	require.True(t, authorization.RequiresInteraction)

	var interactionSession InteractionSession
	require.NoError(t, db.First(&interactionSession, "id = ?", interactionID).Error)
	require.True(t, interactionSession.ReauthenticationRequired)
	require.Nil(t, interactionSession.ReauthenticatedAt)
}

func TestAuthorizationServiceAuthorizeReusesInteractionWhileNotSignedIn(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const clientID = "test-client"

	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)

	first, err := service.authorize(t.Context(), authorizeInput{
		requester:     newTestAuthorizeRequester("first-request", clientID, ""),
		requestParams: map[string]string{"client_id": clientID},
	})
	require.NoError(t, err)
	require.True(t, first.RequiresInteraction)

	resumed, err := service.authorize(t.Context(), authorizeInput{
		requester:     newTestAuthorizeRequester("resumed-request", clientID, ""),
		requestParams: map[string]string{"client_id": clientID},
		interactionID: first.InteractionID,
	})
	require.NoError(t, err)
	require.True(t, resumed.RequiresInteraction)
	require.Equal(t, first.InteractionID, resumed.InteractionID)

	var count int64
	require.NoError(t, db.Model(&InteractionSession{}).Count(&count).Error)
	require.Equal(t, int64(1), count)
}

func TestAuthorizationServiceAuthorizeRejectsOversizedRequest(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const clientID, userID = "test-client", "test-user"
	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client", SkipConsent: true}).Error)

	// Each character takes six bytes once stored
	// A visitor's request would be stored with an interaction, and a signed-in user's one with the grant
	form := url.Values{"nonce": {"small", strings.Repeat("<", maxRequestParametersSize/2)}}
	for _, user := range []string{"", userID} {
		requester := newTestAuthorizeRequesterWithForm("oversized-request", clientID, form)
		requester.(*fosite.AuthorizeRequest).Client = Client{ID: clientID, Name: "Test Client", SkipConsent: true}
		_, err := service.authorize(t.Context(), authorizeInput{
			userID:             user,
			authenticationTime: time.Now().UTC(),
			requester:          requester,
		})
		require.ErrorIs(t, err, fosite.ErrInvalidRequest)
	}

	var count int64
	require.NoError(t, db.Model(&InteractionSession{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestAuthorizationServiceAuthorizeRequiresLoginForUserBoundInteraction(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID        = "test-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.User{
		ID: userID,
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:          interactionID,
		Scopes:      datatype.StringList{"openid"},
		ClientID:    clientID,
		SessionID:   new("first-session"),
		RequestedAt: datatype.DateTime(time.Now().UTC()),
		Parameters:  map[string]string{},
	}).Error)

	_, err := service.authorize(t.Context(), authorizeInput{
		requester:     newTestAuthorizeRequester("unauthenticated-bound-request", clientID, ""),
		interactionID: interactionID,
	})
	require.ErrorIs(t, err, fosite.ErrLoginRequired)
}

func TestAuthorizationServiceCompleteInteractionBindsUserToSession(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID        = "test-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.User{
		ID: userID,
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:              interactionID,
		Scopes:          datatype.StringList{"openid"},
		ClientID:        clientID,
		ConsentRequired: true,
		RequestedAt:     datatype.DateTime(time.Now().UTC()),
		Parameters:      map[string]string{},
	}).Error)

	response, err := service.completeInteractionStep(t.Context(), interactionID, userID, "test-session", interactionStepConsent, nil, "", time.Now().UTC(), requestMeta{})
	require.NoError(t, err)
	require.NotEmpty(t, response.RedirectURL)

	var interactionSession InteractionSession
	require.NoError(t, db.First(&interactionSession, "id = ?", interactionID).Error)
	require.NotNil(t, interactionSession.SessionID)
	require.Equal(t, "test-session", *interactionSession.SessionID)
}

func TestAuthorizationServiceCompleteInteractionSwitchesUserAndResetsRequirements(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID        = "test-user"
		otherUserID   = "other-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.User{
		ID:       userID,
		Username: "test-user",
	}).Error)
	require.NoError(t, db.Create(&model.User{
		ID:       otherUserID,
		Username: "other-user",
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:                       interactionID,
		Scopes:                   datatype.StringList{"openid"},
		ClientID:                 clientID,
		SessionID:                new("first-session"),
		AccountSelectionRequired: true,
		RequestedAt:              datatype.DateTime(time.Now().UTC()),
		Parameters: map[string]string{
			"prompt": "select_account",
		},
	}).Error)

	response, err := service.completeInteractionStep(t.Context(), interactionID, otherUserID, "test-session", interactionStepSelectAccount, nil, "", time.Now().UTC(), requestMeta{})
	require.NoError(t, err)
	require.Empty(t, response.RedirectURL)
	require.NotNil(t, response.Interaction)
	require.Equal(t, interactionStepConsent, response.Interaction.CurrentStep)

	var interactionSession InteractionSession
	require.NoError(t, db.First(&interactionSession, "id = ?", interactionID).Error)
	require.NotNil(t, interactionSession.SessionID)
	require.Equal(t, "test-session", *interactionSession.SessionID)
	require.False(t, interactionSession.AccountSelectionRequired)
	require.True(t, interactionSession.ConsentRequired)
}

// TestAuthorizationServiceConsentStepDoesNotCountForAnotherUser guards that a consent answered on the page of one account is not recorded for another account that has signed in since
// That account is handed the interaction instead and has to give consent itself
func TestAuthorizationServiceConsentStepDoesNotCountForAnotherUser(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	auditLogger := &fakeAuditLogger{}
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, auditLogger, nil)

	const (
		shownUserID    = "shown-user"
		signedInUserID = "signed-in-user"
		clientID       = "test-client"
		interactionID  = "test-interaction"
	)

	require.NoError(t, db.Create(&model.User{ID: shownUserID, Username: "shown"}).Error)
	require.NoError(t, db.Create(&model.User{ID: signedInUserID, Username: "signed-in"}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:              interactionID,
		Scopes:          datatype.StringList{"openid", "profile"},
		ClientID:        clientID,
		SessionID:       new("shown-session"),
		ConsentRequired: true,
		RequestedAt:     datatype.DateTime(time.Now().UTC()),
		Parameters:      map[string]string{"scope": "openid profile"},
	}).Error)

	response, err := service.completeInteractionStep(t.Context(), interactionID, signedInUserID, "test-session", interactionStepConsent, []string{"openid", "profile"}, "", time.Now().UTC(), requestMeta{})
	require.NoError(t, err)
	require.Empty(t, response.RedirectURL)
	require.NotNil(t, response.Interaction)
	require.Equal(t, interactionStepConsent, response.Interaction.CurrentStep)
	require.Empty(t, auditLogger.events)

	var count int64
	require.NoError(t, db.Model(&model.UserAuthorizedClient{}).Count(&count).Error)
	require.Zero(t, count)

	var interactionSession InteractionSession
	require.NoError(t, db.First(&interactionSession, "id = ?", interactionID).Error)
	require.NotNil(t, interactionSession.SessionID)
	require.Equal(t, "test-session", *interactionSession.SessionID)
	require.True(t, interactionSession.ConsentRequired)
}

// TestAuthorizationServiceSelectAccountRecomputesConsentForSelectedUser ensures consent is
// evaluated for the FINAL selected user. When an already-consented user starts
// prompt=select_account and a different, not-yet-consented user is selected, consent must
// still be required for that user rather than being inherited from the initiator.
func TestAuthorizationServiceSelectAccountRecomputesConsentForSelectedUser(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		initiatorID = "initiator-user"
		switchedID  = "switched-user"
		clientID    = "test-client"
	)

	require.NoError(t, db.Create(&model.User{ID: initiatorID, Username: "initiator"}).Error)
	require.NoError(t, db.Create(&model.User{ID: switchedID, Username: "switched"}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)

	// The initiator has previously consented to the client; the switched-to user has not.
	require.NoError(t, db.Create(&model.UserAuthorizedClient{
		UserID:   initiatorID,
		ClientID: clientID,
		Scope:    datatype.StringList{"openid"},
	}).Error)

	authorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             initiatorID,
		authenticationTime: time.Now().UTC(),
		requester:          newTestAuthorizeRequester("select-account-request", clientID, "select_account"),
		requestParams:      map[string]string{"prompt": "select_account"},
	})
	require.NoError(t, err)
	require.True(t, authorization.RequiresInteraction)

	response, err := service.completeInteractionStep(t.Context(), authorization.InteractionID, switchedID, "test-session", interactionStepSelectAccount, nil, "", time.Now().UTC(), requestMeta{})
	require.NoError(t, err)

	// The flow must not be granted yet: consent is still pending for the switched-to user.
	require.Empty(t, response.RedirectURL)
	require.NotNil(t, response.Interaction)
	require.Equal(t, interactionStepConsent, response.Interaction.CurrentStep)

	// No authorization record may have been silently created for the switched-to user.
	var count int64
	require.NoError(t, db.Model(&model.UserAuthorizedClient{}).
		Where("user_id = ? AND client_id = ?", switchedID, clientID).
		Count(&count).Error)
	require.Zero(t, count)
}

func TestAuthorizationServiceInteractionRejectsUserOutsideAllowedGroups(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	auditLogger := &fakeAuditLogger{}
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, auditLogger, nil)

	const (
		userID   = "outsider-user"
		clientID = "restricted-client"
	)

	require.NoError(t, db.Create(&model.User{ID: userID, Username: "outsider"}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:                clientID,
		Name:              "Restricted Client",
		IsGroupRestricted: true,
		AllowedUserGroups: []model.UserGroup{{ID: "allowed-group", Name: "allowed", FriendlyName: "Allowed"}},
	}).Error)

	authorization, err := service.authorize(t.Context(), authorizeInput{
		requester: newTestAuthorizeRequester("signed-out-request", clientID, ""),
	})
	require.NoError(t, err)
	require.True(t, authorization.RequiresInteraction)

	for _, step := range []interactionStep{interactionStepAuthenticate, interactionStepConsent} {
		_, err = service.completeInteractionStep(t.Context(), authorization.InteractionID, userID, "test-session", step, nil, "", time.Now().UTC(), requestMeta{})
		require.True(t, apperror.IsCode(err, apperror.CodeOidcAccessDenied), "step %s: %v", step, err)
	}

	var count int64
	require.NoError(t, db.Model(&model.UserAuthorizedClient{}).Where("user_id = ?", userID).Count(&count).Error)
	require.Zero(t, count)
	require.Empty(t, auditLogger.events)
}

// TestAuthorizationServiceOffersAnotherAccountToRefusedUser guards that a signed-in user outside the allowed groups gets an interaction that another account can continue
func TestAuthorizationServiceOffersAnotherAccountToRefusedUser(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		outsiderID = "outsider-user"
		memberID   = "member-user"
	)

	allowedGroup := model.UserGroup{ID: "allowed-group", Name: "allowed", FriendlyName: "Allowed"}
	client := model.Client{ID: "restricted-client", Name: "Restricted Client", IsGroupRestricted: true, AllowedUserGroups: []model.UserGroup{allowedGroup}}
	require.NoError(t, db.Create(&client).Error)
	require.NoError(t, db.Create(&model.User{ID: outsiderID, Username: "outsider"}).Error)
	require.NoError(t, db.Create(&model.User{ID: memberID, Username: "member", UserGroups: []model.UserGroup{allowedGroup}}).Error)

	authorizeAsOutsider := func(prompt string) (authorizationResult, error) {
		requester := newTestAuthorizeRequester("request-"+prompt, client.ID, prompt)
		requester.(*fosite.AuthorizeRequest).Client = Client{Client: client}
		return service.authorize(t.Context(), authorizeInput{
			userID:             outsiderID,
			sessionID:          "outsider-session",
			authenticationTime: time.Now().UTC(),
			requester:          requester,
		})
	}

	// A request that forbids any interaction is still refused right away
	_, err := authorizeAsOutsider("none")
	require.ErrorIs(t, err, fosite.ErrAccessDenied)

	authorization, err := authorizeAsOutsider("")
	require.NoError(t, err)
	require.True(t, authorization.RequiresInteraction)

	_, err = service.completeInteractionStep(t.Context(), authorization.InteractionID, outsiderID, "outsider-session", interactionStepAuthenticate, nil, "", time.Now().UTC(), requestMeta{})
	require.True(t, apperror.IsCode(err, apperror.CodeOidcAccessDenied), "%v", err)

	response, err := service.completeInteractionStep(t.Context(), authorization.InteractionID, memberID, "member-session", interactionStepAuthenticate, nil, "", time.Now().UTC(), requestMeta{})
	require.NoError(t, err)
	require.NotNil(t, response.Interaction)
	require.Equal(t, interactionStepConsent, response.Interaction.CurrentStep)
}

func TestValidateClientPKCERequirement(t *testing.T) {
	pkceClient := Client{ID: "c", PkceEnabled: true}
	plainClient := Client{ID: "c"}

	withChallenge := newTestAuthorizeRequesterWithForm("with-challenge", "c", url.Values{"code_challenge": {"abc123"}})
	withoutChallenge := newTestAuthorizeRequesterWithForm("without-challenge", "c", url.Values{})

	require.NoError(t, validateClientPKCERequirement(plainClient, withoutChallenge))
	require.NoError(t, validateClientPKCERequirement(pkceClient, withChallenge))

	err := validateClientPKCERequirement(pkceClient, withoutChallenge)
	require.ErrorIs(t, err, fosite.ErrInvalidRequest)
}

// TestAuthorizationServiceAuthorizeEnforcesPerClientPKCE proves the per-client PkceEnabled
// flag is honored for confidential clients (fosite only enforces PKCE for public clients).
func TestAuthorizationServiceAuthorizeEnforcesPerClientPKCE(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID   = "test-user"
		clientID = "pkce-client"
	)
	require.NoError(t, db.Create(&model.User{ID: userID, Username: "test-user"}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "PKCE Client", PkceEnabled: true}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID, Scope: datatype.StringList{"openid"}}).Error)

	pkceClient := Client{ID: clientID, Name: "PKCE Client", PkceEnabled: true}

	// Without a code_challenge the request is rejected before any interaction.
	missing := newTestAuthorizeRequesterWithForm("authz-no-pkce", clientID, url.Values{})
	missing.(*fosite.AuthorizeRequest).Client = pkceClient
	_, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: time.Now().UTC(),
		requester:          missing,
	})
	require.ErrorIs(t, err, fosite.ErrInvalidRequest)

	// With a code_challenge the PKCE gate passes and the (already-consented) request is granted.
	withChallenge := newTestAuthorizeRequesterWithForm("authz-pkce", clientID, url.Values{"code_challenge": {"abc123"}})
	withChallenge.(*fosite.AuthorizeRequest).Client = pkceClient
	result, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: time.Now().UTC(),
		requester:          withChallenge,
	})
	require.NoError(t, err)
	require.False(t, result.RequiresInteraction)
}

func TestAuthorizationServiceAuthorizePARRequiredClient(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID        = "test-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.User{
		ID: userID,
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:                                  clientID,
		Name:                                "Test Client",
		RequiresPushedAuthorizationRequests: true,
	}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{
		UserID:   userID,
		ClientID: clientID,
		Scope:    datatype.StringList{"openid"},
	}).Error)

	authorize := func(interactionID string, hasPushedAuthorizationRequest bool) (authorizationResult, error) {
		requester := newTestAuthorizeRequester("par-request", clientID, "")
		requester.(*fosite.AuthorizeRequest).Client = Client{
			ID:                                  clientID,
			Name:                                "Test Client",
			RequiresPushedAuthorizationRequests: true,
		}
		return service.authorize(t.Context(), authorizeInput{
			userID:                        userID,
			authenticationTime:            time.Now().UTC(),
			requester:                     requester,
			hasPushedAuthorizationRequest: hasPushedAuthorizationRequest,
			interactionID:                 interactionID,
		})
	}

	// Without a pushed authorization request the client must be rejected
	_, err := authorize("", false)
	require.True(t, apperror.IsCode(err, apperror.CodeOidcPARRequired))

	// Re-entry after a completed interaction carries no request_uri, but the bound
	// interaction session proves the original request was PAR-validated
	require.NoError(t, db.Create(&InteractionSession{
		ID:          interactionID,
		Scopes:      datatype.StringList{"openid"},
		ClientID:    clientID,
		RequestedAt: datatype.DateTime(time.Now().UTC()),
		Parameters:  map[string]string{},
	}).Error)

	authorization, err := authorize(interactionID, false)
	require.NoError(t, err)
	require.False(t, authorization.RequiresInteraction)

	// An unknown interaction ID must not satisfy the PAR requirement
	_, err = authorize("nonexistent", false)
	require.ErrorIs(t, err, fosite.ErrInvalidRequest)
}

func TestAuthorizationServiceInteractionRequestQuery(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		clientID      = "test-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:          interactionID,
		Scopes:      datatype.StringList{"openid"},
		ClientID:    clientID,
		RequestedAt: datatype.DateTime(time.Now().UTC()),
		Parameters: map[string]string{
			"client_id":     clientID,
			"response_type": "code",
			"scope":         "openid",
			"redirect_uri":  "https://client.example/callback",
			"state":         "test-state",
		},
	}).Error)

	query, err := service.interactionRequestQuery(t.Context(), interactionID)
	require.NoError(t, err)
	require.Equal(t, clientID, query.Get("client_id"))
	require.Equal(t, "code", query.Get("response_type"))
	require.Equal(t, "openid", query.Get("scope"))
	require.Equal(t, "https://client.example/callback", query.Get("redirect_uri"))
	require.Equal(t, "test-state", query.Get("state"))
	require.Equal(t, interactionID, query.Get("interaction"))

	_, err = service.interactionRequestQuery(t.Context(), "nonexistent")
	require.ErrorIs(t, err, fosite.ErrInvalidRequest)
}

func TestAuthorizationServiceAuthorizeUsesLoginAuthenticationTime(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID   = "test-user"
		clientID = "test-client"
	)
	loginTime := time.Now().Add(-10 * time.Minute).UTC().Truncate(time.Second)

	require.NoError(t, db.Create(&model.User{
		ID: userID,
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{
		UserID:   userID,
		ClientID: clientID,
		Scope:    datatype.StringList{"openid"},
	}).Error)

	firstAuthorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: loginTime,
		requester:          newTestAuthorizeRequester("first-request", clientID, ""),
	})
	require.NoError(t, err)
	require.False(t, firstAuthorization.RequiresInteraction)
	require.Equal(t, loginTime, firstAuthorization.Session.IDTokenClaims().AuthTime)

	secondAuthorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: loginTime,
		requester:          newTestAuthorizeRequester("second-request", clientID, "none"),
	})
	require.NoError(t, err)
	require.False(t, secondAuthorization.RequiresInteraction)
	require.Equal(t, loginTime, secondAuthorization.Session.IDTokenClaims().AuthTime)
}

func TestAuthorizationServiceAuthorizeRequiresReauthenticationWhenMaxAgeExceeded(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID   = "test-user"
		clientID = "test-client"
	)
	loginTime := time.Now().Add(-2 * time.Minute).UTC()

	require.NoError(t, db.Create(&model.User{
		ID: userID,
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{
		UserID:   userID,
		ClientID: clientID,
		Scope:    datatype.StringList{"openid"},
	}).Error)

	authorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: loginTime,
		requester:          newTestAuthorizeRequesterWithForm("max-age-request", clientID, url.Values{"max_age": {"1"}}),
		requestParams:      map[string]string{"max_age": "1"},
	})
	require.NoError(t, err)
	require.True(t, authorization.RequiresInteraction)

	interaction, err := service.getInteractionSession(t.Context(), authorization.InteractionID, userID)
	require.NoError(t, err)
	require.Equal(t, interactionStepReauthenticate, interaction.CurrentStep)
}

func TestAuthorizationServiceAuthorizeUsesCompletedReauthenticationTime(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID        = "test-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
	)
	loginTime := time.Now().Add(-2 * time.Minute).UTC()
	reauthenticatedAt := time.Now().Add(-1 * time.Second).UTC().Truncate(time.Second)

	require.NoError(t, db.Create(&model.User{
		ID: userID,
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{
		UserID:   userID,
		ClientID: clientID,
		Scope:    datatype.StringList{"openid"},
	}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:                       interactionID,
		Scopes:                   datatype.StringList{"openid"},
		ClientID:                 clientID,
		ReauthenticationRequired: false,
		ReauthenticatedAt:        new(datatype.DateTime(reauthenticatedAt)),
		Parameters: map[string]string{
			"max_age": "1",
		},
	}).Error)

	authorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: loginTime,
		requester:          newTestAuthorizeRequesterWithForm("final-request", clientID, url.Values{"max_age": {"1"}}),
		interactionID:      interactionID,
		requestParams:      map[string]string{"max_age": "1"},
	})
	require.NoError(t, err)
	require.False(t, authorization.RequiresInteraction)
	require.Equal(t, reauthenticatedAt, authorization.Session.IDTokenClaims().AuthTime)
}

func TestAuthorizationServiceAuthorizeChecksMaxAgeOfResumedInteractions(t *testing.T) {
	const userID, clientID, interactionID = "test-user", "test-client", "test-interaction"

	for name, test := range map[string]struct {
		sinceLogin           time.Duration
		sinceReauthenticated time.Duration
		requiresInteraction  bool
	}{
		"passkey step expired":             {sinceLogin: time.Hour, sinceReauthenticated: 30 * time.Minute, requiresInteraction: true},
		"passkey step within grace period": {sinceLogin: time.Hour, sinceReauthenticated: time.Minute},
		"sign-in expired":                  {sinceLogin: 30 * time.Minute, requiresInteraction: true},
		"signed in during the interaction": {sinceLogin: time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			db := testutils.NewDatabaseForTest(t)
			require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
			service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)
			require.NoError(t, db.Create(&model.User{ID: userID}).Error)
			require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)
			require.NoError(t, db.Create(&model.UserAuthorizedClient{UserID: userID, ClientID: clientID, Scope: datatype.StringList{"openid"}}).Error)
			interaction := InteractionSession{ID: interactionID, ClientID: clientID, Scopes: datatype.StringList{"openid"}, Parameters: map[string]string{"max_age": "0"}}
			if test.sinceReauthenticated > 0 {
				interaction.ReauthenticatedAt = new(datatype.DateTime(time.Now().Add(-test.sinceReauthenticated)))
			}
			require.NoError(t, db.Create(&interaction).Error)

			authorization, err := service.authorize(t.Context(), authorizeInput{
				userID:             userID,
				authenticationTime: time.Now().Add(-test.sinceLogin),
				requester:          newTestAuthorizeRequesterWithForm("final-request", clientID, url.Values{"max_age": {"0"}}),
				interactionID:      interactionID,
				requestParams:      map[string]string{"max_age": "0"},
			})
			require.NoError(t, err)
			require.Equal(t, test.requiresInteraction, authorization.RequiresInteraction)

			if test.requiresInteraction {
				var stored InteractionSession
				require.NoError(t, db.First(&stored, "id = ?", interactionID).Error)
				require.True(t, stored.ReauthenticationRequired)
			}
		})
	}
}

func TestAuthorizationServiceAuthorizeUsesOriginalInteractionRequestTime(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID        = "test-user"
		clientID      = "test-client"
		interactionID = "test-interaction"
	)
	originalRequestedAt := time.Now().Add(-10 * time.Second).UTC().Truncate(time.Second)
	reauthenticatedAt := originalRequestedAt.Add(5 * time.Second)
	continuationRequestedAt := reauthenticatedAt.Add(5 * time.Second)

	require.NoError(t, db.Create(&model.User{
		ID: userID,
	}).Error)
	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)
	require.NoError(t, db.Create(&model.UserAuthorizedClient{
		UserID:   userID,
		ClientID: clientID,
		Scope:    datatype.StringList{"openid"},
	}).Error)
	require.NoError(t, db.Create(&InteractionSession{
		ID:                       interactionID,
		Scopes:                   datatype.StringList{"openid"},
		ClientID:                 clientID,
		ReauthenticationRequired: false,
		RequestedAt:              datatype.DateTime(originalRequestedAt),
		ReauthenticatedAt:        new(datatype.DateTime(reauthenticatedAt)),
		Parameters: map[string]string{
			"prompt": "login",
		},
	}).Error)

	requester := newTestAuthorizeRequesterWithForm(
		"final-request",
		clientID,
		url.Values{"prompt": {"login"}},
	)
	requester.(*fosite.AuthorizeRequest).RequestedAt = continuationRequestedAt

	authorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: originalRequestedAt.Add(-time.Minute),
		requester:          requester,
		interactionID:      interactionID,
		requestParams:      map[string]string{"prompt": "login"},
	})
	require.NoError(t, err)
	require.False(t, authorization.RequiresInteraction)
	require.Equal(t, originalRequestedAt, authorization.Session.IDTokenClaims().RequestedAt)
	require.Equal(t, reauthenticatedAt, authorization.Session.IDTokenClaims().AuthTime)
	require.False(t, authorization.Session.IDTokenClaims().AuthTime.Before(authorization.Session.IDTokenClaims().RequestedAt))
}

func TestInteractionSessionServiceSavePersistsParameters(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newInteractionSessionService(db)

	const (
		clientID      = "test-client"
		interactionID = "test-interaction"
	)

	require.NoError(t, db.Create(&model.Client{
		ID:   clientID,
		Name: "Test Client",
	}).Error)

	interactionSession, err := service.create(t.Context(), InteractionSession{
		ID:                       interactionID,
		Scopes:                   datatype.StringList{"openid"},
		ClientID:                 clientID,
		ReauthenticationRequired: true,
		RequestedAt:              datatype.DateTime(time.Now().UTC()),
		Parameters: map[string]string{
			"max_age": "1",
		},
	})
	require.NoError(t, err)

	reauthenticatedAt := datatype.DateTime(time.Now().UTC().Truncate(time.Second))
	interactionSession.ReauthenticationRequired = false
	interactionSession.ReauthenticatedAt = &reauthenticatedAt
	require.NoError(t, service.update(t.Context(), interactionSession))

	storedInteractionSession, err := service.get(t.Context(), interactionID)
	require.NoError(t, err)
	require.False(t, storedInteractionSession.ReauthenticationRequired)
	require.Equal(t, "1", storedInteractionSession.Parameters["max_age"])
	require.NotNil(t, storedInteractionSession.ReauthenticatedAt)
	require.Equal(t, reauthenticatedAt.UTC(), storedInteractionSession.ReauthenticatedAt.UTC())
}

func newTestAuthorizeRequester(requestID, clientID, prompt string) fosite.AuthorizeRequester {
	form := url.Values{}
	if prompt != "" {
		form.Set("prompt", prompt)
	}
	return newTestAuthorizeRequesterWithForm(requestID, clientID, form)
}

func newTestAuthorizeRequesterWithForm(requestID, clientID string, form url.Values) fosite.AuthorizeRequester {
	requester := fosite.NewAuthorizeRequest()
	requester.ID = requestID
	requester.RequestedAt = time.Now().UTC()
	requester.Client = Client{
		ID:   clientID,
		Name: "Test Client",
	}
	requester.RequestedScope = fosite.Arguments{"openid"}
	requester.ResponseTypes = fosite.Arguments{"code"}
	requester.RedirectURI = &url.URL{Scheme: "https", Host: "client.example", Path: "/callback"}
	requester.Form = form
	return requester
}

func TestConsentRequired(t *testing.T) {
	tests := []struct {
		name                 string
		hasAlreadyAuthorized bool
		skipConsent          bool
		prompt               string
		want                 bool
	}{
		{"new client without skip requires consent", false, false, "", true},
		{"returning client without skip skips consent", true, false, "", false},
		{"new client with skip skips consent", false, true, "", false},
		{"returning client with skip skips consent", true, true, "", false},
		{"prompt=consent forces consent despite skip", false, true, "consent", true},
		{"prompt=consent forces consent for returning client", true, false, "consent", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := consentRequired(tt.hasAlreadyAuthorized, tt.skipConsent, newPromptValues(tt.prompt))
			require.Equal(t, tt.want, got)
		})
	}
}

func TestSkipsConsent(t *testing.T) {
	builtInAPI := authz.ResourceURI(common.EnvConfig.AppURL)
	standard := model.Client{SkipConsent: true, ClientType: model.ClientTypeStandard}
	metadata := model.Client{SkipConsent: true, ClientType: model.ClientTypeCIMD}

	require.True(t, skipsConsent(standard, builtInAPI))
	require.True(t, skipsConsent(metadata, ""))
	require.True(t, skipsConsent(metadata, "https://photos.example.com"))
	require.False(t, skipsConsent(metadata, builtInAPI))
}

// A client with SkipConsent must be granted without a consent interaction even on the first authorization, while consent is still recorded so the user can later see and revoke the client
func TestAuthorizationServiceSkipConsentGrantsWithoutInteraction(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
	auditLogger := &fakeAuditLogger{}
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, auditLogger, nil)

	const (
		userID   = "test-user"
		clientID = "test-client"
	)
	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client", SkipConsent: true}).Error)

	// No prior UserAuthorizedClient record exists, so a client without skip-consent would require the consent screen here
	requester := newTestAuthorizeRequester("skip-consent-request", clientID, "")
	requester.(*fosite.AuthorizeRequest).Client = Client{ID: clientID, Name: "Test Client", SkipConsent: true}

	authorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: time.Now().UTC(),
		requester:          requester,
		meta:               requestMeta{IPAddress: "203.0.113.1", UserAgent: "test-agent"},
	})
	require.NoError(t, err)
	require.False(t, authorization.RequiresInteraction)
	require.NotNil(t, authorization.Session)

	var count int64
	require.NoError(t, db.Model(&model.UserAuthorizedClient{}).Where("user_id = ? AND client_id = ?", userID, clientID).Count(&count).Error)
	require.Equal(t, int64(1), count)

	require.Equal(t, []auditlogs.Event{auditlogs.EventNewClientAuthorization}, auditLogger.events)
}

// A client with SkipConsent must still show the consent screen when the request explicitly asks for it with prompt=consent
func TestAuthorizationServiceSkipConsentHonorsPromptConsent(t *testing.T) {
	db := testutils.NewDatabaseForTest(t)
	service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

	const (
		userID   = "test-user"
		clientID = "test-client"
	)
	require.NoError(t, db.Create(&model.User{ID: userID}).Error)
	require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client", SkipConsent: true}).Error)

	requester := newTestAuthorizeRequester("skip-consent-prompt-request", clientID, "consent")
	requester.(*fosite.AuthorizeRequest).Client = Client{ID: clientID, Name: "Test Client", SkipConsent: true}

	authorization, err := service.authorize(t.Context(), authorizeInput{
		userID:             userID,
		authenticationTime: time.Now().UTC(),
		requester:          requester,
		meta:               requestMeta{},
	})
	require.NoError(t, err)
	require.True(t, authorization.RequiresInteraction)

	interactionSession, err := newInteractionSessionService(db).get(t.Context(), authorization.InteractionID)
	require.NoError(t, err)
	require.True(t, interactionSession.ConsentRequired)
}

func TestAuthorizationServiceAuthorizeEndsSessionSignedInOnlyForTheRequest(t *testing.T) {
	requestedAt := time.Now().Add(-time.Minute).UTC()

	tests := []struct {
		name               string
		authenticationTime time.Time
		sessionRemembered  bool
		otherBrowser       bool
		endSession         bool
	}{
		{name: "signed in for the request without staying", authenticationTime: requestedAt.Add(30 * time.Second), endSession: true},
		{name: "signed in for the request and stayed", authenticationTime: requestedAt.Add(30 * time.Second), sessionRemembered: true},
		{name: "signed in before the request", authenticationTime: requestedAt.Add(-time.Hour)},
		{name: "opened a request that another browser made", authenticationTime: requestedAt.Add(30 * time.Second), otherBrowser: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := testutils.NewDatabaseForTest(t)
			require.NoError(t, claimmappingpolicy.Bootstrap(t.Context(), db))
			service := newAuthorizationService(db, newInteractionSessionService(db), nil, nil, nil)

			const (
				userID        = "test-user"
				clientID      = "test-client"
				interactionID = "test-interaction"
			)

			require.NoError(t, db.Create(&model.User{ID: userID}).Error)
			require.NoError(t, db.Create(&model.Client{ID: clientID, Name: "Test Client"}).Error)
			require.NoError(t, db.Create(&model.UserAuthorizedClient{
				UserID:   userID,
				ClientID: clientID,
				Scope:    datatype.StringList{"openid"},
			}).Error)
			require.NoError(t, db.Create(&InteractionSession{
				ID:          interactionID,
				Scopes:      datatype.StringList{"openid"},
				ClientID:    clientID,
				RequestedAt: datatype.DateTime(requestedAt),
				Parameters:  map[string]string{},
			}).Error)

			authorization, err := service.authorize(t.Context(), authorizeInput{
				userID:             userID,
				sessionID:          "test-session",
				authenticationTime: tt.authenticationTime,
				sessionRemembered:  tt.sessionRemembered,
				requester:          newTestAuthorizeRequester(interactionID, clientID, ""),
				interactionID:      interactionID,

				interactionStartedInBrowser: !tt.otherBrowser,
			})
			require.NoError(t, err)
			require.False(t, authorization.RequiresInteraction)
			require.Equal(t, tt.endSession, authorization.EndSession)

			// A grant that outlives its session must not carry the session's ID, or the code exchange would be refused
			if tt.endSession {
				require.Empty(t, authorization.Session.SessionID)
			} else {
				require.Equal(t, "test-session", authorization.Session.SessionID)
			}
		})
	}
}
