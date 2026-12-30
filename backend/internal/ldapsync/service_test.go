package ldapsync

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-ldap/ldap/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appassets"
	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/apperror"
	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/customclaims"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	"github.com/pocket-id/pocket-id/backend/internal/usergroups"
	"github.com/pocket-id/pocket-id/backend/internal/users"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

type fakeLDAPClient struct {
	searchFn func(searchRequest *ldap.SearchRequest) (*ldap.SearchResult, error)
}

type fakeSessionTerminator struct {
	signedOut        []string
	signedOutDeleted []string
}

func (f *fakeSessionTerminator) SignOutDeletedUser(_ context.Context, userID string) error {
	f.signedOutDeleted = append(f.signedOutDeleted, userID)
	return nil
}

func (f *fakeSessionTerminator) SignOutEverywhere(_ context.Context, userID string, _ auditlogs.Origin) error {
	f.signedOut = append(f.signedOut, userID)
	return nil
}

type nopAuditLogger struct{}

func (nopAuditLogger) Record(context.Context, auditlogs.Event, auditlogs.Origin, string, auditlogs.Data, *gorm.DB) {
}

func (nopAuditLogger) KeepUsername(context.Context, string, string, *gorm.DB) error {
	return nil
}
func TestCreateLDAPClientRejectsDisabledConfiguration(t *testing.T) {
	svc := newService(Dependencies{})

	_, err := svc.createClient(&appconfig.AppConfigModel{LdapEnabled: "false"})

	require.True(t, apperror.IsCode(err, apperror.CodeLdapDisabled))
}

func (c *fakeLDAPClient) Search(searchRequest *ldap.SearchRequest) (*ldap.SearchResult, error) {
	if c.searchFn == nil {
		return nil, nil
	}

	return c.searchFn(searchRequest)
}

func (c *fakeLDAPClient) Close() error {
	return nil
}

func TestCreateLDAPClientClosesConnectionWhenBindFails(t *testing.T) {
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

	// The server refuses the bind with invalidCredentials and then waits for the client to hang up
	closed := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			closed <- err
			return
		}
		defer conn.Close()
		_, _ = conn.Read(make([]byte, 1024))
		_, _ = conn.Write([]byte{0x30, 0x0c, 0x02, 0x01, 0x01, 0x61, 0x07, 0x0a, 0x01, 0x31, 0x04, 0x00, 0x04, 0x00})
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, err = io.Copy(io.Discard, conn)
		closed <- err
	}()

	service := &Service{}
	_, err = service.createClient(&appconfig.AppConfigModel{LdapEnabled: "true", LdapUrl: appconfig.AppConfigValue("ldap://" + listener.Addr().String()), LdapBindDn: "cn=pocket-id", LdapBindPassword: "wrong"})
	require.True(t, ldap.IsErrorWithCode(err, ldap.LDAPResultInvalidCredentials), err)
	require.NoError(t, <-closed)
}

func TestSaveProfilePictureRejectsOversizedDownload(t *testing.T) {
	oversized := bytes.Repeat([]byte{0}, 2*1024*1024+1)

	// Cover both a declared Content-Length and a chunked response that hides its size until it is read
	tests := []struct {
		name    string
		chunked bool
	}{
		{name: "content length", chunked: false},
		{name: "chunked", chunked: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tt.chunked {
					w.(http.Flusher).Flush()
				}
				_, _ = w.Write(oversized)
			}))
			t.Cleanup(server.Close)

			svc := newService(Dependencies{HTTPClient: server.Client()})

			err := svc.saveProfilePicture(t.Context(), "user-id", server.URL+"/picture.png")

			require.ErrorContains(t, err, "must not exceed 2 MB")
		})
	}
}

func TestLdapServiceSyncAllReconcilesUsersAndGroups(t *testing.T) {
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(
			ldapEntry("uid=alice,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID":   {"u-alice"},
				"uid":         {"alice"},
				"mail":        {"alice@example.com"},
				"givenName":   {"Alice"},
				"sn":          {"Jones"},
				"displayName": {""},
			}),
			ldapEntry("uid=bob,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID":   {"u-bob"},
				"uid":         {"bob"},
				"mail":        {"bob@example.com"},
				"givenName":   {"Bob"},
				"sn":          {"Brown"},
				"displayName": {""},
			}),
		),
		ldapSearchResult(
			ldapEntry("cn=admins,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-admins"},
				"cn":        {"admins"},
				"member":    {"uid=alice,ou=people,dc=example,dc=com"},
			}),
			ldapEntry("cn=team,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-team"},
				"cn":        {"team"},
				"member": {
					"UID=Alice, OU=People, DC=example, DC=com",
					"uid=bob, ou=people, dc=example, dc=com",
				},
			}),
		),
	))

	aliceLdapID := "u-alice"
	missingLdapID := "u-missing"
	teamLdapID := "g-team"
	oldGroupLdapID := "g-old"

	require.NoError(t, db.Create(&model.User{
		Username:      "alice-old",
		Email:         new("alice-old@example.com"),
		EmailVerified: true,
		FirstName:     "Old",
		LastName:      "Name",
		DisplayName:   "Old Name",
		LdapID:        &aliceLdapID,
		Disabled:      true,
	}).Error)

	require.NoError(t, db.Create(&model.User{
		Username:      "missing",
		Email:         new("missing@example.com"),
		EmailVerified: true,
		FirstName:     "Missing",
		LastName:      "User",
		DisplayName:   "Missing User",
		LdapID:        &missingLdapID,
	}).Error)

	require.NoError(t, db.Create(&model.UserGroup{
		Name:         "team-old",
		FriendlyName: "team-old",
		LdapID:       &teamLdapID,
	}).Error)

	require.NoError(t, db.Create(&model.UserGroup{
		Name:         "old-group",
		FriendlyName: "old-group",
		LdapID:       &oldGroupLdapID,
	}).Error)

	sessions := &fakeSessionTerminator{}
	service.sessions = sessions

	err := service.SyncAll(t.Context(), defaultTestLDAPAppConfig())
	require.NoError(t, err)

	var alice model.User
	require.NoError(t, db.First(&alice, "ldap_id = ?", aliceLdapID).Error)
	assert.Equal(t, "alice", alice.Username)
	assert.Equal(t, new("alice@example.com"), alice.Email)
	assert.Equal(t, "Alice", alice.FirstName)
	assert.Equal(t, "Jones", alice.LastName)
	assert.Equal(t, "Alice Jones", alice.DisplayName)
	assert.True(t, alice.IsAdmin)
	assert.False(t, alice.Disabled)

	var bob model.User
	require.NoError(t, db.First(&bob, "ldap_id = ?", "u-bob").Error)
	assert.Equal(t, "bob", bob.Username)
	assert.Equal(t, "Bob Brown", bob.DisplayName)

	var missing model.User
	require.NoError(t, db.First(&missing, "ldap_id = ?", missingLdapID).Error)
	assert.True(t, missing.Disabled)

	// Only the sync that disables a user ends their sessions
	assert.Equal(t, []string{missing.ID}, sessions.signedOut)
	require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))
	assert.Equal(t, []string{missing.ID}, sessions.signedOut)

	var oldGroupCount int64
	require.NoError(t, db.Model(&model.UserGroup{}).Where("ldap_id = ?", oldGroupLdapID).Count(&oldGroupCount).Error)
	assert.Zero(t, oldGroupCount)

	var team model.UserGroup
	require.NoError(t, db.Preload("Users").First(&team, "ldap_id = ?", teamLdapID).Error)
	assert.Equal(t, "team", team.Name)
	assert.Equal(t, "team", team.FriendlyName)
	assert.ElementsMatch(t, []string{"alice", "bob"}, usernames(team.Users))

	// A sync that deletes users instead of disabling them ends their sessions too
	hardDelete := defaultTestLDAPAppConfig()
	hardDelete.LdapSoftDeleteUsers = "false"
	require.NoError(t, service.SyncAll(t.Context(), hardDelete))
	assert.Equal(t, []string{missing.ID}, sessions.signedOutDeleted)
}

// Regression: posixGroup uses memberUid (bare uid values), not member DNs — issue #1408.
func TestLdapServiceSyncAllMapsPosixGroupMemberUid(t *testing.T) {
	appCfg := defaultTestLDAPAppConfig()
	appCfg.LdapUserGroupSearchFilter = "(objectClass=posixGroup)"
	appCfg.LdapAttributeGroupMember = "memberUid"

	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(
			ldapEntry("uid=alice,ou=users,dc=example,dc=com", map[string][]string{
				"entryUUID":   {"u-alice"},
				"uid":         {"alice"},
				"mail":        {"alice@example.com"},
				"givenName":   {"Alice"},
				"sn":          {"Jones"},
				"displayName": {""},
			}),
			ldapEntry("uid=bob,ou=users,dc=example,dc=com", map[string][]string{
				"entryUUID":   {"u-bob"},
				"uid":         {"bob"},
				"mail":        {"bob@example.com"},
				"givenName":   {"Bob"},
				"sn":          {"Brown"},
				"displayName": {""},
			}),
		),
		ldapSearchResult(
			ldapEntry("cn=users,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-users"},
				"cn":        {"users"},
				"memberUid": {"alice", "bob", "unknown"},
			}),
		),
	))

	err := service.SyncAll(t.Context(), appCfg)
	require.NoError(t, err)

	var group model.UserGroup
	require.NoError(t, db.Preload("Users").First(&group, "ldap_id = ?", "g-users").Error)
	assert.Equal(t, "users", group.Name)
	assert.ElementsMatch(t, []string{"alice", "bob"}, usernames(group.Users))
}

func TestLdapServiceSyncAllKeepsDistinctDNMemberships(t *testing.T) {
	tests := []struct {
		name       string
		memberDN   string
		attackerDN string
	}{
		{
			name:       "escaped comma",
			memberDN:   "cn=admin,ou=staff,dc=example,dc=com",
			attackerDN: `cn=admin\,ou=staff,dc=example,dc=com`,
		},
		{
			name:       "escaped plus",
			memberDN:   "cn=admin+ou=staff,dc=example,dc=com",
			attackerDN: `cn=admin\+ou=staff,dc=example,dc=com`,
		},
		{
			name:       "non-ASCII letter that lowercases to ASCII",
			memberDN:   "cn=admin,ou=staff,dc=example,dc=com",
			attackerDN: "cn=adm\u0130n,ou=staff,dc=example,dc=com",
		},
		{
			name:       "different invalid UTF-8 bytes",
			memberDN:   `cn=admin\fe,ou=staff,dc=example,dc=com`,
			attackerDN: `cn=admin\ff,ou=staff,dc=example,dc=com`,
		},
	}

	for _, tt := range tests {
		for _, attackerFirst := range []bool{false, true} {
			order := "/attacker last"
			if attackerFirst {
				order = "/attacker first"
			}
			t.Run(tt.name+order, func(t *testing.T) {
				// Keep the usernames and immutable IDs distinct so only DN resolution can confuse the users
				entries := []*ldap.Entry{
					ldapEntry(tt.memberDN, map[string][]string{
						"entryUUID": {"u-admin"},
						"uid":       {"admin"},
						"givenName": {"Admin"},
						"sn":        {"User"},
					}),
					ldapEntry(tt.attackerDN, map[string][]string{
						"entryUUID": {"u-attacker"},
						"uid":       {"attacker"},
						"givenName": {"Attacker"},
						"sn":        {"User"},
					}),
				}
				if attackerFirst {
					entries[0], entries[1] = entries[1], entries[0]
				}

				// Exercise the persisted admin flag and ordinary group memberships through the same sync
				service, db := newTestLdapService(t, newFakeLDAPClient(
					ldapSearchResult(entries...),
					ldapSearchResult(
						ldapEntry("cn=admins,ou=groups,dc=example,dc=com", map[string][]string{
							"entryUUID": {"g-admins"},
							"cn":        {"admins"},
							"member":    {tt.memberDN},
						}),
						ldapEntry("cn=restricted,ou=groups,dc=example,dc=com", map[string][]string{
							"entryUUID": {"g-restricted"},
							"cn":        {"restricted"},
							"member":    {tt.memberDN},
						}),
					),
				))
				require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))

				var admin, attacker model.User
				require.NoError(t, db.First(&admin, "ldap_id = ?", "u-admin").Error)
				require.NoError(t, db.First(&attacker, "ldap_id = ?", "u-attacker").Error)
				assert.True(t, admin.IsAdmin)
				assert.False(t, attacker.IsAdmin)

				for _, groupID := range []string{"g-admins", "g-restricted"} {
					var group model.UserGroup
					require.NoError(t, db.Preload("Users").First(&group, "ldap_id = ?", groupID).Error)
					assert.Equal(t, []string{"admin"}, usernames(group.Users))
				}
			})
		}
	}
}

func TestLdapServiceSyncAllHandlesDuplicateLDAPIDsInSingleRun(t *testing.T) {
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(
			ldapEntry("uid=alice,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID":   {"u-dup"},
				"uid":         {"alice"},
				"mail":        {"alice@example.com"},
				"givenName":   {"Alice"},
				"sn":          {"Doe"},
				"displayName": {"Alice Doe"},
			}),
			ldapEntry("uid=alice,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID":   {"u-dup"},
				"uid":         {"alice"},
				"mail":        {"alice@example.com"},
				"givenName":   {"Alicia"},
				"sn":          {"Doe"},
				"displayName": {"Alicia Doe"},
			}),
		),
		ldapSearchResult(
			ldapEntry("cn=team,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-dup"},
				"cn":        {"team"},
				"member":    {"uid=alice,ou=people,dc=example,dc=com"},
			}),
			ldapEntry("cn=team,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-dup"},
				"cn":        {"team-renamed"},
				"member":    {"uid=alice,ou=people,dc=example,dc=com"},
			}),
		),
	))

	err := service.SyncAll(t.Context(), defaultTestLDAPAppConfig())
	require.NoError(t, err)

	var users []model.User
	require.NoError(t, db.Find(&users, "ldap_id = ?", "u-dup").Error)
	require.Len(t, users, 1)
	assert.Equal(t, "alice", users[0].Username)
	assert.Equal(t, "Alicia", users[0].FirstName)
	assert.Equal(t, "Alicia Doe", users[0].DisplayName)

	var groups []model.UserGroup
	require.NoError(t, db.Preload("Users").Find(&groups, "ldap_id = ?", "g-dup").Error)
	require.Len(t, groups, 1)
	assert.Equal(t, "team-renamed", groups[0].Name)
	assert.Equal(t, "team-renamed", groups[0].FriendlyName)
	assert.ElementsMatch(t, []string{"alice"}, usernames(groups[0].Users))
}

func TestLdapServiceSyncAllReplacesGroupRecreatedUnderSameName(t *testing.T) {
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(),
		ldapSearchResult(
			ldapEntry("cn=team,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-new"},
				"cn":        {"team"},
			}),
		),
	))

	oldLdapID := "g-old"
	require.NoError(t, db.Create(&model.UserGroup{Name: "team", FriendlyName: "team", LdapID: &oldLdapID}).Error)

	err := service.SyncAll(t.Context(), defaultTestLDAPAppConfig())
	require.NoError(t, err)

	var groups []model.UserGroup
	require.NoError(t, db.Find(&groups, "name = ?", "team").Error)
	require.Len(t, groups, 1)
	assert.Equal(t, "g-new", *groups[0].LdapID)
}

func TestLdapServiceSyncAllSyncsMembersOfGroupWithInvalidName(t *testing.T) {
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(
			ldapEntry("uid=alice,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-alice"},
				"uid":       {"alice"},
				"mail":      {"alice@example.com"},
			}),
		),
		ldapSearchResult(
			ldapEntry("cn=team,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-team"},
				"cn":        {strings.Repeat("a", 51)},
				"member":    {"uid=alice,ou=people,dc=example,dc=com"},
			}),
			ldapEntry("cn=new,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-new"},
				"cn":        {strings.Repeat("b", 51)},
			}),
		),
	))

	bob := model.User{Username: "bob", LdapID: new("u-bob")}
	require.NoError(t, db.Create(&bob).Error)
	require.NoError(t, db.Create(&model.UserGroup{Name: "team", FriendlyName: "team", LdapID: new("g-team"), Users: []model.User{bob}}).Error)

	require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))

	var groups []model.UserGroup
	require.NoError(t, db.Preload("Users").Find(&groups).Error)
	require.Len(t, groups, 1)
	assert.Equal(t, "team", groups[0].Name)
	assert.Equal(t, []string{"alice"}, usernames(groups[0].Users))
}

// Earlier versions stored a binary ID as it is when it happened to be valid UTF-8, which only SQLite accepts with a NUL byte
func TestLdapServiceSyncAllMatchesBinaryIDsStoredUnencoded(t *testing.T) {
	binaryID := string([]byte{0x12, 0x34, 0x56, 0x78, 0x1a, 0x3c, 0x4e, 0x00, 0x12, 0x34, 0x56, 0x78, 0x1a, 0x3c, 0x5e, 0x71})
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(ldapEntry("uid=alice,ou=people,dc=example,dc=com", map[string][]string{
			"entryUUID": {binaryID}, "uid": {"alice"}, "mail": {"alice@example.com"}, "givenName": {"Alice"}, "sn": {"Jones"}, "displayName": {"Alice Jones"},
		})),
		ldapSearchResult(ldapEntry("cn=team,ou=groups,dc=example,dc=com", map[string][]string{"entryUUID": {binaryID}, "cn": {"team"}})),
	))
	user := model.User{Username: "alice", LdapID: &binaryID}
	require.NoError(t, db.Create(&user).Error)
	group := model.UserGroup{Name: "team", FriendlyName: "team", LdapID: &binaryID}
	require.NoError(t, db.Create(&group).Error)

	// The second sync finds what the first one stored
	for range 2 {
		require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))
		require.NoError(t, db.First(&user, "id = ?", user.ID).Error)
		assert.False(t, user.Disabled)
		assert.Equal(t, "Alice", user.FirstName)
		require.NoError(t, db.First(&group, "id = ?", group.ID).Error)
	}
}

func TestLdapServiceSyncAllContinuesWhenGroupNameIsTaken(t *testing.T) {
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(
			ldapEntry("uid=alice,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-alice"},
				"uid":       {"alice"},
				"mail":      {"alice@example.com"},
			}),
		),
		ldapSearchResult(
			ldapEntry("cn=taken,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-team"},
				"cn":        {"taken"},
				"member":    {"uid=alice,ou=people,dc=example,dc=com"},
			}),
			ldapEntry("cn=taken,ou=other,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-new"},
				"cn":        {"taken"},
			}),
		),
	))

	require.NoError(t, db.Create(&model.UserGroup{Name: "taken", FriendlyName: "Local"}).Error)
	require.NoError(t, db.Create(&model.UserGroup{Name: "team", FriendlyName: "Team", LdapID: new("g-team")}).Error)

	require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))

	var groups []model.UserGroup
	require.NoError(t, db.Preload("Users").Order("name").Find(&groups).Error)
	require.Len(t, groups, 2)
	assert.Nil(t, groups[0].LdapID)
	assert.Empty(t, groups[0].Users)
	assert.Equal(t, "team", groups[1].Name)
	assert.Equal(t, "Team", groups[1].FriendlyName)
	assert.Equal(t, []string{"alice"}, usernames(groups[1].Users))
}

type recordingAuditLogger struct {
	nopAuditLogger

	events []auditlogs.Event
}

func (l *recordingAuditLogger) Record(_ context.Context, event auditlogs.Event, _ auditlogs.Origin, _ string, _ auditlogs.Data, _ *gorm.DB) {
	l.events = append(l.events, event)
}

func TestLdapServiceSyncAllRecordsWhenItEnablesAUserAgain(t *testing.T) {
	auditLog := &recordingAuditLogger{}
	service, db := newTestLdapServiceWithAuditLog(t, newFakeLDAPClient(
		ldapSearchResult(ldapEntry("uid=alice,ou=people,dc=example,dc=com", map[string][]string{
			"entryUUID": {"u-alice"},
			"uid":       {"alice"},
			"mail":      {"alice@example.com"},
			"givenName": {"Alice"},
			"sn":        {"Jones"},
		})),
		ldapSearchResult(),
	), auditLog)
	require.NoError(t, db.Create(&model.User{Username: "alice", Email: new("alice@example.com"), FirstName: "Alice", LastName: "Jones", DisplayName: "Alice Jones", LdapID: new("u-alice"), Disabled: true}).Error)

	// The second run finds the user enabled and has nothing to record
	require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))
	require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))

	var user model.User
	require.NoError(t, db.First(&user, "ldap_id = ?", "u-alice").Error)
	assert.False(t, user.Disabled)
	assert.Equal(t, []auditlogs.Event{auditlogs.EventAccountEnabled}, auditLog.events)
}

func TestLdapServiceSyncAllSkipsUsersWithoutEmailWhenEmailIsRequired(t *testing.T) {
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(
			ldapEntry("uid=alice,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-alice"},
				"uid":       {"alice"},
				"mail":      {"alice@example.com"},
				"givenName": {"Alice"},
				"sn":        {"Jones"},
			}),
			ldapEntry("uid=service,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-service"},
				"uid":       {"service"},
				"givenName": {"Service"},
				"sn":        {"Account"},
			}),
			ldapEntry("uid=bob,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-bob"},
				"uid":       {"bob"},
				"givenName": {"Bob"},
				"sn":        {"Brown"},
			}),
		),
		ldapSearchResult(
			ldapEntry("cn=team,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-team"},
				"cn":        {"team"},
				"member": {
					"uid=alice,ou=people,dc=example,dc=com",
					"uid=service,ou=people,dc=example,dc=com",
				},
			}),
		),
	))

	// Bob was synced earlier, before his mail attribute was removed in LDAP
	bobLdapID := "u-bob"
	require.NoError(t, db.Create(&model.User{
		Username:  "bob",
		Email:     new("bob@example.com"),
		FirstName: "Bob",
		LastName:  "Brown",
		LdapID:    &bobLdapID,
	}).Error)

	config := defaultTestLDAPAppConfig()
	config.RequireUserEmail = "true"

	err := service.SyncAll(t.Context(), config)
	require.NoError(t, err)

	var users []model.User
	require.NoError(t, db.Order("username").Find(&users).Error)
	assert.Equal(t, []string{"alice", "bob"}, usernames(users))

	var bob model.User
	require.NoError(t, db.First(&bob, "ldap_id = ?", bobLdapID).Error)
	assert.Equal(t, new("bob@example.com"), bob.Email)
	assert.False(t, bob.Disabled)

	var team model.UserGroup
	require.NoError(t, db.Preload("Users").First(&team, "ldap_id = ?", "g-team").Error)
	assert.Equal(t, []string{"alice"}, usernames(team.Users))
}

func TestLdapServiceSyncAllSetsAdminFromGroupMembership(t *testing.T) {
	tests := []struct {
		name        string
		appConfig   *appconfig.AppConfigModel
		groupEntry  *ldap.Entry
		groupName   string
		groupLookup string
	}{
		{
			name:      "memberOf missing on user",
			appConfig: defaultTestLDAPAppConfig(),
			groupEntry: ldapEntry("cn=admins,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-admins"},
				"cn":        {"admins"},
				"member":    {"uid=testadmin,ou=people,dc=example,dc=com"},
			}),
			groupName:   "admins",
			groupLookup: "g-admins",
		},
		{
			name: "configured group name attribute differs from DN RDN",
			appConfig: func() *appconfig.AppConfigModel {
				cfg := defaultTestLDAPAppConfig()
				cfg.LdapAttributeGroupName = "displayName"
				cfg.LdapAdminGroupName = "pocketid.admin"
				return cfg
			}(),
			groupEntry: ldapEntry("cn=admins,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID":   {"g-display-admins"},
				"cn":          {"admins"},
				"displayName": {"pocketid.admin"},
				"member":      {"uid=testadmin,ou=people,dc=example,dc=com"},
			}),
			groupName:   "pocketid.admin",
			groupLookup: "g-display-admins",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, db := newTestLdapService(t, newFakeLDAPClient(
				ldapSearchResult(
					ldapEntry("uid=testadmin,ou=people,dc=example,dc=com", map[string][]string{
						"entryUUID":   {"u-testadmin"},
						"uid":         {"testadmin"},
						"mail":        {"testadmin@example.com"},
						"givenName":   {"Test"},
						"sn":          {"Admin"},
						"displayName": {""},
					}),
				),
				ldapSearchResult(tt.groupEntry),
			))

			err := service.SyncAll(t.Context(), tt.appConfig)
			require.NoError(t, err)

			var user model.User
			require.NoError(t, db.First(&user, "ldap_id = ?", "u-testadmin").Error)
			assert.True(t, user.IsAdmin)

			var group model.UserGroup
			require.NoError(t, db.Preload("Users").First(&group, "ldap_id = ?", tt.groupLookup).Error)
			assert.Equal(t, tt.groupName, group.Name)
			assert.ElementsMatch(t, []string{"testadmin"}, usernames(group.Users))
		})
	}
}

// Whoever may create groups in one OU must not become an admin by reusing the name of the admin group, nor lock out the real admins
func TestLdapServiceSyncAllIgnoresSecondGroupWithAdminGroupName(t *testing.T) {
	newService := func(t *testing.T, aliceIsAdmin bool) (*Service, *gorm.DB) {
		service, db := newTestLdapService(t, newFakeLDAPClient(
			ldapSearchResult(
				ldapEntry("uid=alice,ou=people,dc=example,dc=com", map[string][]string{"entryUUID": {"u-alice"}, "uid": {"alice"}, "mail": {"alice@example.com"}}),
				ldapEntry("uid=mallory,ou=sales,dc=example,dc=com", map[string][]string{"entryUUID": {"u-mallory"}, "uid": {"mallory"}, "mail": {"mallory@example.com"}}),
			),
			ldapSearchResult(
				ldapEntry("cn=admins,ou=sales,dc=example,dc=com", map[string][]string{"entryUUID": {"g-sales"}, "cn": {"admins"}, "member": {"uid=mallory,ou=sales,dc=example,dc=com"}}),
				ldapEntry("cn=admins,ou=groups,dc=example,dc=com", map[string][]string{"entryUUID": {"g-admins"}, "cn": {"admins"}, "member": {"uid=alice,ou=people,dc=example,dc=com"}}),
			),
		))
		require.NoError(t, db.Create(&model.User{Username: "alice", LdapID: new("u-alice"), IsAdmin: aliceIsAdmin}).Error)
		return service, db
	}

	requireOnlyAliceIsAdmin := func(t *testing.T, db *gorm.DB) {
		t.Helper()
		var admins []model.User
		require.NoError(t, db.Find(&admins, "is_admin = ?", true).Error)
		require.Equal(t, []string{"alice"}, usernames(admins))
	}

	t.Run("the group stored under the name stays the admin group", func(t *testing.T) {
		service, db := newService(t, false)
		require.NoError(t, db.Create(&model.UserGroup{Name: "admins", FriendlyName: "admins", LdapID: new("g-admins")}).Error)

		require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))
		requireOnlyAliceIsAdmin(t, db)
	})

	t.Run("admins stay the same while no group is stored under the name", func(t *testing.T) {
		service, db := newService(t, true)
		require.NoError(t, db.Create(&model.User{Username: "removed", LdapID: new("u-removed")}).Error)

		// The second sync would trust a group that the first one stored
		for range 2 {
			require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))
			requireOnlyAliceIsAdmin(t, db)

			var groups []model.UserGroup
			require.NoError(t, db.Find(&groups).Error)
			require.Empty(t, groups)
		}

		// Users who are gone from LDAP still lose their access
		var removed model.User
		require.NoError(t, db.First(&removed, "username = ?", "removed").Error)
		require.True(t, removed.Disabled)
	})
}

func TestLdapServiceSyncAllKeepsStoredValueOfRejectedAttributes(t *testing.T) {
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(
			ldapEntry("uid=taken,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-alice"},
				"uid":       {"taken"},
				"mail":      {"alice.new@example.com"},
				"givenName": {strings.Repeat("a", 51)},
				"sn":        {"Changed"},
			}),
			ldapEntry("uid=bob,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-bob"},
				"uid":       {"bob"},
				"mail":      {"taken@example.com"},
				"givenName": {"Bobby"},
				"sn":        {"Brown"},
			}),
		),
		ldapSearchResult(
			ldapEntry("cn=admins,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-admins"},
				"cn":        {"admins"},
				"member":    {"uid=bob,ou=people,dc=example,dc=com"},
			}),
		),
	))

	// Both were synced as admins, then Alice was removed from the admin group while her new username is taken and her first name is too long, and Bob got a taken email after entering one himself while LDAP was off
	require.NoError(t, db.Create(&model.User{Username: "taken", Email: new("taken@example.com")}).Error)
	aliceLdapID, bobLdapID := "u-alice", "u-bob"
	require.NoError(t, db.Create(&model.User{Username: "alice", Email: new("alice@example.com"), FirstName: "Alice", LastName: "Jones", IsAdmin: true, LdapID: &aliceLdapID}).Error)
	require.NoError(t, db.Create(&model.User{Username: "bob", Email: new("bob@example.com"), EmailUnconfirmed: true, FirstName: "Bob", LastName: "Brown", IsAdmin: true, LdapID: &bobLdapID}).Error)

	err := service.SyncAll(t.Context(), defaultTestLDAPAppConfig())
	require.NoError(t, err)

	var alice model.User
	require.NoError(t, db.First(&alice, "ldap_id = ?", aliceLdapID).Error)
	assert.Equal(t, "alice", alice.Username)
	assert.Equal(t, "Alice", alice.FirstName)
	assert.Equal(t, "Changed", alice.LastName)
	assert.Equal(t, new("alice.new@example.com"), alice.Email)
	assert.True(t, alice.EmailVerified)
	assert.False(t, alice.IsAdmin)
	assert.False(t, alice.Disabled)

	var bob model.User
	require.NoError(t, db.First(&bob, "ldap_id = ?", bobLdapID).Error)
	assert.Equal(t, new("bob@example.com"), bob.Email)
	assert.False(t, bob.EmailVerified)
	assert.True(t, bob.EmailUnconfirmed)
	assert.Equal(t, "Bobby", bob.FirstName)
	assert.True(t, bob.IsAdmin)

	var admins model.UserGroup
	require.NoError(t, db.Preload("Users").First(&admins, "ldap_id = ?", "g-admins").Error)
	assert.Equal(t, []string{"bob"}, usernames(admins.Users))
}

func TestLdapServiceSyncAllKeepsStoredEmailWhenNewOneIsTooLong(t *testing.T) {
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(
			ldapEntry("uid=alice,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-alice"},
				"uid":       {"alice"},
				"mail":      {"alice@" + strings.Repeat("a.", 122) + "example.com"},
			}),
		),
		ldapSearchResult(),
	))
	require.NoError(t, db.Create(&model.User{Username: "alice", Email: new("alice@example.com"), LdapID: new("u-alice")}).Error)

	require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))

	var alice model.User
	require.NoError(t, db.First(&alice, "ldap_id = ?", "u-alice").Error)
	assert.Equal(t, new("alice@example.com"), alice.Email)
}

func TestLdapServiceSyncAllTakesLanguageFromDirectoryOnlyWhenNoneIsSaved(t *testing.T) {
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(
			ldapEntry("uid=alice,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID":         {"u-alice"},
				"uid":               {"alice"},
				"mail":              {"alice@example.com"},
				"givenName":         {"Changed"},
				"preferredLanguage": {"fr-CH"},
			}),
			ldapEntry("uid=bob,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID":         {"u-bob"},
				"uid":               {"bob"},
				"mail":              {"bob@example.com"},
				"givenName":         {"Bob"},
				"preferredLanguage": {"de-AT"},
			}),
			ldapEntry("uid=carol,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-carol"},
				"uid":       {"carol"},
				"mail":      {"carol@example.com"},
				"givenName": {"Carol"},
			}),
		),
		ldapSearchResult(),
	))

	// Alice picked German in Pocket ID, Bob has no saved language and Carol is new
	require.NoError(t, db.Create(&model.User{Username: "alice", Email: new("alice@example.com"), FirstName: "Alice", Locale: new("de"), LdapID: new("u-alice")}).Error)
	require.NoError(t, db.Create(&model.User{Username: "bob", Email: new("bob@example.com"), FirstName: "Bob", LdapID: new("u-bob")}).Error)

	err := service.SyncAll(t.Context(), defaultTestLDAPAppConfig())
	require.NoError(t, err)

	locales := map[string]*string{}
	var users []model.User
	require.NoError(t, db.Find(&users).Error)
	for _, user := range users {
		locales[user.Username] = user.Locale
	}
	assert.Equal(t, map[string]*string{"alice": new("de"), "bob": new("de"), "carol": nil}, locales)
}

func TestLdapServiceSyncAllUpdatesUserWithoutEmailWhenEmailIsRequired(t *testing.T) {
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(
			ldapEntry("uid=testadmin,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-testadmin"},
				"uid":       {"testadmin"},
				"givenName": {"Changed"},
				"sn":        {"Admin"},
			}),
		),
		ldapSearchResult(),
	))

	// The admin never had an email and was removed from the admin group after emails became required
	ldapID := "u-testadmin"
	require.NoError(t, db.Create(&model.User{Username: "testadmin", FirstName: "Test", IsAdmin: true, LdapID: &ldapID}).Error)

	config := defaultTestLDAPAppConfig()
	config.RequireUserEmail = "true"

	err := service.SyncAll(t.Context(), config)
	require.NoError(t, err)

	var user model.User
	require.NoError(t, db.First(&user, "ldap_id = ?", ldapID).Error)
	assert.Equal(t, "Changed", user.FirstName)
	assert.Nil(t, user.Email)
	assert.False(t, user.IsAdmin)
	assert.False(t, user.Disabled)
}

func TestLdapServiceSyncAllMatchesGroupMembersByLdapIDWhenUsernameCollides(t *testing.T) {
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(
			ldapEntry("cn=alice,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-alice"},
				"uid":       {"bob"},
				"mail":      {"alice@example.com"},
			}),
			ldapEntry("cn=bob,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-bob"},
				"uid":       {"bob"},
				"mail":      {"bob@example.com"},
			}),
		),
		ldapSearchResult(
			ldapEntry("cn=team,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-team"},
				"cn":        {"team"},
				"member":    {"cn=alice,ou=people,dc=example,dc=com"},
			}),
			ldapEntry("cn=admins,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-admins"},
				"cn":        {"admins"},
				"member":    {"cn=bob,ou=people,dc=example,dc=com"},
			}),
		),
	))

	// Alice's username was changed in LDAP to the one Bob already has, so she keeps her stored username
	aliceLdapID, bobLdapID := "u-alice", "u-bob"
	require.NoError(t, db.Create(&model.User{Username: "alice", Email: new("alice@example.com"), LdapID: &aliceLdapID}).Error)
	require.NoError(t, db.Create(&model.User{Username: "bob", Email: new("bob@example.com"), LdapID: &bobLdapID}).Error)

	err := service.SyncAll(t.Context(), defaultTestLDAPAppConfig())
	require.NoError(t, err)

	var alice, bob model.User
	require.NoError(t, db.First(&alice, "ldap_id = ?", aliceLdapID).Error)
	require.NoError(t, db.First(&bob, "ldap_id = ?", bobLdapID).Error)
	assert.Equal(t, "alice", alice.Username)
	assert.False(t, alice.IsAdmin)
	assert.True(t, bob.IsAdmin)

	var team model.UserGroup
	require.NoError(t, db.Preload("Users").First(&team, "ldap_id = ?", "g-team").Error)
	assert.Equal(t, []string{"alice"}, usernames(team.Users))
}

func TestLdapServiceSyncAllFallsBackToValuesSavedEarlierInTheSameRun(t *testing.T) {
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(
			ldapEntry("uid=new,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-alice"},
				"uid":       {"new"},
				"mail":      {"alice@example.com"},
			}),
			ldapEntry("uid=old,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-bob"},
				"uid":       {"old"},
				"mail":      {"bob@example.com"},
			}),
			ldapEntry("uid=alice,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-alice"},
				"uid":       {strings.Repeat("a", 51)},
				"mail":      {"alice@example.com"},
			}),
		),
		ldapSearchResult(),
	))

	// Alice is renamed from old to new, Bob takes old, and a duplicate entry of Alice with an invalid username must fall back to new
	aliceLdapID, bobLdapID := "u-alice", "u-bob"
	require.NoError(t, db.Create(&model.User{Username: "old", Email: new("alice@example.com"), LdapID: &aliceLdapID}).Error)
	require.NoError(t, db.Create(&model.User{Username: "bob", Email: new("bob@example.com"), LdapID: &bobLdapID}).Error)

	err := service.SyncAll(t.Context(), defaultTestLDAPAppConfig())
	require.NoError(t, err)

	var alice, bob model.User
	require.NoError(t, db.First(&alice, "ldap_id = ?", aliceLdapID).Error)
	require.NoError(t, db.First(&bob, "ldap_id = ?", bobLdapID).Error)
	assert.Equal(t, "new", alice.Username)
	assert.Equal(t, "old", bob.Username)
}

func TestLdapServiceSyncAllWritesNothingWhenNothingChanged(t *testing.T) {
	alice := map[string][]string{"entryUUID": {"u-alice"}, "uid": {"alice"}, "mail": {"alice@example.com"}, "givenName": {"Alice"}, "sn": {"Jones"}}
	bob := map[string][]string{"entryUUID": {"u-bob"}, "uid": {"bob"}, "givenName": {"Bob"}, "sn": {"Brown"}}
	team := map[string][]string{"entryUUID": {"g-team"}, "cn": {"team"}, "member": {"uid=alice,ou=people,dc=example,dc=com", "uid=bob,ou=people,dc=example,dc=com"}}
	service, db := newTestLdapService(t, &fakeLDAPClient{searchFn: func(request *ldap.SearchRequest) (*ldap.SearchResult, error) {
		if request.Filter == "(objectClass=person)" {
			return ldapSearchResult(ldapEntry("uid=alice,ou=people,dc=example,dc=com", alice), ldapEntry("uid=bob,ou=people,dc=example,dc=com", bob)), nil
		}
		return ldapSearchResult(ldapEntry("cn=team,ou=groups,dc=example,dc=com", team)), nil
	}})
	scimSync := &fakeScimSync{}
	service.scimSync = scimSync
	require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))
	assert.Equal(t, 1, scimSync.scheduled)

	// The same directory leaves the database alone and has nothing to pass on
	writes := testutils.RecordWrites(t, db)
	require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))
	assert.Empty(t, *writes)
	assert.Equal(t, 1, scimSync.scheduled)

	// Any difference is still saved, whether it comes from the directory or from Pocket ID
	alice["sn"] = []string{"Smith"}
	team["member"] = team["member"][:1]
	require.NoError(t, db.Model(&model.User{}).Where("username = ?", "bob").Update("disabled", true).Error)
	require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))

	var users []model.User
	require.NoError(t, db.Preload("UserGroups").Order("username").Find(&users).Error)
	require.Len(t, users, 2)
	assert.Equal(t, "Smith", users[0].LastName)
	assert.Len(t, users[0].UserGroups, 1)
	assert.False(t, users[1].Disabled)
	assert.Empty(t, users[1].UserGroups)
	assert.Equal(t, 2, scimSync.scheduled)
}

type fakeScimSync struct {
	scheduled int
}

func (f *fakeScimSync) ScheduleSync(context.Context) {
	f.scheduled++
}

func TestLoadGroupMembers(t *testing.T) {
	svc, db := newTestLdapService(t, nil)

	require.NoError(t, db.Create(&model.User{ID: "user-1", Username: "user1"}).Error)
	require.NoError(t, db.Create(&model.User{ID: "user-2", Username: "user2"}).Error)

	group := model.UserGroup{ID: "group-1", Name: "group1", FriendlyName: "Group 1"}
	require.NoError(t, db.Create(&group).Error)
	require.NoError(t, db.Model(&group).Association("Users").Append([]model.User{
		{ID: "user-1"},
		{ID: "user-2"},
	}))

	emptyGroup := model.UserGroup{ID: "group-2", Name: "group2", FriendlyName: "Group 2"}
	require.NoError(t, db.Create(&emptyGroup).Error)

	membersByGroup, err := svc.loadGroupMembers(t.Context(), db, []model.UserGroup{group, emptyGroup})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"user-1", "user-2"}, membersByGroup["group-1"])
	assert.Empty(t, membersByGroup["group-2"])
}

func newTestLdapService(t *testing.T, client ldapClient) (*Service, *gorm.DB) {
	t.Helper()

	return newTestLdapServiceWithAuditLog(t, client, nopAuditLogger{})
}

func newTestLdapServiceWithAuditLog(t *testing.T, client ldapClient, auditLog users.AuditLogger) (*Service, *gorm.DB) {
	t.Helper()

	db := testutils.NewDatabaseForTest(t)

	fileStorage, err := storage.NewDatabaseStorage(db)
	require.NoError(t, err)
	appAssets, err := appassets.New(t.Context(), db, fileStorage, nil)
	require.NoError(t, err)

	// The sync is exercised against the real user and group services, so the assertions below can check what actually lands in the database
	groupsModule := usergroups.New(usergroups.Dependencies{DB: db, AuditLog: nopAuditLogger{}})
	usersModule := users.New(users.Dependencies{
		DB:           db,
		FileStorage:  fileStorage,
		CustomClaims: customclaims.New(db),
		AppAssets:    appAssets,
		AuditLog:     auditLog,
	})

	svc := newService(Dependencies{
		DB:          db,
		HTTPClient:  &http.Client{},
		FileStorage: fileStorage,
		Users:       usersModule,
		Groups:      groupsModule,
	})
	svc.clientFactory = func(dbConfig *appconfig.AppConfigModel) (ldapClient, error) {
		return client, nil
	}

	return svc, db
}

func defaultTestLDAPAppConfig() *appconfig.AppConfigModel {
	return &appconfig.AppConfigModel{
		RequireUserEmail:                   "false",
		LdapEnabled:                        "true",
		LdapBase:                           "dc=example,dc=com",
		LdapUserSearchFilter:               "(objectClass=person)",
		LdapUserGroupSearchFilter:          "(objectClass=groupOfNames)",
		LdapAttributeUserUniqueIdentifier:  "entryUUID",
		LdapAttributeUserUsername:          "uid",
		LdapAttributeUserEmail:             "mail",
		LdapAttributeUserFirstName:         "givenName",
		LdapAttributeUserLastName:          "sn",
		LdapAttributeUserDisplayName:       "displayName",
		LdapAttributeUserProfilePicture:    "jpegPhoto",
		LdapAttributeUserLanguage:          "preferredLanguage",
		LdapAttributeGroupMember:           "member",
		LdapAttributeGroupUniqueIdentifier: "entryUUID",
		LdapAttributeGroupName:             "cn",
		LdapAdminGroupName:                 "admins",
		LdapSoftDeleteUsers:                "true",
	}
}

func newFakeLDAPClient(userResult, groupResult *ldap.SearchResult) ldapClient {
	return &fakeLDAPClient{
		searchFn: func(searchRequest *ldap.SearchRequest) (*ldap.SearchResult, error) {
			switch searchRequest.Filter {
			case "(objectClass=person)":
				return userResult, nil
			case "(objectClass=groupOfNames)", "(objectClass=posixGroup)":
				return groupResult, nil
			default:
				return &ldap.SearchResult{}, nil
			}
		},
	}
}

func ldapSearchResult(entries ...*ldap.Entry) *ldap.SearchResult {
	return &ldap.SearchResult{Entries: entries}
}

func ldapEntry(dn string, attrs map[string][]string) *ldap.Entry {
	entry := &ldap.Entry{
		DN:         dn,
		Attributes: make([]*ldap.EntryAttribute, 0, len(attrs)),
	}

	for name, values := range attrs {
		entry.Attributes = append(entry.Attributes, &ldap.EntryAttribute{
			Name:   name,
			Values: values,
		})
	}

	return entry
}

func usernames(users []model.User) []string {
	result := make([]string, 0, len(users))
	for _, user := range users {
		result = append(result, user.Username)
	}

	return result
}

func TestLdapServiceSyncAllIgnoresMembersOutsideTheUserFilter(t *testing.T) {
	service, db := newTestLdapService(t, newFakeLDAPClient(
		ldapSearchResult(
			ldapEntry("uid=backup,ou=people,dc=example,dc=com", map[string][]string{
				"entryUUID": {"u-person"},
				"uid":       {"backup"},
				"mail":      {"person@example.com"},
			}),
		),
		ldapSearchResult(
			// The member is a service account that the user filter excludes and whose username a synced user has too
			ldapEntry("cn=admins,ou=groups,dc=example,dc=com", map[string][]string{
				"entryUUID": {"g-admins"},
				"cn":        {"admins"},
				"member":    {"uid=backup,ou=service,dc=example,dc=com"},
			}),
		),
	))
	require.NoError(t, service.SyncAll(t.Context(), defaultTestLDAPAppConfig()))

	var user model.User
	require.NoError(t, db.Preload("UserGroups").First(&user, "ldap_id = ?", "u-person").Error)
	assert.False(t, user.IsAdmin)
	assert.Empty(t, user.UserGroups)
}

func TestNormalizeLDAPDN(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "already normalized",
			input:    "cn=alice,dc=example,dc=com",
			expected: "cn=alice,dc=example,dc=com",
		},
		{
			name:     "uppercase attribute types",
			input:    "CN=Alice,DC=example,DC=com",
			expected: "cn=alice,dc=example,dc=com",
		},
		{
			name:     "spaces after commas",
			input:    "cn=alice, dc=example, dc=com",
			expected: "cn=alice,dc=example,dc=com",
		},
		{
			name:     "uppercase types and spaces",
			input:    "CN=Alice, DC=example, DC=com",
			expected: "cn=alice,dc=example,dc=com",
		},
		{
			name:     "multi-valued RDN",
			input:    "cn=alice+uid=a123,dc=example,dc=com",
			expected: "cn=alice+uid=a123,dc=example,dc=com",
		},
		{
			name:     "reordered multi-valued RDN",
			input:    "UID=A123+CN=Alice,dc=example,dc=com",
			expected: "cn=alice+uid=a123,dc=example,dc=com",
		},
		{
			name:     "escaped comma remains part of the value",
			input:    `CN=Admin\,OU=Staff,DC=example,DC=com`,
			expected: `cn=admin\,ou=staff,dc=example,dc=com`,
		},
		{
			name:     "hex-escaped comma shares the same key",
			input:    `cn=admin\2cou=staff,dc=example,dc=com`,
			expected: `cn=admin\,ou=staff,dc=example,dc=com`,
		},
		{
			name:     "escaped plus remains part of the value",
			input:    `cn=admin\+ou=staff,dc=example,dc=com`,
			expected: `cn=admin\+ou=staff,dc=example,dc=com`,
		},
		{
			name:     "non-ASCII letters keep their case",
			input:    "CN=Adm\u0130n,DC=example,DC=com",
			expected: `cn=adm\c4\b0n,dc=example,dc=com`,
		},
		{
			name:     "invalid DN falls back to lowercase+trim",
			input:    "  NOT A VALID DN  ",
			expected: "not a valid dn",
		},
		{
			name:     "invalid DN keeps the case of non-ASCII letters",
			input:    "  NOT A VAL\u0130D DN  ",
			expected: "not a val\u0130d dn",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normalizeLDAPDN(tt.input)
			assert.Equalf(t, tt.expected, result, "normalizeLDAPDN(%q)", tt.input)
		})
	}
}

func TestConvertLdapIdToString(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "valid UTF-8 string",
			input:    "simple-utf8-id",
			expected: "simple-utf8-id",
		},
		{
			name:     "binary UUID (16 bytes)",
			input:    string([]byte{0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde, 0xf0, 0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde, 0xf1}),
			expected: "12345678-9abc-def0-1234-56789abcdef1",
		},
		{
			name:     "binary UUID that is valid UTF-8 but holds a NUL byte",
			input:    string([]byte{0x12, 0x34, 0x56, 0x78, 0x1a, 0x3c, 0x4e, 0x00, 0x12, 0x34, 0x56, 0x78, 0x1a, 0x3c, 0x5e, 0x71}),
			expected: "12345678-1a3c-4e00-1234-56781a3c5e71",
		},
		{
			name:     "binary UUID with a NUL byte matches its normalized form",
			input:    "Cafe\u0301\x00123456789",
			expected: base64.StdEncoding.EncodeToString([]byte("Caf\u00e9\x00123456789")),
		},
		{
			name:     "non-UTF8, non-UUID returns base64",
			input:    string([]byte{0xff, 0xfe, 0xfd, 0xfc}),
			expected: "//79/A==",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := convertLdapIdToString(tt.input)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestSyncLDAPClaimAttributes(t *testing.T) {
	cfg := defaultTestLDAPAppConfig()
	cfg.LdapClaimAttributes = `["UID","quota","mailboxTemplate","multi","binary","empty","large"]`
	attrs := map[string][]string{
		"entryUUID": {"ldap-id"}, "uid": {"tim"}, "QuOtA": {"0012"}, "mailboxTemplate": {"home"},
		"multi": {"a", "b"}, "binary": {"\xff"}, "empty": {""}, "large": {strings.Repeat("x", 4097)},
		"unselected": {"private"},
	}
	users := ldapSearchResult()
	client := &fakeLDAPClient{searchFn: func(request *ldap.SearchRequest) (*ldap.SearchResult, error) {
		if request.Filter != cfg.LdapUserSearchFilter.String() {
			return ldapSearchResult(), nil
		}
		require.Contains(t, request.Attributes, "quota")
		require.NotContains(t, request.Attributes, "UID")
		require.NotContains(t, request.Attributes, "unselected")
		return users, nil
	}}
	service, db := newTestLdapService(t, client)
	sync := func() {
		t.Helper()
		users.Entries = []*ldap.Entry{ldapEntry("uid=tim,dc=example", attrs)}
		require.NoError(t, service.SyncAll(t.Context(), cfg))
	}
	read := func() model.LDAPAttributes {
		t.Helper()
		var stored model.LDAPClaimAttributes
		require.NoError(t, db.First(&stored).Error)
		return stored.Attributes
	}

	// A returned attribute outside the selection must never reach the snapshot
	sync()
	require.Equal(t, model.LDAPAttributes{"uid": "tim", "quota": "0012", "mailboxtemplate": "home"}, read())

	// Attribute-only changes and removals must survive the profile fast path
	attrs["QuOtA"] = []string{"32"}
	delete(attrs, "mailboxTemplate")
	cfg.LdapClaimAttributes = `["quota","mailboxTemplate"]`
	sync()
	require.Equal(t, model.LDAPAttributes{"quota": "32"}, read())

	// A failed sync must leave the previous snapshot in place
	attrs["QuOtA"] = []string{"64"}
	users.Entries = []*ldap.Entry{ldapEntry("uid=tim,dc=example", attrs)}
	require.NoError(t, db.Exec("CREATE TRIGGER fail_snapshot BEFORE UPDATE ON ldap_claim_attributes BEGIN SELECT RAISE(ABORT, 'rollback'); END").Error)
	require.ErrorContains(t, service.SyncAll(t.Context(), cfg), "rollback")
	require.Equal(t, model.LDAPAttributes{"quota": "32"}, read())
	require.NoError(t, db.Exec("DROP TRIGGER fail_snapshot").Error)

	// An empty selection of values and soft deprovisioning both remove the row
	delete(attrs, "QuOtA")
	sync()
	var rows []model.LDAPClaimAttributes
	require.NoError(t, db.Find(&rows).Error)
	require.Empty(t, rows)
	attrs["QuOtA"] = []string{"64"}
	sync()
	require.Equal(t, "64", read()["quota"])
	users.Entries = nil
	require.NoError(t, service.SyncAll(t.Context(), cfg))
	require.NoError(t, db.Find(&rows).Error)
	require.Empty(t, rows)
}
