package bootstrap

import (
	"archive/zip"
	"bytes"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/pressly/goose/v3/lock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/backup"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

// TestSqlInstrumentOptions covers the wiring that makes the instrumentation on the connection the single source of SQL logs.
// Gorm is silent, so anything not enabled here is not logged by anyone.
func TestSqlInstrumentOptions(t *testing.T) {
	prevConfig := common.EnvConfig
	t.Cleanup(func() {
		common.EnvConfig = prevConfig
	})

	t.Run("statements are logged at debug level", func(t *testing.T) {
		common.EnvConfig.LogLevel = "debug"

		opts := sqlInstrumentOptions()
		assert.True(t, opts.QueryLoggingEnabled(), "statements must be logged at debug level")
		assert.NotNil(t, opts.Logger(), "a logger is required for any statement log to be emitted")
	})

	t.Run("statements are not logged at other levels", func(t *testing.T) {
		for _, level := range []string{"info", "warn", "error"} {
			common.EnvConfig.LogLevel = level

			assert.Falsef(t, sqlInstrumentOptions().QueryLoggingEnabled(), "statements must not be logged at %s level", level)
		}
	})

	t.Run("slow statements are reported at every level", func(t *testing.T) {
		for _, level := range []string{"debug", "info", "warn", "error"} {
			common.EnvConfig.LogLevel = level

			assert.Equalf(t, 250*time.Millisecond, sqlInstrumentOptions().SlowQueryThreshold(), "slow statements must be reported at %s level", level)
		}
	})

	t.Run("query parameters are omitted unless LOG_QUERY_ARGS is set", func(t *testing.T) {
		common.EnvConfig.LogLevel = "debug"
		common.EnvConfig.LogQueryArgs = false

		assert.False(t, sqlInstrumentOptions().QueryParametersIncluded(), "parameter values must not be included by default, not even at debug level")
	})

	t.Run("query parameters are included when LOG_QUERY_ARGS is set", func(t *testing.T) {
		// The option is independent of the log level, because it also controls whether parameters are attached to trace spans
		for _, level := range []string{"debug", "info", "warn", "error"} {
			common.EnvConfig.LogLevel = level
			common.EnvConfig.LogQueryArgs = true

			assert.Truef(t, sqlInstrumentOptions().QueryParametersIncluded(), "parameter values must be included at %s level", level)
		}
	})
}

func TestAddSqliteDatetimeParams(t *testing.T) {
	tests := []struct {
		name       string
		connString string
		want       url.Values
	}{
		{
			name:       "adds all params to a bare path",
			connString: "data/pocket-id.db",
			want: url.Values{
				"_texttotime":  {"1"},
				"_inttotime":   {"1"},
				"_time_format": {"sqlite"},
			},
		},
		{
			name:       "preserves existing query string params",
			connString: "file:data/pocket-id.db?_pragma=journal_mode(WAL)&_txlock=immediate",
			want: url.Values{
				"_pragma":      {"journal_mode(WAL)"},
				"_txlock":      {"immediate"},
				"_texttotime":  {"1"},
				"_inttotime":   {"1"},
				"_time_format": {"sqlite"},
			},
		},
		{
			name:       "does not override params set explicitly",
			connString: "file:data/pocket-id.db?_time_format=unix&_inttotime=0",
			want: url.Values{
				"_texttotime":  {"1"},
				"_inttotime":   {"0"},
				"_time_format": {"unix"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := addSqliteDatetimeParams(tt.connString)

			path, rawQuery, found := strings.Cut(got, "?")
			require.True(t, found, "result is missing a query string")

			expectedPath, _, _ := strings.Cut(tt.connString, "?")
			assert.Equal(t, expectedPath, path, "path was modified")

			qs, err := url.ParseQuery(rawQuery)
			require.NoError(t, err)
			assert.Equal(t, tt.want, qs)
		})
	}

	t.Run("returns an empty connection string untouched", func(t *testing.T) {
		assert.Empty(t, addSqliteDatetimeParams(""))
	})
}

func TestCheckSqliteDirWritable(t *testing.T) {
	t.Run("writable folder", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, checkSqliteDirWritable(filepath.Join(dir, "pocket-id.db")))

		// The probe file must not be left behind
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		assert.Empty(t, entries)
	})

	t.Run("read-only folder", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows ignores the permission bits of folders")
		}
		if os.Getuid() == 0 {
			t.Skip("root can write to any folder")
		}

		dir := t.TempDir()
		require.NoError(t, os.Chmod(dir, 0o500))
		t.Cleanup(func() {
			_ = os.Chmod(dir, 0o700)
		})

		err := checkSqliteDirWritable(filepath.Join(dir, "pocket-id.db"))
		require.Error(t, err)
		assert.Contains(t, err.Error(), dir)
	})
}

// TestConnectDatabaseSqlite checks that the connection Pocket ID now opens itself, so it can be instrumented, still behaves like the one Gorm used to open for us.
// The datetime parameters are the part at risk: without them modernc.org/sqlite returns strings, not time.Time, for datetime columns.
//
// This is the only test that may call ConnectDatabase: registering the custom SQLite functions a second time panics, so the function can only run once per process.
func TestConnectDatabaseSqlite(t *testing.T) {
	prevConfig := common.EnvConfig
	t.Cleanup(func() {
		common.EnvConfig = prevConfig
	})

	common.EnvConfig.DbProvider = common.DbProviderSqlite
	common.EnvConfig.DbConnectionString = "file:test-connect-database?mode=memory"

	db, pg, err := ConnectDatabase(t.Context())
	require.NoError(t, err, "Failed to connect to database")
	require.Nil(t, pg, "Postgres pool must be nil for SQLite")

	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})

	t.Run("datetime columns round-trip as time.Time", func(t *testing.T) {
		type record struct {
			ID        string `gorm:"primaryKey"`
			CreatedAt time.Time
		}

		err := db.AutoMigrate(&record{})
		require.NoError(t, err, "Failed to migrate the test table")

		created := time.Now().UTC().Truncate(time.Second)
		err = db.Create(&record{ID: "1", CreatedAt: created}).Error
		require.NoError(t, err)

		var got record
		err = db.First(&got, "id = ?", "1").Error
		require.NoError(t, err)
		assert.True(t, created.Equal(got.CreatedAt), "expected %v, got %v", created, got.CreatedAt)
	})

	t.Run("foreign keys are enabled", func(t *testing.T) {
		var foreignKeys int
		err := sqlDB.QueryRowContext(t.Context(), "PRAGMA foreign_keys").Scan(&foreignKeys)
		require.NoError(t, err)
		assert.Equal(t, 1, foreignKeys)
	})

	t.Run("in-memory databases are capped at one connection", func(t *testing.T) {
		// In-memory databases only see the whole data through a single connection
		assert.Equal(t, 1, sqlDB.Stats().MaxOpenConnections)
	})
}

func TestMigrateDatabaseRefusesAnUnfinishedImport(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		sqlDb, err := db.DB()
		require.NoError(t, err)
		importTables := func(tables string) error {
			var archive bytes.Buffer
			zipWriter := zip.NewWriter(&archive)
			databaseJson, err := zipWriter.Create("database.json")
			require.NoError(t, err)
			_, err = databaseJson.Write([]byte(`{"version":20261114130000,"tables":` + tables + `}`))
			require.NoError(t, err)
			require.NoError(t, zipWriter.Close())
			zipReader, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
			require.NoError(t, err)
			return backup.NewImportService(db, nil, nil).ImportFromZip(t.Context(), zipReader)
		}

		// The archive fails only after the existing data is gone
		require.Error(t, importTables(`{"users":[{"unknown_column":true}]}`))
		require.ErrorContains(t, migrateDatabase(t.Context(), sqlDb), "the last import didn't finish")

		require.NoError(t, importTables("{}"))
		require.NoError(t, migrateDatabase(t.Context(), sqlDb))
	})
}

func TestMigrateDatabaseWaitsForAnotherReplica(t *testing.T) {
	db := testutils.NewPostgresDatabaseForTest(t)
	sqlDb, err := db.DB()
	require.NoError(t, err)
	previousProvider := common.EnvConfig.DbProvider
	common.EnvConfig.DbProvider = common.DbProviderPostgres
	t.Cleanup(func() {
		common.EnvConfig.DbProvider = previousProvider
	})

	// Another replica holds the lock while it upgrades a legacy database
	_, err = sqlDb.ExecContext(t.Context(), `CREATE TABLE schema_migrations (version bigint)`)
	require.NoError(t, err)
	other, err := lock.NewPostgresTableLocker()
	require.NoError(t, err)
	require.NoError(t, other.Lock(t.Context(), sqlDb))

	done := make(chan error, 1)
	go func() {
		done <- migrateDatabase(t.Context(), sqlDb)
	}()
	select {
	case err = <-done:
		t.Fatalf("returned while another replica held the migration lock: %v", err)
	case <-time.After(time.Second):
	}

	// Once the other replica finished the upgrade, this one must find nothing left to do instead of running the tool again
	_, err = sqlDb.ExecContext(t.Context(), `DROP TABLE schema_migrations`)
	require.NoError(t, err)
	require.NoError(t, other.Unlock(t.Context(), sqlDb))
	require.NoError(t, <-done)
}

func TestWaitForDatabase(t *testing.T) {
	// The helper skips the test without a Postgres server, like every Postgres test
	testutils.NewPostgresDatabaseForTest(t)
	serverURL, err := url.Parse(os.Getenv("POCKET_ID_TEST_POSTGRES_URL"))
	require.NoError(t, err)
	previousProvider, previousConnString := common.EnvConfig.DbProvider, common.EnvConfig.DbConnectionString
	common.EnvConfig.DbProvider = common.DbProviderPostgres
	t.Cleanup(func() {
		common.EnvConfig.DbProvider, common.EnvConfig.DbConnectionString = previousProvider, previousConnString
	})

	t.Run("waits until the database is back", func(t *testing.T) {
		// A proxy in front of the server drops every connection until the outage ends
		var back atomic.Bool
		listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
		require.NoError(t, err)
		t.Cleanup(func() { _ = listener.Close() })
		go func() {
			for {
				client, err := listener.Accept()
				if err != nil {
					return
				}
				if !back.Load() {
					_ = client.Close()
					continue
				}
				server, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", serverURL.Host)
				if err != nil {
					_ = client.Close()
					continue
				}
				go func() { _, _ = io.Copy(server, client); _ = server.Close() }()
				go func() { _, _ = io.Copy(client, server); _ = client.Close() }()
			}
		}()
		proxied := *serverURL
		proxied.Host = listener.Addr().String()
		common.EnvConfig.DbConnectionString = proxied.String()

		// The instance keeps waiting during the outage instead of exiting
		done := make(chan error, 1)
		go func() {
			done <- waitForDatabase(t.Context())
		}()
		select {
		case err = <-done:
			t.Fatalf("returned while the database was unreachable: %v", err)
		case <-time.After(time.Second):
		}

		// It connects soon after the database is back
		back.Store(true)
		select {
		case err = <-done:
			require.NoError(t, err)
		case <-time.After(10 * time.Second):
			t.Fatal("still waiting 10 s after the database came back")
		}
	})

	t.Run("waits while a pooler accepts connections without reaching the database", func(t *testing.T) {
		// Like PgBouncer during an outage, the pooler completes the login and only fails the first query
		var back atomic.Bool
		var rejected atomic.Int32
		listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
		require.NoError(t, err)
		t.Cleanup(func() { _ = listener.Close() })
		go func() {
			for {
				client, err := listener.Accept()
				if err != nil {
					return
				}
				pooler := pgproto3.NewBackend(client, client)
				_, err = pooler.ReceiveStartupMessage()
				if err != nil {
					_ = client.Close()
					continue
				}
				pooler.Send(&pgproto3.AuthenticationOk{})
				pooler.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				_ = pooler.Flush()

				_, _ = pooler.Receive()
				if back.Load() {
					pooler.Send(&pgproto3.EmptyQueryResponse{})
				} else {
					rejected.Add(1)
					pooler.Send(&pgproto3.ErrorResponse{Severity: "FATAL", Code: pgerrcode.ProtocolViolation, Message: "server login has been failing"})
				}
				pooler.Send(&pgproto3.ReadyForQuery{TxStatus: 'I'})
				_ = pooler.Flush()
				_ = client.Close()
			}
		}()
		common.EnvConfig.DbConnectionString = "postgres://postgres@" + listener.Addr().String() + "/postgres?sslmode=disable"

		done := make(chan error, 1)
		go func() {
			done <- waitForDatabase(t.Context())
		}()
		require.Eventually(t, func() bool { return rejected.Load() >= 2 }, 10*time.Second, 10*time.Millisecond)
		back.Store(true)
		require.NoError(t, <-done)
	})

	t.Run("fails at once with a wrong password", func(t *testing.T) {
		wrong := *serverURL
		wrong.User = url.UserPassword(serverURL.User.Username(), "wrong-password")
		common.EnvConfig.DbConnectionString = wrong.String()

		start := time.Now()
		require.Error(t, waitForDatabase(t.Context()))
		assert.Less(t, time.Since(start), 5*time.Second)
	})
}
