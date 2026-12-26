package backup

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"gorm.io/gorm"

	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

// ExportService handles exporting Pocket ID data into a ZIP archive.
type ExportService struct {
	db      *gorm.DB
	storage storage.FileStorage
	actors  ActorsBackupProvider
}

// NewExportService creates a new ExportService.
//
// actors is used to back up the actor host's data, which is stored outside of the Pocket ID schema; when nil, the export does not include it.
func NewExportService(db *gorm.DB, storage storage.FileStorage, actors ActorsBackupProvider) *ExportService {
	return &ExportService{
		db:      db,
		storage: storage,
		actors:  actors,
	}
}

// ExportToZip performs the full export process and writes the ZIP data to the given writer.
func (s *ExportService) ExportToZip(ctx context.Context, w io.Writer) error {
	zipWriter := zip.NewWriter(w)

	// Add database.json
	jsonWriter, err := zipWriter.Create("database.json")
	if err != nil {
		return fmt.Errorf("failed to create database.json in zip: %w", err)
	}
	err = s.exportDatabase(ctx, jsonWriter)
	if err != nil {
		return fmt.Errorf("failed to export the database: %w", err)
	}

	// Add the actor host's data
	err = s.addActorsBackupToZip(ctx, zipWriter)
	if err != nil {
		return fmt.Errorf("error adding the actor host's data to the export zip: %w", err)
	}

	// Add uploaded files
	err = s.addUploadsToZip(ctx, zipWriter)
	if err != nil {
		return fmt.Errorf("error adding uploads to the export zip: %w", err)
	}

	err = zipWriter.Close()
	if err != nil {
		return fmt.Errorf("error closing the zip writer: %w", err)
	}

	return nil
}

// exportDatabase writes all tables as the database.json of an export
// It writes row by row, because the audit log alone can be larger than the memory
//
// Every table is read inside a single read transaction, so the dump is a consistent snapshot of one point in time
func (s *ExportService) exportDatabase(ctx context.Context, w io.Writer) error {
	return s.db.
		WithContext(ctx).
		Transaction(func(tx *gorm.DB) error {
			return exportDatabaseTx(tx, w)
		}, snapshotTxOptions(s.db.Name()))
}

// snapshotTxOptions returns the transaction options that give a read a consistent snapshot on the given database provider, without blocking concurrent writers
func snapshotTxOptions(provider string) *sql.TxOptions {
	opts := &sql.TxOptions{
		ReadOnly: true,
	}

	// Postgres defaults to read committed, which takes a new snapshot for every statement, so tables read later in the export would include writes that landed after it started
	// Repeatable read instead pins a single snapshot for the whole transaction
	// SQLite is left at the driver's default: in WAL mode (the one used by Pocket ID) a read transaction already sees one consistent snapshot, and the driver rejects nothing but also honors no other isolation level
	if provider == "postgres" {
		opts.Isolation = sql.LevelRepeatableRead
	}

	return opts
}

// exportDatabaseTx dumps every exported table using the given transaction
func exportDatabaseTx(tx *gorm.DB, w io.Writer) error {
	schema, err := utils.LoadDBSchemaTypes(tx)
	if err != nil {
		return fmt.Errorf("failed to load schema types: %w", err)
	}

	version, err := schemaVersion(tx)
	if err != nil {
		return err
	}

	// These tables need to be inserted in a specific order because of foreign key constraints
	// Not all tables are listed here, because not all tables are order-dependent
	tableOrder := []string{"users", "user_groups", "claim_mapping_policies", "clients", "oauth2_sessions", "apis", "api_permissions", "clients_allowed_apis", "clients_allowed_api_permissions"}
	tableOrderJSON, err := json.Marshal(tableOrder)
	if err != nil {
		return err
	}

	// Writing the ordered tables first lets the import read the file only once
	tables := slices.Clone(tableOrder)
	for table := range schema {
		// Skip internal tables and the actor host's own "francis_" tables
		if table == "storage" || utils.IsMigrationTable(table) || strings.HasPrefix(table, "francis_") || slices.Contains(tableOrder, table) {
			continue
		}
		tables = append(tables, table)
	}

	_, err = fmt.Fprintf(w, `{"provider":%q,"version":%d,"tableOrder":%s,"tables":{`, tx.Name(), version, tableOrderJSON)
	if err != nil {
		return err
	}
	separator := ""
	for _, table := range tables {
		dumped, err := dumpTable(tx, table, schema[table], separator, w)
		if err != nil {
			return err
		}
		if dumped {
			separator = ","
		}
	}
	_, err = io.WriteString(w, "}}")
	return err
}

func schemaVersion(tx *gorm.DB) (int64, error) {
	var version int64
	err := tx.Raw("SELECT MAX(version_id) FROM goose_db_version").Row().Scan(&version)
	if err != nil {
		return 0, fmt.Errorf("failed to query schema version: %w", err)
	}
	return version, nil
}

// dumpTable writes the separator and a table with all its rows as a member of a JSON object, or nothing if the table is empty
func dumpTable(tx *gorm.DB, table string, types utils.DBSchemaTableTypes, separator string, w io.Writer) (dumped bool, err error) {
	rows, err := tx.Raw("SELECT * FROM " + table).Rows()
	if err != nil {
		return false, fmt.Errorf("failed to read table %s: %w", table, err)
	}
	defer rows.Close()

	cols, _ := rows.Columns()
	if len(cols) != len(types) {
		// Should never happen...
		return false, fmt.Errorf("mismatched columns in table (%d) and schema (%d)", len(cols), len(types))
	}

	// Every row is scanned into the same values
	vals := getScanValuesForTable(cols, types)
	row := make(map[string]any, len(cols))
	for i, col := range cols {
		row[col] = vals[i]
	}

	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	prefix := fmt.Sprintf("%s%q:[", separator, table)
	for rows.Next() {
		err = rows.Scan(vals...)
		if err != nil {
			return false, fmt.Errorf("failed to scan row in table %s: %w", table, err)
		}

		_, err = io.WriteString(w, prefix)
		if err != nil {
			return false, err
		}
		err = encoder.Encode(row)
		if err != nil {
			return false, fmt.Errorf("failed to encode row in table %s: %w", table, err)
		}
		prefix = ","
		dumped = true
	}

	err = rows.Err()
	if err != nil || !dumped {
		return false, err
	}
	_, err = io.WriteString(w, "]")
	return true, err
}

func getScanValuesForTable(cols []string, types utils.DBSchemaTableTypes) []any {
	res := make([]any, len(cols))
	for i, col := range cols {
		// Store a pointer
		// Note: don't create a helper function for this switch, because it would return type "any" and mess everything up
		// If the column is nullable, we need a pointer to a pointer!
		switch types[col].ExportKind() {
		case utils.DBExportKindBool:
			var x bool
			if types[col].Nullable {
				res[i] = new(new(x))
			} else {
				res[i] = new(x)
			}
		case utils.DBExportKindBytes:
			var x []byte
			if types[col].Nullable {
				res[i] = new(new(x))
			} else {
				res[i] = new(x)
			}
		case utils.DBExportKindDateTime:
			var x datatype.DateTime
			if types[col].Nullable {
				res[i] = new(new(x))
			} else {
				res[i] = new(x)
			}
		case utils.DBExportKindInteger:
			var x int64
			if types[col].Nullable {
				res[i] = new(new(x))
			} else {
				res[i] = new(x)
			}
		case utils.DBExportKindString:
			var x string
			if types[col].Nullable {
				res[i] = new(new(x))
			} else {
				res[i] = new(x)
			}
		}
	}

	return res
}

// addActorsBackupToZip adds the actor host's data (actor state, alarms, and dead-lettered jobs) to the ZIP archive as a Francis backup stream
// That data lives in the actor host's own tables, so it's exported through Francis' own portable backup format instead
func (s *ExportService) addActorsBackupToZip(ctx context.Context, zipWriter *zip.Writer) error {
	if s.actors == nil {
		return nil
	}

	w, err := zipWriter.Create(ActorsBackupFileName)
	if err != nil {
		return fmt.Errorf("failed to create %s in zip: %w", ActorsBackupFileName, err)
	}

	err = s.actors.Backup(ctx, w)
	if err != nil {
		return fmt.Errorf("failed to back up the actor host's data: %w", err)
	}

	return nil
}

// addUploadsToZip adds all files from the storage to the ZIP archive under the "uploads/" directory
func (s *ExportService) addUploadsToZip(ctx context.Context, zipWriter *zip.Writer) error {
	return s.storage.Walk(ctx, "/", func(p storage.ObjectInfo) error {
		// The FIDO metadata is downloaded again after an import, and FIDO's terms of use don't allow passing it on
		if strings.HasPrefix(p.Path, storage.FidoMetadataPrefix+"/") {
			return nil
		}

		zipPath := path.Join("uploads", p.Path)

		w, err := zipWriter.Create(zipPath)
		if err != nil {
			return fmt.Errorf("failed to create zip entry for '%s': %w", zipPath, err)
		}

		f, _, err := s.storage.Open(ctx, p.Path)
		if err != nil {
			return fmt.Errorf("failed to open file '%s': %w", zipPath, err)
		}
		defer f.Close()

		_, err = io.Copy(w, f)
		if err != nil {
			return fmt.Errorf("failed to copy file '%s' into zip: %w", zipPath, err)
		}
		return nil
	})
}
