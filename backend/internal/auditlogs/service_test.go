package auditlogs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/iplocation"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestDeletingAUserKeepsTheirEntries(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		if db.Name() == "sqlite" {
			require.NoError(t, db.Exec("PRAGMA foreign_keys = ON").Error)
		}
		user := model.User{Base: model.Base{ID: "00000000-0000-0000-0000-000000000001"}, Username: "alice"}
		require.NoError(t, db.Create(&user).Error)
		s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
		entry, ok := s.Create(t.Context(), EventPasskeyRemoved, "", "", user.ID, Data{"passkeyName": "Laptop"}, db)
		require.True(t, ok)

		err := db.Transaction(func(tx *gorm.DB) error {
			require.NoError(t, s.KeepUsername(t.Context(), user.ID, user.Username, tx))
			return tx.Delete(&user).Error
		})
		require.NoError(t, err)

		var kept AuditLog
		require.NoError(t, db.First(&kept, "id = ?", entry.ID).Error)
		assert.Empty(t, kept.UserID)
		assert.Equal(t, Data{"passkeyName": "Laptop", "username": "alice"}, kept.Data)
	})
}

func TestListAuditLogsByNetwork(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})
		create := func(ipAddress any, country string) string {
			entry := AuditLog{Event: EventSignIn}
			require.NoError(t, db.Omit("UserID").Create(&entry).Error)
			require.NoError(t, db.Model(&entry).Updates(map[string]any{"ip_address": ipAddress, "country": country}).Error)
			return entry.ID
		}

		internal := create("192.168.1.20", iplocation.InternalNetwork)
		geolocated := create("203.0.113.1", "United States")
		unlocated := create("203.0.113.2", "")
		create(nil, "")

		for name, test := range map[string]struct {
			networks []any
			want     []string
		}{
			"internal": {[]any{"internal"}, []string{internal}},
			"external": {[]any{"external"}, []string{geolocated, unlocated}},
			"both":     {[]any{"internal", "external"}, []string{internal, geolocated, unlocated}},
		} {
			t.Run(name, func(t *testing.T) {
				logs, _, err := s.ListAllAuditLogs(t.Context(), DateRange{}, utils.ListRequestOptions{Filters: map[string][]any{"location": test.networks}})
				require.NoError(t, err)

				ids := make([]string, len(logs))
				for i, log := range logs {
					ids[i] = log.ID
				}
				assert.ElementsMatch(t, test.want, ids)
			})
		}
	})
}

func TestListFilterChoices(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		s := newService(db, nil, signInLocationResolver{}, nil, browserTokenStub{})

		// Without any entries the names are an empty list instead of nil, which the API would return as null
		clientNames, err := s.ListClientNames(t.Context())
		require.NoError(t, err)
		assert.Equal(t, []string{}, clientNames)

		alice := model.User{Base: model.Base{ID: "00000000-0000-0000-0000-000000000001"}, Username: "alice"}
		bob := model.User{Base: model.Base{ID: "00000000-0000-0000-0000-000000000002"}, Username: "bob"}
		require.NoError(t, db.Create([]*model.User{&alice, &bob}).Error)
		for _, data := range []Data{{"clientName": "Nextcloud"}, {"clientName": "Immich"}, {"clientName": "Nextcloud"}, {"clientName": "Émile’s app"}, {}} {
			_, ok := s.Create(t.Context(), EventClientAuthorization, "", "", alice.ID, data, db)
			require.True(t, ok)
		}

		clientNames, err = s.ListClientNames(t.Context())
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"Émile’s app", "Immich", "Nextcloud"}, clientNames)

		// Only users with an entry are a useful filter
		users, err := s.ListUsernamesWithIds(t.Context())
		require.NoError(t, err)
		assert.Equal(t, map[string]string{alice.ID: "alice"}, users)
	})
}
