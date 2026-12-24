package scimsync

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

const (
	mockSCIMEndpoint           = "https://scim.example.test"
	scimListResponseSchema     = "urn:ietf:params:scim:api:messages:2.0:ListResponse"
	scimErrorResponseSchema    = "urn:ietf:params:scim:api:messages:2.0:Error"
	mockSCIMRequestContentType = "application/scim+json"
)

type scimSyncFixture struct {
	db        *gorm.DB
	service   *Service
	transport *mockSCIMTransport
	config    *appconfig.AppConfigModel
	client    model.Client
	provider  ServiceProvider
}

func newSCIMSyncFixture(t *testing.T, restricted bool) *scimSyncFixture {
	t.Helper()

	db := testutils.NewDatabaseForTest(t)
	providerToken := t.Name()
	client := model.Client{
		Base:              model.Base{ID: "client"},
		Name:              "SCIM client",
		IsGroupRestricted: restricted,
	}
	err := db.Create(&client).Error
	require.NoError(t, err)

	provider := ServiceProvider{
		Base:     model.Base{ID: "scim-provider"},
		Endpoint: mockSCIMEndpoint,
		Token:    datatype.EncryptedString(providerToken),
		ClientID: client.ID,
	}
	err = db.Create(&provider).Error
	require.NoError(t, err)

	transport := newMockSCIMTransport(providerToken)
	config := appconfig.NewTestConfig(nil)
	service := newService(db, &http.Client{Transport: transport}, nil, appconfig.StaticResolver{Config: config})

	return &scimSyncFixture{
		db:        db,
		service:   service,
		transport: transport,
		config:    config,
		client:    client,
		provider:  provider,
	}
}

func (f *scimSyncFixture) createUser(t *testing.T, id, username string, email *string, disabled bool) model.User {
	t.Helper()

	user := model.User{
		Base:        model.Base{ID: id},
		Username:    username,
		Email:       email,
		FirstName:   strings.ToUpper(username[:1]) + username[1:],
		LastName:    "Example",
		DisplayName: username + " display",
		Disabled:    disabled,
	}
	err := f.db.Create(&user).Error
	require.NoError(t, err)
	return user
}

func (f *scimSyncFixture) createGroup(t *testing.T, id, name string, users ...model.User) model.UserGroup {
	t.Helper()

	group := model.UserGroup{
		Base:         model.Base{ID: id},
		Name:         name,
		FriendlyName: name + " friendly",
	}
	err := f.db.Create(&group).Error
	require.NoError(t, err)
	if len(users) > 0 {
		err = f.db.Model(&group).Association("Users").Replace(users)
		require.NoError(t, err)
	}
	return group
}

func (f *scimSyncFixture) allowGroups(t *testing.T, groups ...model.UserGroup) {
	t.Helper()
	err := f.db.Model(&f.client).Association("AllowedUserGroups").Replace(groups)
	require.NoError(t, err)
}

func (f *scimSyncFixture) requireLastSynced(t *testing.T, expected bool) {
	t.Helper()

	var provider ServiceProvider
	err := f.db.First(&provider, "id = ?", f.provider.ID).Error
	require.NoError(t, err)
	if expected {
		require.NotNil(t, provider.LastSyncedAt)
	} else {
		require.Nil(t, provider.LastSyncedAt)
	}
}

func TestSyncCreatesCompliantUsersBeforeGroups(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	aliceEmail := "alice@example.com"
	alice := fixture.createUser(t, "user-alice", "alice", &aliceEmail, false)
	bob := fixture.createUser(t, "user-bob", "bob", nil, true)
	group := fixture.createGroup(t, "group-engineering", "engineering", alice, bob)

	require.NoError(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))

	users := fixture.transport.usersSnapshot()
	require.Len(t, users, 2)
	remoteAlice := resourceByExternalID(alice.ID, users)
	require.NotNil(t, remoteAlice)
	assert.Equal(t, "alice", remoteAlice.UserName)
	assert.Equal(t, "Alice", remoteAlice.Name.GivenName)
	assert.Equal(t, "Example", remoteAlice.Name.FamilyName)
	assert.Equal(t, alice.DisplayName, remoteAlice.Display)
	assert.True(t, remoteAlice.Active)
	require.Equal(t, scimEmails{{Value: aliceEmail, Type: "work", Primary: true}}, remoteAlice.Emails)

	remoteBob := resourceByExternalID(bob.ID, users)
	require.NotNil(t, remoteBob)
	assert.False(t, remoteBob.Active)
	assert.Empty(t, remoteBob.Emails)

	groups := fixture.transport.groupsSnapshot()
	require.Len(t, groups, 1)
	remoteGroup := resourceByExternalID(group.ID, groups)
	require.NotNil(t, remoteGroup)
	assert.Equal(t, group.FriendlyName, remoteGroup.Display)
	assert.ElementsMatch(t, []ScimGroupMember{{Value: remoteAlice.ID}, {Value: remoteBob.ID}}, remoteGroup.Members)

	requests := fixture.transport.requestsSnapshot()
	lastUserCreate := lastRequestIndex(requests, http.MethodPost, "/Users")
	firstGroupCreate := firstRequestIndex(requests, http.MethodPost, "/Groups")
	require.NotEqual(t, -1, lastUserCreate)
	require.Greater(t, firstGroupCreate, lastUserCreate)
	fixture.requireLastSynced(t, true)
	fixture.transport.requireCompliant(t)
}

func TestSyncSkipsDisabledClient(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	fixture.createUser(t, "user-alice", "alice", nil, false)
	require.NoError(t, fixture.db.Model(&fixture.client).Update("disabled", true).Error)

	require.NoError(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))

	require.Empty(t, fixture.transport.requestsSnapshot())
	fixture.requireLastSynced(t, false)
}

func TestSyncSkipsGroups(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	alice := fixture.createUser(t, "user-alice", "alice", nil, false)
	fixture.createGroup(t, "group-engineering", "engineering", alice)
	fixture.transport.groups["remote-group"] = ScimGroup{ScimResourceData: ScimResourceData{ID: "remote-group", ExternalID: "group-removed"}}
	require.NoError(t, fixture.db.Model(&fixture.provider).Update("skip_groups", true).Error)

	require.NoError(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))

	// The provider may not know the Groups resource type at all, so even listing them would fail the sync
	require.Len(t, fixture.transport.usersSnapshot(), 1)
	for _, request := range fixture.transport.requestsSnapshot() {
		assert.NotContains(t, request.path, "/Groups")
	}
	fixture.requireLastSynced(t, true)
}

func TestSyncUpdatesExistingUsersAndGroupsWithPUT(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	email := "updated@example.com"
	user := fixture.createUser(t, "user-updated", "updated", &email, false)
	group := fixture.createGroup(t, "group-updated", "updated", user)
	remoteModified := time.Now().Add(-time.Hour)

	fixture.transport.seedUser(ScimUser{
		ScimResourceData: remoteResourceData("remote-user", user.ID, scimUserSchema, "User", remoteModified),
		UserName:         "stale-name",
		Active:           false,
	})
	fixture.transport.seedGroup(ScimGroup{
		ScimResourceData: remoteResourceData("remote-group", group.ID, scimGroupSchema, "Group", remoteModified),
		Display:          "stale-group",
	})

	require.NoError(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))

	remoteUser := fixture.transport.user("remote-user")
	require.NotNil(t, remoteUser)
	assert.Equal(t, user.Username, remoteUser.UserName)
	assert.Equal(t, user.DisplayName, remoteUser.Display)
	assert.True(t, remoteUser.Active)
	require.Equal(t, scimEmails{{Value: email, Type: "work", Primary: true}}, remoteUser.Emails)

	remoteGroup := fixture.transport.group("remote-group")
	require.NotNil(t, remoteGroup)
	assert.Equal(t, group.FriendlyName, remoteGroup.Display)
	require.Equal(t, scimMembers{{Value: remoteUser.ID}}, remoteGroup.Members)

	requests := fixture.transport.requestsSnapshot()
	assert.Equal(t, 1, countRequests(requests, http.MethodPut, "/Users/remote-user"))
	assert.Equal(t, 1, countRequests(requests, http.MethodPut, "/Groups/remote-group"))
	assert.Zero(t, countRequestsWithPrefix(requests, http.MethodPost, "/"))
	fixture.requireLastSynced(t, true)
	fixture.transport.requireCompliant(t)
}

// A disabled account is deactivated at the provider without its profile, so a value the provider refuses can't keep it active there
func TestSyncDeactivatesDisabledUserWithoutSendingItsProfile(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	email := "changed@example.com"
	user := fixture.createUser(t, "user-disabled", "changed-name", &email, true)
	fixture.transport.seedUser(ScimUser{
		ScimResourceData: ScimResourceData{ID: "remote-user", ExternalID: user.ID, Schemas: []string{scimUserSchema}},
		UserName:         "name-at-provider",
		Active:           true,
	})

	require.NoError(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))
	remoteUser := fixture.transport.user("remote-user")
	assert.False(t, remoteUser.Active)
	assert.Equal(t, "name-at-provider", remoteUser.UserName)
	assert.Empty(t, remoteUser.Emails)

	// The provider's copy is up to date now, so the next sync sends nothing
	require.NoError(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))
	assert.Equal(t, 1, countRequests(fixture.transport.requestsSnapshot(), http.MethodPut, "/Users/remote-user"))
}

func TestSyncDoesNotSendUnconfirmedEmails(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	newcomer := fixture.createUser(t, "user-newcomer", "newcomer", new("newcomer@example.com"), false)
	known := fixture.createUser(t, "user-known", "known", new("someone-else@example.com"), false)
	require.NoError(t, fixture.db.Model(&model.User{}).Where("true").Update("email_unconfirmed", true).Error)
	fixture.transport.seedUser(ScimUser{
		ScimResourceData: ScimResourceData{ID: "remote-known", ExternalID: known.ID, Schemas: []string{scimUserSchema}},
		UserName:         "old-name",
		Emails:           []ScimEmail{{Value: "known@example.com", Primary: true}},
		Active:           true,
	})

	require.NoError(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))

	remoteNewcomer := resourceByExternalID(newcomer.ID, fixture.transport.usersSnapshot())
	require.NotNil(t, remoteNewcomer)
	assert.Empty(t, remoteNewcomer.Emails)
	remoteKnown := fixture.transport.user("remote-known")
	assert.Equal(t, "known", remoteKnown.UserName)
	assert.Equal(t, scimEmails{{Value: "known@example.com", Primary: true}}, remoteKnown.Emails)
}

// An account that still has to verify its email can't sign in to the client, so the provider gets no active account for it
func TestSyncHoldsBackUsersWithUnverifiedEmail(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	fixture.config.EmailVerification = appconfig.EmailVerificationRequired
	newcomer := fixture.createUser(t, "user-newcomer", "newcomer", new("newcomer@example.com"), false)
	known := fixture.createUser(t, "user-known", "known", new("unverified@example.com"), false)
	verified := fixture.createUser(t, "user-verified", "verified", new("verified@example.com"), false)
	require.NoError(t, fixture.db.Model(&verified).Update("email_verified", true).Error)
	group := fixture.createGroup(t, "group-all", "all", newcomer, known, verified)
	fixture.transport.seedUser(ScimUser{
		ScimResourceData: ScimResourceData{ID: "remote-known", ExternalID: known.ID, Schemas: []string{scimUserSchema}},
		UserName:         "known",
		Emails:           []ScimEmail{{Value: "old@example.com", Primary: true}},
		Active:           true,
	})

	require.NoError(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))

	remote := map[string]ScimUser{}
	for _, user := range fixture.transport.usersSnapshot() {
		remote[user.ExternalID] = user
	}

	// The account the provider doesn't know is not created, and the one it knows is deactivated with the address it had
	assert.NotContains(t, remote, newcomer.ID)
	assert.False(t, remote[known.ID].Active)
	assert.Equal(t, scimEmails{{Value: "old@example.com", Primary: true}}, remote[known.ID].Emails)
	assert.True(t, remote[verified.ID].Active)

	// Only accounts the provider has are members of the group
	for _, remoteGroup := range fixture.transport.groupsSnapshot() {
		assert.Equal(t, group.ID, remoteGroup.ExternalID)
		assert.ElementsMatch(t, []ScimGroupMember{{Value: remote[known.ID].ID}, {Value: remote[verified.ID].ID}}, remoteGroup.Members)
	}
}

func TestSyncRestrictedClientDeletesDisallowedResources(t *testing.T) {
	fixture := newSCIMSyncFixture(t, true)
	allowedUser := fixture.createUser(t, "user-allowed", "allowed", nil, false)
	deniedUser := fixture.createUser(t, "user-denied", "denied", nil, false)
	allowedGroup := fixture.createGroup(t, "group-allowed", "allowed", allowedUser)
	deniedGroup := fixture.createGroup(t, "group-denied", "denied", deniedUser)
	fixture.allowGroups(t, allowedGroup)
	remoteModified := time.Now().Add(time.Hour)

	fixture.transport.seedUser(ScimUser{
		ScimResourceData: remoteResourceData("remote-allowed-user", allowedUser.ID, scimUserSchema, "User", remoteModified),
		UserName:         allowedUser.Username,
		Active:           true,
	})
	fixture.transport.seedUser(ScimUser{
		ScimResourceData: remoteResourceData("remote-denied-user", deniedUser.ID, scimUserSchema, "User", remoteModified),
		UserName:         deniedUser.Username,
		Active:           true,
	})
	fixture.transport.seedGroup(ScimGroup{
		ScimResourceData: remoteResourceData("remote-allowed-group", allowedGroup.ID, scimGroupSchema, "Group", remoteModified),
		Display:          allowedGroup.FriendlyName,
		Members:          []ScimGroupMember{{Value: "remote-allowed-user"}},
	})
	fixture.transport.seedGroup(ScimGroup{
		ScimResourceData: remoteResourceData("remote-denied-group", deniedGroup.ID, scimGroupSchema, "Group", remoteModified),
		Display:          deniedGroup.FriendlyName,
		Members:          []ScimGroupMember{{Value: "remote-denied-user"}},
	})

	require.NoError(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))

	assert.NotNil(t, fixture.transport.user("remote-allowed-user"))
	assert.Nil(t, fixture.transport.user("remote-denied-user"))
	assert.NotNil(t, fixture.transport.group("remote-allowed-group"))
	assert.Nil(t, fixture.transport.group("remote-denied-group"))
	requests := fixture.transport.requestsSnapshot()
	assert.Equal(t, 1, countRequests(requests, http.MethodDelete, "/Users/remote-denied-user"))
	assert.Equal(t, 1, countRequests(requests, http.MethodDelete, "/Groups/remote-denied-group"))
	fixture.requireLastSynced(t, true)
	fixture.transport.requireCompliant(t)
}

func TestSyncSkipsUpToDateResourcesAndPaginates(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	aliceEmail := "alice@example.com"
	alice := fixture.createUser(t, "user-alice", "alice", &aliceEmail, false)
	bob := fixture.createUser(t, "user-bob", "bob", nil, false)
	group := fixture.createGroup(t, "group-team", "team", alice, bob)
	remoteModified := time.Now().Add(time.Hour)
	fixture.transport.pageSize = 1

	fixture.transport.seedUser(ScimUser{
		ScimResourceData: remoteResourceData("remote-alice", alice.ID, scimUserSchema, "User", remoteModified),
		UserName:         alice.Username,
		Name:             &ScimName{GivenName: alice.FirstName, FamilyName: alice.LastName},
		Display:          alice.DisplayName,
		Active:           true,
		// A provider may store the address under another type than the one it was sent with
		Emails: []ScimEmail{{Value: aliceEmail, Type: "other", Primary: true}},
	})
	fixture.transport.seedUser(ScimUser{
		ScimResourceData: remoteResourceData("remote-bob", bob.ID, scimUserSchema, "User", remoteModified),
		UserName:         bob.Username,
		Name:             &ScimName{GivenName: bob.FirstName, FamilyName: bob.LastName},
		Display:          bob.DisplayName,
		Active:           true,
	})
	fixture.transport.seedGroup(ScimGroup{
		ScimResourceData: remoteResourceData("remote-group", group.ID, scimGroupSchema, "Group", remoteModified),
		Display:          group.FriendlyName,
		Members:          []ScimGroupMember{{Value: "remote-bob"}, {Value: "remote-alice"}},
	})

	require.NoError(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))

	requests := fixture.transport.requestsSnapshot()
	assert.Equal(t, []string{"1", "2"}, queryValues(requests, http.MethodGet, "/Users", "startIndex"))
	assert.Equal(t, []string{"1000", "1000"}, queryValues(requests, http.MethodGet, "/Users", "count"))
	assert.Zero(t, countMutationRequests(requests))
	fixture.requireLastSynced(t, true)
	fixture.transport.requireCompliant(t)
}

// meta.lastModified also moves when a resource is changed at the provider, so a newer one must not keep the local state from being pushed
func TestSyncUpdatesOutdatedResourcesNewerThanTheLocalSnapshot(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	user := fixture.createUser(t, "user-disabled", "disabled", nil, true)
	group := fixture.createGroup(t, "group-emptied", "emptied")
	remoteModified := time.Now().Add(time.Hour)

	fixture.transport.seedUser(ScimUser{
		ScimResourceData: remoteResourceData("remote-user", user.ID, scimUserSchema, "User", remoteModified),
		UserName:         user.Username,
		Name:             &ScimName{GivenName: user.FirstName, FamilyName: user.LastName},
		Display:          user.DisplayName,
		Active:           true,
	})
	fixture.transport.seedGroup(ScimGroup{
		ScimResourceData: remoteResourceData("remote-group", group.ID, scimGroupSchema, "Group", remoteModified),
		Display:          group.FriendlyName,
		Members:          []ScimGroupMember{{Value: "remote-user"}},
	})

	require.NoError(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))

	remoteUser := fixture.transport.user("remote-user")
	require.NotNil(t, remoteUser)
	assert.False(t, remoteUser.Active)

	remoteGroup := fixture.transport.group("remote-group")
	require.NotNil(t, remoteGroup)
	assert.Empty(t, remoteGroup.Members)

	requests := fixture.transport.requestsSnapshot()
	assert.Equal(t, 1, countRequests(requests, http.MethodPut, "/Users/remote-user"))
	assert.Equal(t, 1, countRequests(requests, http.MethodPut, "/Groups/remote-group"))
	fixture.requireLastSynced(t, true)
	fixture.transport.requireCompliant(t)
}

func TestSyncContinuesAfterResourceFailureAndDoesNotMarkCompletion(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	fixture.createUser(t, "user-success", "success", nil, false)
	fixture.createUser(t, "user-failure", "failure", nil, false)
	fixture.transport.failCreates["user-failure"] = http.StatusInternalServerError

	err := fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID)
	require.Error(t, err)
	require.ErrorContains(t, err, "status 500")

	users := fixture.transport.usersSnapshot()
	assert.NotNil(t, resourceByExternalID("user-success", users))
	assert.Nil(t, resourceByExternalID("user-failure", users))
	fixture.requireLastSynced(t, false)
	fixture.transport.requireCompliant(t)
}

func TestSyncRetriesRateLimitedSCIMRequests(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	fixture.transport.rateLimits[http.MethodGet+" /Users"] = 2

	require.NoError(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))

	requests := fixture.transport.requestsSnapshot()
	assert.Equal(t, 3, countRequests(requests, http.MethodGet, "/Users"))
	fixture.requireLastSynced(t, true)
	fixture.transport.requireCompliant(t)
}

func TestSyncDoesNotWaitOutALongRetryAfter(t *testing.T) {
	for _, retryAfter := range []string{"86400", time.Now().Add(24 * time.Hour).UTC().Format(http.TimeFormat)} {
		fixture := newSCIMSyncFixture(t, false)
		fixture.transport.rateLimits[http.MethodGet+" /Users"] = 1
		fixture.transport.retryAfter = retryAfter

		require.Error(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))
		assert.Equal(t, 1, countRequests(fixture.transport.requestsSnapshot(), http.MethodGet, "/Users"))
	}
}

func TestSCIMRequestLogsRedactEndpointCredentials(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	fixture := newSCIMSyncFixture(t, false)
	fixture.provider.Endpoint = "https://admin:endpoint-password@scim.example.test"
	fixture.transport.rateLimits[http.MethodGet+" /Users"] = 1

	// The request, its rate-limited retry and the unexpected status all log the URL
	resp, err := fixture.service.scimRequest(t.Context(), fixture.provider, http.MethodGet, "/Users", nil, nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	resp.Body = io.NopCloser(strings.NewReader("text of the provider"))
	err = ensureScimStatus(t.Context(), resp, fixture.provider, http.StatusCreated)
	require.Error(t, err)

	// A sync keeps one error per failed request, so the provider's text only goes to the log
	assert.Contains(t, logs.String(), "text of the provider")
	assert.NotContains(t, err.Error(), "text of the provider")

	assert.Contains(t, logs.String(), "admin:xxxxx@scim.example.test")
	assert.NotContains(t, logs.String(), "endpoint-password")
}

func remoteResourceData(id, externalID, schema, resourceType string, modified time.Time) ScimResourceData {
	return ScimResourceData{
		ID:         id,
		ExternalID: externalID,
		Schemas:    []string{schema},
		Meta: &ScimResourceMeta{
			Location:     mockSCIMEndpoint + "/" + resourceType + "s/" + id,
			ResourceType: resourceType,
			Created:      modified.Add(-time.Hour),
			LastModified: modified,
			Version:      `W/"seed"`,
		},
	}
}

func resourceByExternalID[T ScimResource](externalID string, resources map[string]T) *T {
	for _, resource := range resources {
		if resource.GetExternalID() == externalID {
			result := resource
			return &result
		}
	}
	return nil
}

type mockSCIMRequest struct {
	method string
	path   string
	query  url.Values
	body   []byte
}

// mockSCIMTransport is a *http.Transport that mocks HTTP server responses to test for compliance with SCIM specs
type mockSCIMTransport struct {
	mu sync.Mutex

	expectedToken string
	pageSize      int
	nextID        int
	users         map[string]ScimUser
	groups        map[string]ScimGroup
	requests      []mockSCIMRequest
	violations    []string
	rateLimits    map[string]int
	retryAfter    string
	failCreates   map[string]int
}

func newMockSCIMTransport(expectedToken string) *mockSCIMTransport {
	return &mockSCIMTransport{
		expectedToken: expectedToken,
		users:         map[string]ScimUser{},
		groups:        map[string]ScimGroup{},
		rateLimits:    map[string]int{},
		retryAfter:    "0",
		failCreates:   map[string]int{},
	}
}

func (m *mockSCIMTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		var err error
		body, err = io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.requests = append(m.requests, mockSCIMRequest{
		method: req.Method,
		path:   req.URL.Path,
		query:  req.URL.Query(),
		body:   slices.Clone(body),
	})

	if violation := m.validateRequest(req, body); violation != "" {
		m.violations = append(m.violations, violation)
		return mockSCIMErrorResponse(req, http.StatusBadRequest, violation), nil
	}

	requestKey := req.Method + " " + req.URL.Path
	if m.rateLimits[requestKey] > 0 {
		m.rateLimits[requestKey]--
		response := mockSCIMErrorResponse(req, http.StatusTooManyRequests, "rate limited")
		response.Header.Set("Retry-After", m.retryAfter)
		return response, nil
	}

	segments := strings.Split(strings.Trim(req.URL.Path, "/"), "/")
	if len(segments) == 0 || segments[0] == "" {
		return mockSCIMErrorResponse(req, http.StatusNotFound, "resource path is empty"), nil
	}

	switch segments[0] {
	case "Users":
		return m.handleUsers(req, segments, body), nil
	case "Groups":
		return m.handleGroups(req, segments, body), nil
	default:
		return mockSCIMErrorResponse(req, http.StatusNotFound, "resource type is unknown"), nil
	}
}

func (m *mockSCIMTransport) validateRequest(req *http.Request, body []byte) string {
	if req.URL.Scheme != "https" || req.URL.Host != "scim.example.test" {
		return "request used unexpected SCIM endpoint " + req.URL.String()
	}
	if req.Header.Get("Accept") != mockSCIMRequestContentType {
		return "request did not accept application/scim+json"
	}
	if req.Header.Get("Authorization") != "Bearer "+m.expectedToken {
		return "request did not use the configured bearer token"
	}
	if len(body) > 0 && req.Header.Get("Content-Type") != mockSCIMRequestContentType {
		return "request body did not use application/scim+json"
	}

	return ""
}

func (m *mockSCIMTransport) handleUsers(req *http.Request, segments []string, body []byte) *http.Response {
	switch req.Method {
	case http.MethodGet:
		if len(segments) != 1 {
			return mockSCIMErrorResponse(req, http.StatusMethodNotAllowed, "individual user reads are unsupported")
		}
		resources := make([]ScimUser, 0, len(m.users))
		for _, user := range m.users {
			resources = append(resources, user)
		}
		sort.Slice(resources, func(i, j int) bool { return resources[i].ID < resources[j].ID })
		return mockSCIMListResponse(req, resources, m.pageSize)

	case http.MethodPost:
		if len(segments) != 1 {
			return mockSCIMErrorResponse(req, http.StatusNotFound, "user collection path is invalid")
		}
		var user ScimUser
		err := json.Unmarshal(body, &user)
		if err != nil {
			return mockSCIMErrorResponse(req, http.StatusBadRequest, "user payload is invalid JSON")
		}
		violation := validateUserPayload(body, user)
		if violation != "" {
			m.violations = append(m.violations, violation)
			return mockSCIMErrorResponse(req, http.StatusBadRequest, violation)
		}
		status := m.failCreates[user.ExternalID]
		if status != 0 {
			return mockSCIMErrorResponse(req, status, "injected user creation failure")
		}
		m.nextID++
		user.ID = fmt.Sprintf("remote-user-%d", m.nextID)
		user.Meta = newMockMeta("User", "/Users/"+user.ID, m.nextID)
		m.users[user.ID] = user
		return mockSCIMJSONResponse(req, http.StatusCreated, user)

	case http.MethodPut:
		if len(segments) != 2 {
			return mockSCIMErrorResponse(req, http.StatusNotFound, "user resource path is invalid")
		}
		_, ok := m.users[segments[1]]
		if !ok {
			return mockSCIMErrorResponse(req, http.StatusNotFound, "user does not exist")
		}
		var user ScimUser
		err := json.Unmarshal(body, &user)
		if err != nil {
			return mockSCIMErrorResponse(req, http.StatusBadRequest, "user payload is invalid JSON")
		}
		violation := validateUserPayload(body, user)
		if violation != "" {
			m.violations = append(m.violations, violation)
			return mockSCIMErrorResponse(req, http.StatusBadRequest, violation)
		}
		m.nextID++
		user.ID = segments[1]
		user.Meta = newMockMeta("User", "/Users/"+user.ID, m.nextID)
		m.users[user.ID] = user
		return mockSCIMJSONResponse(req, http.StatusOK, user)

	case http.MethodDelete:
		if len(segments) != 2 {
			return mockSCIMErrorResponse(req, http.StatusNotFound, "user resource path is invalid")
		}
		_, ok := m.users[segments[1]]
		if !ok {
			return mockSCIMErrorResponse(req, http.StatusNotFound, "user does not exist")
		}
		delete(m.users, segments[1])
		return mockSCIMNoContentResponse(req)

	default:
		return mockSCIMErrorResponse(req, http.StatusMethodNotAllowed, "user method is unsupported")
	}
}

func (m *mockSCIMTransport) handleGroups(req *http.Request, segments []string, body []byte) *http.Response {
	switch req.Method {
	case http.MethodGet:
		if len(segments) != 1 {
			return mockSCIMErrorResponse(req, http.StatusMethodNotAllowed, "individual group reads are unsupported")
		}
		resources := make([]ScimGroup, 0, len(m.groups))
		for _, group := range m.groups {
			resources = append(resources, group)
		}
		sort.Slice(resources, func(i, j int) bool { return resources[i].ID < resources[j].ID })
		return mockSCIMListResponse(req, resources, m.pageSize)

	case http.MethodPost:
		if len(segments) != 1 {
			return mockSCIMErrorResponse(req, http.StatusNotFound, "group collection path is invalid")
		}
		var group ScimGroup
		err := json.Unmarshal(body, &group)
		if err != nil {
			return mockSCIMErrorResponse(req, http.StatusBadRequest, "group payload is invalid JSON")
		}
		violation := m.validateGroupPayload(body, group)
		if violation != "" {
			m.violations = append(m.violations, violation)
			return mockSCIMErrorResponse(req, http.StatusBadRequest, violation)
		}
		status := m.failCreates[group.ExternalID]
		if status != 0 {
			return mockSCIMErrorResponse(req, status, "injected group creation failure")
		}
		m.nextID++
		group.ID = fmt.Sprintf("remote-group-%d", m.nextID)
		group.Meta = newMockMeta("Group", "/Groups/"+group.ID, m.nextID)
		m.groups[group.ID] = group
		return mockSCIMJSONResponse(req, http.StatusCreated, group)

	case http.MethodPut:
		if len(segments) != 2 {
			return mockSCIMErrorResponse(req, http.StatusNotFound, "group resource path is invalid")
		}
		_, ok := m.groups[segments[1]]
		if !ok {
			return mockSCIMErrorResponse(req, http.StatusNotFound, "group does not exist")
		}
		var group ScimGroup
		err := json.Unmarshal(body, &group)
		if err != nil {
			return mockSCIMErrorResponse(req, http.StatusBadRequest, "group payload is invalid JSON")
		}
		violation := m.validateGroupPayload(body, group)
		if violation != "" {
			m.violations = append(m.violations, violation)
			return mockSCIMErrorResponse(req, http.StatusBadRequest, violation)
		}
		m.nextID++
		group.ID = segments[1]
		group.Meta = newMockMeta("Group", "/Groups/"+group.ID, m.nextID)
		m.groups[group.ID] = group
		return mockSCIMJSONResponse(req, http.StatusOK, group)

	case http.MethodDelete:
		if len(segments) != 2 {
			return mockSCIMErrorResponse(req, http.StatusNotFound, "group resource path is invalid")
		}
		_, ok := m.groups[segments[1]]
		if !ok {
			return mockSCIMErrorResponse(req, http.StatusNotFound, "group does not exist")
		}
		delete(m.groups, segments[1])
		return mockSCIMNoContentResponse(req)

	default:
		return mockSCIMErrorResponse(req, http.StatusMethodNotAllowed, "group method is unsupported")
	}
}

func validateUserPayload(body []byte, user ScimUser) string {
	if violation := validateResourcePayload(body, user.ScimResourceData, scimUserSchema); violation != "" {
		return violation
	}
	if user.UserName == "" {
		return "SCIM user payload omitted userName"
	}
	return ""
}

func (m *mockSCIMTransport) validateGroupPayload(body []byte, group ScimGroup) string {
	if violation := validateResourcePayload(body, group.ScimResourceData, scimGroupSchema); violation != "" {
		return violation
	}
	if group.Display == "" {
		return "SCIM group payload omitted displayName"
	}
	for _, member := range group.Members {
		if _, ok := m.users[member.Value]; !ok {
			return fmt.Sprintf("SCIM group referenced unknown user %q", member.Value)
		}
	}
	return ""
}

func validateResourcePayload(body []byte, resource ScimResourceData, expectedSchema string) string {
	if resource.ExternalID == "" {
		return "SCIM resource payload omitted externalId"
	}

	var raw map[string]json.RawMessage
	err := json.Unmarshal(body, &raw)
	if err != nil {
		return "SCIM resource payload is invalid JSON"
	}
	if string(raw["schemas"]) != `["`+expectedSchema+`"]` {
		return fmt.Sprintf("SCIM resource payload omitted schema %q", expectedSchema)
	}
	_, ok := raw["id"]
	if ok {
		return "SCIM write payload included read-only id"
	}
	_, ok = raw["meta"]
	if ok {
		return "SCIM write payload included read-only meta"
	}

	return ""
}

func mockSCIMListResponse[T any](req *http.Request, resources []T, pageSize int) *http.Response {
	startIndex, err := strconv.Atoi(req.URL.Query().Get("startIndex"))
	if err != nil || startIndex < 1 {
		return mockSCIMErrorResponse(req, http.StatusBadRequest, "startIndex must be a one-based integer")
	}
	count, err := strconv.Atoi(req.URL.Query().Get("count"))
	if err != nil || count < 1 {
		return mockSCIMErrorResponse(req, http.StatusBadRequest, "count must be a positive integer")
	}
	if pageSize > 0 && pageSize < count {
		count = pageSize
	}

	start := min(startIndex-1, len(resources))
	end := min(start+count, len(resources))
	page := resources[start:end]
	return mockSCIMJSONResponse(req, http.StatusOK, struct {
		Schemas      []string `json:"schemas"`
		Resources    []T      `json:"Resources"`
		TotalResults int      `json:"totalResults"`
		StartIndex   int      `json:"startIndex"`
		ItemsPerPage int      `json:"itemsPerPage"`
	}{
		Schemas:      []string{scimListResponseSchema},
		Resources:    page,
		TotalResults: len(resources),
		StartIndex:   startIndex,
		ItemsPerPage: len(page),
	})
}

func mockSCIMJSONResponse(req *http.Request, status int, payload any) *http.Response {
	body, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}

	return &http.Response{
		StatusCode:    status,
		Header:        http.Header{"Content-Type": []string{mockSCIMRequestContentType}},
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentLength: int64(len(body)),
		Request:       req,
	}
}

func mockSCIMErrorResponse(req *http.Request, status int, detail string) *http.Response {
	return mockSCIMJSONResponse(req, status, struct {
		Schemas []string `json:"schemas"`
		Status  string   `json:"status"`
		Detail  string   `json:"detail"`
	}{
		Schemas: []string{scimErrorResponseSchema},
		Status:  strconv.Itoa(status),
		Detail:  detail,
	})
}

func mockSCIMNoContentResponse(req *http.Request) *http.Response {
	return &http.Response{
		StatusCode: http.StatusNoContent,
		Header:     make(http.Header),
		Body:       http.NoBody,
		Request:    req,
	}
}

func newMockMeta(resourceType, resourcePath string, version int) *ScimResourceMeta {
	now := time.Now().UTC()
	return &ScimResourceMeta{
		Location:     mockSCIMEndpoint + resourcePath,
		ResourceType: resourceType,
		Created:      now,
		LastModified: now,
		Version:      fmt.Sprintf(`W/"%d"`, version),
	}
}

func (m *mockSCIMTransport) seedUser(user ScimUser) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.users[user.ID] = user
}

func (m *mockSCIMTransport) seedGroup(group ScimGroup) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.groups[group.ID] = group
}

func (m *mockSCIMTransport) user(id string) *ScimUser {
	m.mu.Lock()
	defer m.mu.Unlock()

	user, ok := m.users[id]
	if !ok {
		return nil
	}

	return &user
}

func (m *mockSCIMTransport) group(id string) *ScimGroup {
	m.mu.Lock()
	defer m.mu.Unlock()

	group, ok := m.groups[id]
	if !ok {
		return nil
	}

	return &group
}

func (m *mockSCIMTransport) usersSnapshot() map[string]ScimUser {
	m.mu.Lock()
	defer m.mu.Unlock()
	return cloneMap(m.users)
}

func (m *mockSCIMTransport) groupsSnapshot() map[string]ScimGroup {
	m.mu.Lock()
	defer m.mu.Unlock()
	return cloneMap(m.groups)
}

func (m *mockSCIMTransport) requestsSnapshot() []mockSCIMRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.requests)
}

func (m *mockSCIMTransport) requireCompliant(t *testing.T) {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	require.Empty(t, m.violations)
}

func cloneMap[K comparable, V any](input map[K]V) map[K]V {
	result := make(map[K]V, len(input))
	maps.Copy(result, input)
	return result
}

func firstRequestIndex(requests []mockSCIMRequest, method, path string) int {
	for i, request := range requests {
		if request.method == method && request.path == path {
			return i
		}
	}
	return -1
}

func lastRequestIndex(requests []mockSCIMRequest, method, path string) int {
	for i := len(requests) - 1; i >= 0; i-- {
		if requests[i].method == method && requests[i].path == path {
			return i
		}
	}
	return -1
}

func countRequests(requests []mockSCIMRequest, method, path string) int {
	count := 0
	for _, request := range requests {
		if request.method == method && request.path == path {
			count++
		}
	}
	return count
}

func countRequestsWithPrefix(requests []mockSCIMRequest, method, pathPrefix string) int {
	count := 0
	for _, request := range requests {
		if request.method == method && strings.HasPrefix(request.path, pathPrefix) {
			count++
		}
	}
	return count
}

func countMutationRequests(requests []mockSCIMRequest) int {
	count := 0
	for _, request := range requests {
		if request.method == http.MethodPost || request.method == http.MethodPut || request.method == http.MethodDelete {
			count++
		}
	}
	return count
}

func queryValues(requests []mockSCIMRequest, method, path, key string) []string {
	values := make([]string, 0)
	for _, request := range requests {
		if request.method == method && request.path == path {
			values = append(values, request.query.Get(key))
		}
	}
	return values
}

// A resource ID with a reserved character must reach the provider escaped once, or updates and deletions go to an ID that doesn't exist
func TestSCIMURLEscapesResourceIDOnce(t *testing.T) {
	got, err := scimURL("https://scim.example.test/scim/v2/", "/Users/"+url.PathEscape("o'brien|a/b c"), nil)
	require.NoError(t, err)
	assert.Equal(t, "https://scim.example.test/scim/v2/Users/o%27brien%7Ca%2Fb%20c", got)
}

// A member the provider refuses must not keep a removed member in the group
func TestSyncRemovesGroupMemberDespiteRefusedMember(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	carol := fixture.createUser(t, "user-carol", "carol", nil, false)
	mallory := fixture.createUser(t, "user-mallory", "mallory", nil, false)
	eve := fixture.createUser(t, "user-eve", "eve", nil, false)
	group := fixture.createGroup(t, "group-editors", "editors", carol, eve)
	fixture.transport.failCreates[eve.ID] = http.StatusConflict

	for id, user := range map[string]string{"remote-carol": carol.ID, "remote-mallory": mallory.ID} {
		fixture.transport.seedUser(ScimUser{ScimResourceData: ScimResourceData{ID: id, ExternalID: user, Schemas: []string{scimUserSchema}}, UserName: id, Active: true})
	}
	fixture.transport.seedGroup(ScimGroup{
		ScimResourceData: ScimResourceData{ID: "remote-group", ExternalID: group.ID, Schemas: []string{scimGroupSchema}},
		Display:          group.FriendlyName,
		Members:          []ScimGroupMember{{Value: "remote-carol"}, {Value: "remote-mallory"}},
	})

	err := fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID)
	require.ErrorContains(t, err, "status 409")
	assert.Equal(t, scimMembers{{Value: "remote-carol"}}, fixture.transport.group("remote-group").Members)
	fixture.requireLastSynced(t, false)
}

// stripMembersTransport removes "members" from group list responses, like providers that leave them out of a list
type stripMembersTransport struct {
	inner http.RoundTripper
}

func (s stripMembersTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := s.inner.RoundTrip(req)
	if err != nil || req.Method != http.MethodGet || req.URL.Path != "/Groups" {
		return resp, err
	}
	defer resp.Body.Close()

	var page map[string]any
	err = json.NewDecoder(resp.Body).Decode(&page)
	if err != nil {
		return nil, err
	}
	resources, _ := page["Resources"].([]any)
	for _, resource := range resources {
		delete(resource.(map[string]any), "members")
	}
	body, err := json.Marshal(page)
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return resp, nil
}

// The last member of a group must lose it at the provider too, whether or not the provider's list returns members
func TestSyncClearsEmptiedGroup(t *testing.T) {
	for name, stripMembers := range map[string]bool{"list returns members": false, "list leaves members out": true} {
		t.Run(name, func(t *testing.T) {
			fixture := newSCIMSyncFixture(t, false)
			if stripMembers {
				fixture.service.httpClient = &http.Client{Transport: stripMembersTransport{inner: fixture.transport}}
			}
			user := fixture.createUser(t, "user-mallory", "mallory", nil, false)
			group := fixture.createGroup(t, "group-operators", "operators")
			fixture.transport.seedUser(ScimUser{
				ScimResourceData: ScimResourceData{ID: "remote-user", ExternalID: user.ID, Schemas: []string{scimUserSchema}},
				UserName:         user.Username,
				Name:             &ScimName{GivenName: user.FirstName, FamilyName: user.LastName},
				Display:          user.DisplayName,
				Active:           true,
			})
			fixture.transport.seedGroup(ScimGroup{
				ScimResourceData: ScimResourceData{ID: "remote-group", ExternalID: group.ID, Schemas: []string{scimGroupSchema}},
				Display:          group.FriendlyName,
				Members:          []ScimGroupMember{{Value: "remote-user"}},
			})

			require.NoError(t, fixture.service.SyncServiceProvider(t.Context(), fixture.provider.ID))

			requests := fixture.transport.requestsSnapshot()
			index := lastRequestIndex(requests, http.MethodPut, "/Groups/remote-group")
			require.GreaterOrEqual(t, index, 0)
			assert.Contains(t, string(requests[index].body), `"members":[]`)
			assert.Empty(t, fixture.transport.group("remote-group").Members)
		})
	}
}

type scimTransportFunc func(*http.Request) (*http.Response, error)

func (f scimTransportFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// itemsPerPage is optional, so pages must be advanced by the resources they held
func TestListScimResourcesWithoutItemsPerPage(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	fixture.transport.pageSize = 1
	fixture.transport.seedUser(ScimUser{ScimResourceData: ScimResourceData{ID: "remote-alice"}, UserName: "alice"})
	fixture.transport.seedUser(ScimUser{ScimResourceData: ScimResourceData{ID: "remote-bob"}, UserName: "bob"})
	fixture.service.httpClient = &http.Client{Transport: scimTransportFunc(func(req *http.Request) (*http.Response, error) {
		resp, err := fixture.transport.RoundTrip(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()

		var page map[string]any
		err = json.NewDecoder(resp.Body).Decode(&page)
		if err != nil {
			return nil, err
		}
		delete(page, "itemsPerPage")
		return mockSCIMJSONResponse(req, resp.StatusCode, page), nil
	})}

	users, err := listScimResources[ScimUser](fixture.service, t.Context(), fixture.provider, "/Users")
	require.NoError(t, err)

	userNames := make([]string, 0, len(users.Resources))
	for _, user := range users.Resources {
		userNames = append(userNames, user.UserName)
	}
	assert.ElementsMatch(t, []string{"alice", "bob"}, userNames)
}

// A provider that keeps reporting more results must not page forever or exhaust memory
func TestListScimResourcesStopsAtBodyLimit(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	padding := strings.Repeat("x", 1<<20)
	requests := 0
	fixture.service.httpClient = &http.Client{Transport: scimTransportFunc(func(req *http.Request) (*http.Response, error) {
		requests++
		return mockSCIMJSONResponse(req, http.StatusOK, ScimListResponse[ScimUser]{
			Resources:    []ScimUser{{ScimResourceData: ScimResourceData{ID: "remote-user"}, UserName: "user", Display: padding}},
			TotalResults: 1_000_000_000,
		}), nil
	})}

	_, err := listScimResources[ScimUser](fixture.service, t.Context(), fixture.provider, "/Users")
	require.ErrorContains(t, err, "SCIM listing exceeds")
	assert.LessOrEqual(t, requests, scimBodyLimit>>20+1)
}

// Empty resources cost far more memory than their JSON, so the byte budget alone doesn't bound a listing
func TestListScimResourcesCapsResourceCount(t *testing.T) {
	list := func(t *testing.T, pageSize int) error {
		fixture := newSCIMSyncFixture(t, false)
		fixture.service.httpClient = &http.Client{Transport: scimTransportFunc(func(req *http.Request) (*http.Response, error) {
			return mockSCIMJSONResponse(req, http.StatusOK, ScimListResponse[ScimUser]{
				Resources:    make([]ScimUser, pageSize),
				TotalResults: 1_000_000_000,
			}), nil
		})}
		_, err := listScimResources[ScimUser](fixture.service, t.Context(), fixture.provider, "/Users")
		return err
	}

	t.Run("rejects a page larger than requested", func(t *testing.T) {
		require.ErrorContains(t, list(t, scimPageSize+1), "more than 1000 items")
	})

	t.Run("keeps the first emails of a user with too many", func(t *testing.T) {
		var user ScimUser
		require.NoError(t, json.Unmarshal([]byte(`{"emails":[`+strings.Repeat("{},", maxScimEmails-1)+`{}]}`), &user))
		require.Len(t, user.Emails, maxScimEmails)
		require.NoError(t, json.Unmarshal([]byte(`{"emails":[`+strings.Repeat("{},", maxScimEmails)+`{}]}`), &user))
		require.Len(t, user.Emails, maxScimEmails)
	})

	t.Run("rejects a group with members that have no value", func(t *testing.T) {
		var group ScimGroup
		require.NoError(t, json.Unmarshal([]byte(`{"members":[]}`), &group))
		require.NotNil(t, group.Members)
		require.NoError(t, json.Unmarshal([]byte(`{"members":[{"value":"a"},{"value":"b"}]}`), &group))
		require.Len(t, group.Members, 2)
		require.Error(t, json.Unmarshal([]byte(`{"members":[`+strings.Repeat("{},", 100)+`{}]}`), &group))
	})

	t.Run("rejects a listing with too many resources", func(t *testing.T) {
		require.ErrorContains(t, list(t, scimPageSize), "SCIM listing exceeds 250000 resources")
	})
}

func TestCreateScimUserKeepsOnlyTheIDOfTheResponse(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	respond := func(id string) {
		fixture.service.httpClient = &http.Client{Transport: scimTransportFunc(func(req *http.Request) (*http.Response, error) {
			return mockSCIMJSONResponse(req, http.StatusCreated, ScimUser{
				ScimResourceData: ScimResourceData{ID: id, ExternalID: "other"},
				Emails:           make([]ScimEmail, 1000),
			}), nil
		})}
	}
	payload := ScimUser{ScimResourceData: ScimResourceData{ExternalID: "local-id"}, UserName: "alice"}

	respond("remote-id")
	created, err := fixture.service.createScimUser(t.Context(), fixture.provider, payload)
	require.NoError(t, err)
	assert.Equal(t, &ScimUser{ScimResourceData: ScimResourceData{ID: "remote-id", ExternalID: "local-id"}, UserName: "alice"}, created)

	respond(strings.Repeat("a", maxScimResourceIDLength+1))
	_, err = fixture.service.createScimUser(t.Context(), fixture.provider, payload)
	require.Error(t, err)
}

func TestSyncBoundsTheErrorsOfAFailingProvider(t *testing.T) {
	fixture := newSCIMSyncFixture(t, false)
	fixture.service.httpClient = &http.Client{Transport: scimTransportFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New(strings.Repeat("a", 1<<20))
	})}

	_, err := fixture.service.syncUsers(t.Context(), &appconfig.AppConfigModel{}, fixture.provider, nil, &ScimListResponse[ScimUser]{Resources: make([]ScimUser, 10*maxSyncErrors)})
	require.Error(t, err)
	assert.Equal(t, maxSyncErrors, strings.Count(err.Error(), "aaa\n")+1)
	assert.Less(t, len(err.Error()), 2*maxSyncErrors*1024)
}
