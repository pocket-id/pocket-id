package bootstrap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cenkalti/backoff/v7"
	sqlinstrument "github.com/italypaleale/go-sql-utils/instrument"
	postgresinstrument "github.com/italypaleale/go-sql-utils/instrument/postgres"
	sqliteinstrument "github.com/italypaleale/go-sql-utils/instrument/sqlite"
	sqlitekit "github.com/italypaleale/go-sql-utils/sqlite"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/libtnb/sqlite"
	"github.com/pressly/goose/v3/lock"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormLogger "gorm.io/gorm/logger"
	gormMetrics "gorm.io/plugin/opentelemetry/metrics"

	"github.com/pocket-id/pocket-id/backend/internal/backup"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// Records whether the SQLite database was found on a networked filesystem
// It's always false when using Postgres
var sqliteOnNetworkedFilesystem bool

func NewDatabase(ctx context.Context) (db *gorm.DB, pg *pgxpool.Pool, err error) {
	db, pg, err = ConnectDatabase(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to connect to database: %w", err)
	}
	sqlDb, err := db.DB()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get sql.DB: %w", err)
	}

	err = migrateDatabase(ctx, sqlDb)
	if err != nil {
		return nil, nil, err
	}

	return db, pg, nil
}

// waitForDatabase waits until Postgres answers, so a server started during a database outage becomes ready when the outage ends
// Exiting instead would make the container restart, and each restart makes the next one wait longer, so the instance would stay down well after the database is back
// Wrong credentials and a missing database fail at once, since waiting can't fix them
func waitForDatabase(ctx context.Context) error {
	if common.EnvConfig.DbProvider != common.DbProviderPostgres {
		return nil
	}

	// The pool parser accepts the pool settings in the connection string, which Postgres would reject as unknown parameters
	poolCfg, err := pgxpool.ParseConfig(common.EnvConfig.DbConnectionString)
	if err != nil {
		return fmt.Errorf("failed to parse Postgres connection string: %w", err)
	}

	// Retry until the context ends, at most 5 seconds apart, so the instance follows the database back quickly
	b := backoff.NewExponentialBackOff()
	b.MaxInterval = 5 * time.Second
	_, err = backoff.Retry(ctx, func() (struct{}, error) {
		attemptCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		conn, err := pgx.ConnectConfig(attemptCtx, poolCfg.ConnConfig)
		if err == nil {
			// PgBouncer accepts connections while Postgres is down, so only an answered query shows that Postgres is back
			err = conn.Ping(attemptCtx)
			_ = conn.Close(attemptCtx)
		}
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && isPermanentConnectError(pgErr.Code) {
			return struct{}{}, backoff.Permanent(err)
		}
		return struct{}{}, err
	},
		backoff.WithBackOff(b),
		backoff.WithMaxElapsedTime(0),
		backoff.WithNotify(func(err error, next time.Duration) {
			slog.WarnContext(ctx, "Waiting for the database to accept connections", slog.Any("error", err), slog.Duration("retryIn", next))
		}),
	)
	return err
}

func isPermanentConnectError(code string) bool {
	switch code {
	case pgerrcode.InvalidAuthorizationSpecification, pgerrcode.InvalidPassword, pgerrcode.InvalidCatalogName:
		return true
	default:
		return false
	}
}

// migrateDatabase brings the database to the schema of this version
// Replicas that start together take turns, so one changes the schema while the others wait and then find nothing left to do
func migrateDatabase(ctx context.Context, sqlDb *sql.DB) error {
	// A failed import leaves an empty or missing schema, on which the first visitor could set up their own admin account
	unfinishedImport, err := utils.TableExists(ctx, sqlDb, common.EnvConfig.DbProvider, backup.UnfinishedImportTable)
	if err != nil {
		return err
	}
	if unfinishedImport {
		return errors.New("the last import didn't finish, so the database is incomplete: run the import again or restore a backup of the database")
	}

	// SQLite needs no lock, since only one Pocket ID instance can use its file
	if common.EnvConfig.DbProvider == common.DbProviderPostgres {
		locker, err := lock.NewPostgresTableLocker()
		if err != nil {
			return fmt.Errorf("failed to create the migration lock: %w", err)
		}
		err = locker.Lock(ctx, sqlDb)
		if err != nil {
			return fmt.Errorf("failed to acquire the migration lock: %w", err)
		}
		defer func() {
			_ = locker.Unlock(ctx, sqlDb)
		}()
	}

	// A database of Pocket ID v1 or v2 is upgraded by a separate tool before the migrations of v3 can run
	err = upgradeLegacyDatabase(ctx, sqlDb)
	if err != nil {
		return err
	}

	err = utils.MigrateDatabase(ctx, sqlDb, common.EnvConfig.DbProvider)
	if err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}
	return nil
}

func ConnectDatabase(ctx context.Context) (db *gorm.DB, pg *pgxpool.Pool, err error) {
	var dialector gorm.Dialector

	// Choose the correct database provider
	switch common.EnvConfig.DbProvider {
	case common.DbProviderSqlite:
		if common.EnvConfig.DbConnectionString == "" {
			return nil, nil, errors.New("missing required env var 'DB_CONNECTION_STRING' for SQLite database")
		}

		// The connector validates the connection string and performs the filesystem setup SQLite needs: it creates the database and temporary directories
		// It also warns when the database lives on a networked filesystem, which is unsupported
		connString := common.EnvConfig.SqliteConnString("pocket-id.db")
		connector, err := sqlitekit.NewConnector(sqlitekit.ConnectOpts{
			ConnString: addSqliteDatetimeParams(connString),
			Logger:     slog.Default(),
		})
		if err != nil {
			return nil, nil, err
		}

		// SQLite only reports "unable to open database file" when it can't write to the database folder, which a container user that doesn't own the mounted folder easily runs into
		err = checkSqliteDirWritable(connString)
		if err != nil {
			return nil, nil, err
		}

		// Detect whether the database lives on a networked filesystem to show a warning in the admin UI
		sqliteOnNetworkedFilesystem = connector.IsNetworked()

		// We open the connection ourselves, rather than letting Gorm do it, so it goes through the instrumented driver
		// It also caps in-memory databases to a single connection, which they need to see the whole data
		sqliteDB, err := sqliteinstrument.Open(connector, sqlInstrumentOptions())
		if err != nil {
			return nil, nil, fmt.Errorf("failed to open SQLite database: %w", err)
		}

		// The default of 2 idle connections closes and reopens the file on every burst of parallel requests, each time running the pragmas and parsing the schema again
		sqliteDB.SetMaxIdleConns(8)

		dialector = sqlite.New(sqlite.Config{Conn: sqliteDB})
	case common.DbProviderPostgres:
		if common.EnvConfig.DbConnectionString == "" {
			return nil, nil, errors.New("missing required env var 'DB_CONNECTION_STRING' for Postgres database")
		}

		// We need a pgxpool object for francis, so we open this as a pgxpool...
		poolCfg, err := pgxpool.ParseConfig(common.EnvConfig.DbConnectionString)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to parse Postgres connection string: %w", err)
		}

		// ...with the instrumented tracer attached, chaining any tracer the connection string may have configured
		poolCfg.ConnConfig.Tracer = postgresinstrument.NewTracer(sqlInstrumentOptions(), poolCfg.ConnConfig.Tracer)

		pg, err = pgxpool.NewWithConfig(ctx, poolCfg)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create Postgres pool: %w", err)
		}

		// Test it with a ping
		pingCtx, pingCancel := context.WithTimeout(ctx, 10*time.Second)
		defer pingCancel()
		err = pg.Ping(pingCtx)
		if err != nil {
			pg.Close()
			return nil, nil, fmt.Errorf("failed to ping Postgres database: %w", err)
		}

		// ...then create the dialector by adapting it to *sql.DB
		dialector = postgres.New(postgres.Config{
			Conn: stdlib.OpenDBFromPool(pg),
		})
	default:
		return nil, nil, fmt.Errorf("unsupported database provider: %s", common.EnvConfig.DbProvider)
	}

	// Try connecting up to 3 times
	for i := 1; i <= 3; i++ {
		db, err = gorm.Open(dialector, &gorm.Config{
			TranslateError: true,
			// Disable logging in Gorm because the driver itself is instrumented
			Logger: gormLogger.Discard,
		})
		if err == nil {
			slog.Info("Connected to database", slog.String("provider", string(common.EnvConfig.DbProvider)))

			conn, err := db.DB()
			if err != nil {
				if pg != nil {
					pg.Close()
				}
				return nil, nil, fmt.Errorf("failed to get *sql.DB connection from Gorm: %w", err)
			}

			// Report the metrics for the connection pool
			// Gorm's OpenTelemetry plugin is not used for this: it would wrap every statement span the instrumentation already emits in a second span
			gormMetrics.ReportDBStatsMetrics(conn)

			return db, pg, nil
		}

		// If we're here, the connection failed
		slog.Warn("Failed to connect to database, will retry in 3s", slog.Int("attempt", i), slog.String("provider", string(common.EnvConfig.DbProvider)), slog.Any("error", err))
		time.Sleep(3 * time.Second)
	}

	slog.Error("Failed to connect to database after 3 attempts", slog.String("provider", string(common.EnvConfig.DbProvider)), slog.Any("error", err))

	if pg != nil {
		pg.Close()
	}

	return nil, nil, err
}

// checkSqliteDirWritable returns an error naming the user Pocket ID runs as when it can't create files in the folder of the SQLite database
func checkSqliteDirWritable(connString string) error {
	_, dbPath, isMemoryDB, _, err := sqlitekit.ParseConnectionString(connString, slog.New(slog.DiscardHandler))
	if err != nil || isMemoryDB {
		return err
	}

	// Creating a file is the only reliable check, since permission bits don't account for read-only mounts or ACLs
	dir := filepath.Dir(dbPath)
	f, err := os.CreateTemp(dir, ".write-check-*")
	if err != nil {
		return fmt.Errorf("the SQLite database folder %s isn't writable by user %d:%d, so change its owner to that user or run Pocket ID as the folder's owner: %w", dir, os.Getuid(), os.Getgid(), err)
	}
	_ = f.Close()
	_ = os.Remove(f.Name())
	return nil
}

// sqlInstrumentOptions returns the instrumentation applied to the database connection, shared by both providers
// This enables tracing in addition to logs
func sqlInstrumentOptions() *sqlinstrument.Options {
	return &sqlinstrument.Options{
		Log: slog.Default().With("scope", "sql"),
		// Logging every statement is only useful while debugging, and the instrumentation drops the records anyway unless the logger is at debug level
		QueryLog: common.EnvConfig.LogLevel == "debug",
		// Query parameter values can contain sensitive data, so they are optional and disabled by default
		IncludeParameters: common.EnvConfig.LogQueryArgs,
		// Slow statements are worth a warning at any log level
		SlowThreshold: 250 * time.Millisecond,
	}
}

// addSqliteDatetimeParams adds the datetime parameters to a SQLite connection string, leaving any the user set explicitly alone.
func addSqliteDatetimeParams(connString string) string {
	// sqliteDatetimeParams are the DSN parameters the Gorm SQLite driver injects when it opens the connection itself.
	// Pocket ID opens the connection instead, to instrument it, so they have to be set here or modernc.org/sqlite stops returning time.Time for datetime columns.
	// See injectDSNParams in github.com/libtnb/sqlite.
	var sqliteDatetimeParams = map[string]string{
		"_texttotime":  "1",
		"_inttotime":   "1",
		"_time_format": "sqlite",
	}

	path, rawQuery, _ := strings.Cut(connString, "?")
	if path == "" {
		// Return the connection string so the driver reports an error
		return connString
	}

	qs, err := url.ParseQuery(rawQuery)
	if err != nil {
		// Return the connection string so the driver reports an error
		return connString
	}

	for k, v := range sqliteDatetimeParams {
		if len(qs[k]) == 0 {
			qs.Set(k, v)
		}
	}

	return path + "?" + qs.Encode()
}
