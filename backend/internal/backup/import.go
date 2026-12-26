package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/auditlogs"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// UnfinishedImportTable exists from the moment an import starts to replace the data until all of it is imported
// Pocket ID doesn't start while it exists, because the setup of an instance without users is open to whoever visits it first
const UnfinishedImportTable = "unfinished_import"

// ImportService handles importing Pocket ID data from an exported ZIP archive.
type ImportService struct {
	db      *gorm.DB
	storage storage.FileStorage
	actors  ActorsBackupProvider
}

// insertBatchSize keeps the values of a batch below the 32766 parameters SQLite allows for the widest table
const insertBatchSize = 200

type DatabaseExport struct {
	Provider   string                      `json:"provider"`
	Version    int64                       `json:"version"`
	Tables     map[string][]map[string]any `json:"tables"`
	TableOrder []string                    `json:"tableOrder"`
}

// NewImportService creates a new ImportService.
//
// actors is used to restore the actor host's data, which is stored outside of the Pocket ID schema - when nil, the actor host's existing data is left untouched.
func NewImportService(db *gorm.DB, storage storage.FileStorage, actors ActorsBackupProvider) *ImportService {
	return &ImportService{
		db:      db,
		storage: storage,
		actors:  actors,
	}
}

// ImportFromZip performs the full import process from the given ZIP reader.
func (s *ImportService) ImportFromZip(ctx context.Context, r *zip.Reader) error {
	dbData, err := processZipDatabaseJson(r.File)
	if err != nil {
		return err
	}

	// An export of Pocket ID v2 holds its data in a form this version can't read, and nothing may be replaced before that is known
	err = utils.CheckMigrationVersionSupported(dbData.Version)
	if err != nil {
		return fmt.Errorf("%w: import it with Pocket ID v2, then upgrade", err)
	}

	// The actor host's data is restored first because it's an atomic operation that validates its own preconditions, most importantly that no Pocket ID instance is still running
	// Restoring it before the Pocket ID schema is dropped means such a failure leaves the existing data untouched
	err = s.importActorsBackup(ctx, r.File)
	if err != nil {
		return err
	}

	err = s.ImportDatabase(ctx, dbData)
	if err != nil {
		return err
	}

	err = s.importUploads(ctx, r.File)
	if err != nil {
		return err
	}

	return nil
}

// importActorsBackup restores the actor host's data (actor state, alarms, and dead-lettered jobs) from the Francis backup stream in the ZIP archive.
func (s *ImportService) importActorsBackup(ctx context.Context, files []*zip.File) error {
	if s.actors == nil {
		return nil
	}

	var backupFile *zip.File
	for _, f := range files {
		if f.Name == ActorsBackupFileName {
			backupFile = f
			break
		}
	}
	if backupFile == nil {
		// Archives exported from an instance that uses a standalone actor runtime don't have that entry, in which case the existing data is left untouched
		slog.WarnContext(ctx, "The archive does not contain the actor host's data, which will be left unchanged", slog.String("file", ActorsBackupFileName))
		return nil
	}

	rc, err := backupFile.Open()
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", ActorsBackupFileName, err)
	}
	defer rc.Close()

	err = s.actors.Restore(ctx, rc)
	if err != nil {
		return fmt.Errorf("failed to restore the actor host's data: %w", err)
	}

	return nil
}

// ImportDatabase only imports the database data from the given DatabaseExport struct.
func (s *ImportService) ImportDatabase(ctx context.Context, dbData DatabaseExport) error {
	err := s.db.WithContext(ctx).Exec(`CREATE TABLE IF NOT EXISTS ` + UnfinishedImportTable + ` (id INTEGER)`).Error
	if err != nil {
		return fmt.Errorf("failed to mark the import as unfinished: %w", err)
	}

	err = s.resetSchema(ctx, dbData.Version)
	if err != nil {
		return err
	}

	err = s.insertData(dbData)
	if err != nil {
		return err
	}

	return nil
}

// processZipDatabaseJson extracts database.json from the ZIP archive
func processZipDatabaseJson(files []*zip.File) (dbData DatabaseExport, err error) {
	for _, f := range files {
		if f.Name == "database.json" {
			return parseDatabaseJsonStream(f)
		}
	}
	return dbData, errors.New("database.json not found in the ZIP file")
}

func parseDatabaseJsonStream(f *zip.File) (dbData DatabaseExport, err error) {
	rc, err := f.Open()
	if err != nil {
		return dbData, fmt.Errorf("failed to open database.json: %w", err)
	}
	defer rc.Close()

	err = json.NewDecoder(rc).Decode(&dbData)
	if err != nil {
		return dbData, fmt.Errorf("failed to decode database.json: %w", err)
	}

	return dbData, nil
}

// importUploads imports files from the uploads/ directory in the ZIP archive
func (s *ImportService) importUploads(ctx context.Context, files []*zip.File) error {
	const maxFileSize = 50 << 20 // 50 MiB
	const uploadsPrefix = "uploads/"

	for _, f := range files {
		if !strings.HasPrefix(f.Name, uploadsPrefix) {
			continue
		}

		if f.UncompressedSize64 > maxFileSize {
			return fmt.Errorf("file %s too large (%d bytes)", f.Name, f.UncompressedSize64)
		}

		targetPath := strings.TrimPrefix(f.Name, uploadsPrefix)
		if strings.HasSuffix(f.Name, "/") || targetPath == "" {
			continue // Skip directories
		}

		err := s.storage.DeleteAll(ctx, targetPath)
		if err != nil {
			return fmt.Errorf("failed to delete existing file %s: %w", targetPath, err)
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}

		buf, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return fmt.Errorf("read file %s: %w", f.Name, err)
		}

		err = s.storage.Save(ctx, targetPath, bytes.NewReader(buf))
		if err != nil {
			return fmt.Errorf("failed to save file %s: %w", targetPath, err)
		}
	}

	return nil
}

// resetSchema drops the existing Pocket ID schema and migrates it to the target version.
//
// It deliberately preserves the actor host's own tables (those with the "francis_" prefix): the actor host owns and migrates them, they are not part of a Pocket ID export, and dropping them here would break the actor host on the next startup.
func (s *ImportService) resetSchema(ctx context.Context, targetVersion int64) error {
	sqlDb, err := s.db.DB()
	if err != nil {
		return fmt.Errorf("failed to get sql.DB: %w", err)
	}

	// Drop the existing Pocket ID tables
	switch s.db.Name() {
	case "sqlite":
		err = dropPocketIDTablesSQLite(ctx, sqlDb)
	case "postgres":
		err = dropPocketIDTablesPostgres(ctx, sqlDb)
	default:
		err = fmt.Errorf("unsupported database dialect: %s", s.db.Name())
	}
	if err != nil {
		return fmt.Errorf("failed to drop existing schema: %w", err)
	}

	// Re-create the schema by migrating to the target version
	// The migration files manage their own foreign-key state where needed
	return utils.MigrateDatabaseTo(ctx, sqlDb, common.EnvConfig.DbProvider, targetVersion)
}

// dropPocketIDTablesSQLite drops every Pocket ID table (everything except the import marker, the actor host's "francis_" tables and SQLite's internal tables) on a single dedicated connection with foreign keys disabled.
// foreign_keys is a per-connection pragma, and DROP TABLE with it enabled performs an implicit DELETE that fires foreign-key cascades/triggers and can fail depending on the drop order, so pinning to one connection keeps enforcement off for every drop.
func dropPocketIDTablesSQLite(ctx context.Context, sqlDb *sql.DB) error {
	conn, err := sqlDb.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()

	_, err = conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF")
	if err != nil {
		return fmt.Errorf("failed to disable foreign keys: %w", err)
	}

	var tables []string
	rows, err := conn.QueryContext(ctx, `
		SELECT name
		FROM sqlite_master
		WHERE type = 'table'
			AND name NOT LIKE 'sqlite_%'
			AND name NOT LIKE 'francis_%'
			AND name <> $1`, UnfinishedImportTable)
	if err != nil {
		return fmt.Errorf("failed to list tables: %w", err)
	}
	for rows.Next() {
		var name string
		err = rows.Scan(&name)
		if err != nil {
			// We cannot defer as that would block the subsequent DROP queries
			//nolint:sqlclosecheck
			_ = rows.Close()
			return err
		}
		tables = append(tables, name)
	}
	err = errors.Join(rows.Err(), rows.Close())
	if err != nil {
		return err
	}

	for _, t := range tables {
		_, err = conn.ExecContext(ctx, `DROP TABLE IF EXISTS "`+t+`"`)
		if err != nil {
			return fmt.Errorf("failed to drop table %q: %w", t, err)
		}
	}

	return nil
}

// dropPocketIDTablesPostgres drops every Pocket ID table (everything except the import marker and the actor host's "francis_" tables)
// CASCADE removes dependent objects such as foreign keys.
func dropPocketIDTablesPostgres(ctx context.Context, sqlDb *sql.DB) error {
	var tables []string
	rows, err := sqlDb.QueryContext(ctx, `
		SELECT tablename
		FROM pg_tables
		WHERE schemaname = current_schema()
			AND tablename NOT LIKE 'francis_%'
			AND tablename <> $1`, UnfinishedImportTable)
	if err != nil {
		return fmt.Errorf("failed to list tables: %w", err)
	}
	for rows.Next() {
		var name string
		err = rows.Scan(&name)
		if err != nil {
			//nolint:sqlclosecheck
			_ = rows.Close()
			return err
		}
		tables = append(tables, name)
	}
	err = errors.Join(rows.Err(), rows.Close())
	if err != nil {
		return err
	}

	for _, t := range tables {
		_, err = sqlDb.ExecContext(ctx, `DROP TABLE IF EXISTS "`+t+`" CASCADE`)
		if err != nil {
			return fmt.Errorf("failed to drop table %q: %w", t, err)
		}
	}

	return nil
}

// insertData populates the DB with the imported data
func (s *ImportService) insertData(dbData DatabaseExport) error {
	schema, err := utils.LoadDBSchemaTypes(s.db)
	if err != nil {
		return fmt.Errorf("failed to load schema types: %w", err)
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		// Iterate through all tables
		// Some tables need to be processed in order
		tables := make([]string, 0, len(dbData.Tables))
		tables = append(tables, dbData.TableOrder...)

		for t := range dbData.Tables {
			// Skip tables already present where the order matters, the migration tables, and the actor host's own "francis_" tables in case they were included
			if slices.Contains(dbData.TableOrder, t) || utils.IsMigrationTable(t) || strings.HasPrefix(t, "francis_") {
				continue
			}
			tables = append(tables, t)
		}

		// Insert rows
		for _, table := range tables {
			rows := make([]map[string]any, 0, len(dbData.Tables[table]))
			for _, row := range dbData.Tables[table] {
				// The audit log stream's order and cursor only hold in the database that assigned them, so imported entries are numbered anew and the stream starts after them
				if table == "audit_logs" {
					delete(row, "stream_seq")
				}
				if table == "kv" && row["key"] == auditlogs.StreamCursorKey {
					continue
				}

				err = normalizeRowWithSchema(row, table, schema)
				if err != nil {
					return fmt.Errorf("failed to normalize row for table '%s': %w", table, err)
				}
				rows = append(rows, row)
			}
			for batch := range slices.Chunk(rows, insertBatchSize) {
				err = tx.Table(table).Create(batch).Error
				if err != nil {
					return fmt.Errorf("failed inserting into table '%s': %w", table, err)
				}
			}
		}

		// The marker goes away together with the arrival of the data
		err = tx.Exec(`DROP TABLE ` + UnfinishedImportTable).Error
		if err != nil {
			return fmt.Errorf("failed to mark the import as finished: %w", err)
		}
		return nil
	})
}

// normalizeRowWithSchema converts row values based on the DB schema
func normalizeRowWithSchema(row map[string]any, table string, schema utils.DBSchemaTypes) error {
	if schema[table] == nil {
		return fmt.Errorf("schema not found for table '%s'", table)
	}

	for col, val := range row {
		if val == nil {
			// If the value is nil, skip the column
			continue
		}

		colType := schema[table][col]

		switch colType.ExportKind() {
		case utils.DBExportKindDateTime:
			// Dates are stored as strings
			str, ok := val.(string)
			if !ok {
				return fmt.Errorf("value for column '%s/%s' was expected to be a string, but was '%T'", table, col, val)
			}
			d, err := datatype.DateTimeFromString(str)
			if err != nil {
				return fmt.Errorf("failed to decode value for column '%s/%s' as timestamp: %w", table, col, err)
			}
			row[col] = d

		case utils.DBExportKindBytes:
			// Binary data and jsonb data is stored in the file as base64-encoded string
			str, ok := val.(string)
			if !ok {
				return fmt.Errorf("value for column '%s/%s' was expected to be a string, but was '%T'", table, col, val)
			}
			b, err := base64.StdEncoding.DecodeString(str)
			if err != nil {
				return fmt.Errorf("failed to decode value for column '%s/%s' from base64: %w", table, col, err)
			}

			// For jsonb, we additionally cast to json.RawMessage
			if colType.Name == "jsonb" {
				row[col] = json.RawMessage(b)
			} else {
				row[col] = b
			}

		case utils.DBExportKindString, utils.DBExportKindBool, utils.DBExportKindInteger:
			// JSON decodes these values into types the database accepts as they are
		}
	}

	return nil
}
