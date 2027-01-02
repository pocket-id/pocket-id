package backup

import (
	"archive/zip"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/libtnb/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

// importResetTargetVersion is the version of the baseline migration, the oldest schema an import can reset to
const importResetTargetVersion = 20261114130000

// openImportTestDB opens a Gorm SQLite pool on a file database using the same pragmas the application configures in production, most importantly foreign_keys(1) on every connection
func openImportTestDB(t *testing.T, dbPath string, cfg func(*sql.DB)) *gorm.DB {
	t.Helper()
	common.EnvConfig.DbProvider = common.DbProviderSqlite

	dsn := "file:" + dbPath + "?_txlock=immediate&_pragma=busy_timeout(2500)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"

	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{TranslateError: true})
	require.NoError(t, err)

	if cfg != nil {
		sqlDB, _ := db.DB()
		cfg(sqlDB)
	}

	return db
}

func closeImportTestDB(db *gorm.DB) {
	sqlDB, err := db.DB()
	if err == nil {
		_ = sqlDB.Close()
	}
}

// seedActorHostSchema simulates the actor host's own tables and views (the "francis_" prefix), including a view over a table, which an import must preserve.
func seedActorHostSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	require.NoError(t, db.Exec(`CREATE TABLE francis_active_actors (id TEXT PRIMARY KEY)`).Error)
	require.NoError(t, db.Exec(`CREATE VIEW francis_host_active_actor_count AS SELECT count(*) AS n FROM francis_active_actors`).Error)
	require.NoError(t, db.Exec(`INSERT INTO francis_active_actors (id) VALUES ('actor-1')`).Error)
}

// requireActorHostSchemaPreserved asserts the actor host's tables/views and their data survived an import.
func requireActorHostSchemaPreserved(t *testing.T, db *gorm.DB) {
	t.Helper()
	var tableRows int64
	err := db.Raw(`SELECT count(*) FROM francis_active_actors`).Scan(&tableRows).Error
	require.NoError(t, err)
	require.Equal(t, int64(1), tableRows, "francis_ tables and their rows must be preserved by an import")

	// The view is only valid if its backing table was preserved as well
	var viewCount int64
	err = db.Raw(`SELECT n FROM francis_host_active_actor_count`).Scan(&viewCount).Error
	require.NoError(t, err)
	require.Equal(t, int64(1), viewCount, "francis_ views must be preserved by an import")
}

// importAndRestart mirrors the CLI import flow (packages/tests/specs/cli.spec.ts): a running instance is stopped, `pocket-id import` replaces the schema and data, and the instance is started again.
// Each step uses a fresh pool to emulate the separate processes involved. importCfg configures the pool the import step uses.
func importAndRestart(importCfg func(*sql.DB)) func(t *testing.T) {
	return func(t *testing.T) {
		dbPath := filepath.Join(t.TempDir(), "pocket-id.db")

		// Initial boot: connect, migrate, and let the actor host create its own schema.
		boot := openImportTestDB(t, dbPath, nil)
		sqlDB, _ := boot.DB()
		err := utils.MigrateDatabase(t.Context(), sqlDB, common.DbProviderSqlite)
		require.NoError(t, err)
		seedActorHostSchema(t, boot)
		closeImportTestDB(boot)

		// Import: reset the schema (drop + migrate) and load data. Empty tables keep the test focused
		// on the schema reset.
		imp := openImportTestDB(t, dbPath, importCfg)
		err = importDatabaseJson(t, imp, fmt.Sprintf(`{"provider":"sqlite","version":%d,"tableOrder":[],"tables":{}}`, importResetTargetVersion))
		closeImportTestDB(imp)
		require.NoError(t, err)

		// Restart: migrating again must be a clean no-op, not fail on a dirty database, and the actor
		// host's own schema must still be intact
		restart := openImportTestDB(t, dbPath, nil)
		defer closeImportTestDB(restart)
		sqlDB, _ = restart.DB()
		err = utils.MigrateDatabase(t.Context(), sqlDB, common.DbProviderSqlite)
		require.NoError(t, err)
		requireActorHostSchemaPreserved(t, restart)
	}
}

func TestImportResetSchema(t *testing.T) {
	importAndRestart(nil)(t)
}

// TestImportResetSchemaFreshConnections guards the schema reset against connection pooling.
// resetSchema must drop tables with foreign keys disabled on the connection that performs the drops.
// With MaxIdleConns(0) every statement runs on a fresh connection (which the DSN opens with foreign_keys(1))
// Before dropPocketIDTablesSQLite this reproduced the CI failure where DROP TABLE tripped foreign-key cascades/triggers and left the database dirty, breaking the container restart.
func TestImportResetSchemaFreshConnections(t *testing.T) {
	importAndRestart(func(db *sql.DB) { db.SetMaxIdleConns(0) })(t)
}

func importDatabaseJson(t *testing.T, db *gorm.DB, databaseJson string) error {
	t.Helper()
	files := readZip(t, buildZip(t, map[string][]byte{"database.json": []byte(databaseJson)}))
	return NewImportService(db, nil, nil).ImportFromZip(t.Context(), &zip.Reader{File: files})
}

func TestImportDatabase(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		require.NoError(t, db.Exec(`INSERT INTO kv ("key", "value") VALUES ('existing', 'v')`).Error)
		kvKeys := func() (keys []string) {
			require.NoError(t, db.Table("kv").Order(`"key"`).Pluck("key", &keys).Error)
			return keys
		}

		// The tables are in the alphabetical order of earlier exports, which puts the ones with references before the ones they refer to
		const createdAt = `"created_at":"2026-01-01T00:00:00Z"`
		users, groups, members := make([]string, insertBatchSize+1), make([]string, insertBatchSize+1), make([]string, insertBatchSize+1)
		for i := range users {
			id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
			users[i] = fmt.Sprintf(`{"id":%q,%s,"username":%q,"first_name":"","last_name":"","display_name":""}`, id, createdAt, id)
			groups[i] = fmt.Sprintf(`{"id":%q,%s,"name":%q,"friendly_name":""}`, id, createdAt, id)
			members[i] = fmt.Sprintf(`{"user_id":%q,"user_group_id":%q}`, id, id)
		}
		databaseJson := fmt.Sprintf(
			`{"provider":"sqlite","version":%d,"tables":{"kv":[{"key":"imported","value":"v"}],"user_groups":[%s],"user_groups_users":[%s],"users":[%s]},"tableOrder":["users","user_groups"]}`,
			importResetTargetVersion, strings.Join(groups, ","), strings.Join(members, ","), strings.Join(users, ","),
		)

		// A damaged or malformed file is noticed before the existing data is gone
		require.Error(t, importDatabaseJson(t, db, databaseJson[:len(databaseJson)-1]))
		require.Error(t, importDatabaseJson(t, db, fmt.Sprintf(`{"version":%d,"tables":{"kv":[1]}}`, importResetTargetVersion)))
		require.Equal(t, []string{"existing"}, kvKeys())

		require.NoError(t, importDatabaseJson(t, db, databaseJson))
		require.Equal(t, []string{"imported"}, kvKeys())
		for _, table := range []string{"users", "user_groups", "user_groups_users"} {
			var count int64
			require.NoError(t, db.Table(table).Count(&count).Error)
			require.Equal(t, int64(insertBatchSize+1), count, table)
		}
	})
}

func TestLDAPClaimAttributesRoundTrip(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		user := model.User{Username: "directory", LdapID: new("ldap-id")}
		require.NoError(t, db.Create(&user).Error)
		snapshot := model.LDAPClaimAttributes{UserID: user.ID, Attributes: model.LDAPAttributes{"quota": "0012", "mailboxtemplate": "box"}}
		require.NoError(t, db.Create(&snapshot).Error)

		var buf strings.Builder
		require.NoError(t, NewExportService(db, nil, nil).exportDatabase(t.Context(), &buf))
		require.NoError(t, importDatabaseJson(t, db, buf.String()))
		var restored model.LDAPClaimAttributes
		require.NoError(t, db.First(&restored).Error)
		require.Equal(t, snapshot, restored)
	})
}
