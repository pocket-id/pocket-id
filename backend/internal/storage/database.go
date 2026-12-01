package storage

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"weak"

	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
)

var TypeDatabase = "database"

// storageRow is a file stored in the database
type storageRow struct {
	Path      string `gorm:"primaryKey"`
	Data      []byte
	Size      int64
	ModTime   datatype.DateTime
	CreatedAt datatype.DateTime
}

func (storageRow) TableName() string {
	return "storage"
}

type databaseStorage struct {
	db *gorm.DB

	// loaded holds a weak.Pointer[storageRow] by path for the files that readers still hold, so that the downloads of one file share a single copy in memory
	// One copy per download would let slow or many readers of a public file use up the memory
	loaded sync.Map
	// loading lets the readers that find a file not loaded wait for one load of it
	loading singleflight.Group
}

// sharedFile reads a loaded file and keeps the copy it shares with other readers alive
type sharedFile struct {
	*bytes.Reader

	row *storageRow
}

func (sharedFile) Close() error {
	return nil
}

// NewDatabaseStorage creates a new database storage provider
func NewDatabaseStorage(db *gorm.DB) (FileStorage, error) {
	if db == nil {
		return nil, errors.New("database connection is required")
	}
	return &databaseStorage{db: db}, nil
}

func (s *databaseStorage) Type() string {
	return TypeDatabase
}

func (s *databaseStorage) Close() error {
	return nil
}

func (s *databaseStorage) Save(ctx context.Context, relativePath string, data io.Reader) error {
	// Normalize the path
	relativePath = filepath.ToSlash(filepath.Clean(relativePath))

	// Read all data into memory
	b, err := io.ReadAll(data)
	if err != nil {
		return fmt.Errorf("failed to read data: %w", err)
	}

	now := datatype.DateTime(time.Now())
	storage := storageRow{
		Path:      relativePath,
		Data:      b,
		Size:      int64(len(b)),
		ModTime:   now,
		CreatedAt: now,
	}

	// Use upsert: insert or update on conflict
	result := s.db.
		WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "path"}},
			DoUpdates: clause.AssignmentColumns([]string{"data", "size", "mod_time"}),
		}).
		Create(&storage)

	if result.Error != nil {
		return fmt.Errorf("failed to save file to database: %w", result.Error)
	}

	// The size and the time in seconds can't tell this version from one saved a moment ago, so the next reader loads it
	s.loaded.Delete(relativePath)

	return nil
}

func (s *databaseStorage) Open(ctx context.Context, relativePath string) (io.ReadCloser, int64, error) {
	relativePath = filepath.ToSlash(filepath.Clean(relativePath))

	// Look up the version of the file without its data
	var current storageRow
	err := s.db.
		WithContext(ctx).
		Select("size", "mod_time").
		Where("path = ?", relativePath).
		First(&current).
		Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, 0, os.ErrNotExist
	}
	if err != nil {
		return nil, 0, fmt.Errorf("failed to read file from database: %w", err)
	}

	// Load the file unless other readers hold this version of it, which another replica may have replaced
	// The load is shared, so it goes on when the reader that started it gives up
	loaded, err, _ := s.loading.Do(relativePath, func() (any, error) {
		held, _ := s.loaded.Load(relativePath)
		pointer, _ := held.(weak.Pointer[storageRow])
		row := pointer.Value()
		if row != nil && row.Size == current.Size && row.ModTime.ToTime().Equal(current.ModTime.ToTime()) {
			return row, nil
		}

		row = &storageRow{}
		err := s.db.
			WithContext(context.WithoutCancel(ctx)).
			Where("path = ?", relativePath).
			First(row).
			Error
		if err != nil {
			return nil, err
		}

		// Forget the path again once no reader holds this copy any more
		pointer = weak.Make(row)
		s.loaded.Store(relativePath, pointer)
		runtime.AddCleanup(row, func(path string) {
			s.loaded.CompareAndDelete(path, pointer)
		}, relativePath)
		return row, nil
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, 0, os.ErrNotExist
	}
	if err != nil {
		return nil, 0, fmt.Errorf("failed to read file from database: %w", err)
	}

	row := loaded.(*storageRow) //nolint:forcetypeassert // The function above only returns a *storageRow
	return sharedFile{Reader: bytes.NewReader(row.Data), row: row}, row.Size, nil
}

func (s *databaseStorage) OpenRange(ctx context.Context, relativePath string, offset, length int64) (io.ReadCloser, error) {
	relativePath = filepath.ToSlash(filepath.Clean(relativePath))

	// Let the database cut the range out, so a large file isn't loaded for a few of its bytes
	// Both functions count from 1
	query := "SELECT substr(data, ?, ?) FROM storage WHERE path = ?"
	if s.db.Name() == "postgres" {
		query = "SELECT substring(data from ?::int for ?::int) FROM storage WHERE path = ?"
	}

	var data []byte
	err := s.db.WithContext(ctx).Raw(query, offset+1, length, relativePath).Row().Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, os.ErrNotExist
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read file from database: %w", err)
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func (s *databaseStorage) Delete(ctx context.Context, relativePath string) error {
	relativePath = filepath.ToSlash(filepath.Clean(relativePath))

	result := s.db.
		WithContext(ctx).
		Where("path = ?", relativePath).
		Delete(&storageRow{})
	if result.Error != nil {
		return fmt.Errorf("failed to delete file from database: %w", result.Error)
	}

	return nil
}

func (s *databaseStorage) DeleteAll(ctx context.Context, prefix string) error {
	prefix = filepath.ToSlash(filepath.Clean(prefix))

	// If empty prefix, delete all
	if isRootPath(prefix) {
		result := s.db.
			WithContext(ctx).
			Where("1 = 1"). // Delete everything
			Delete(&storageRow{})
		if result.Error != nil {
			return fmt.Errorf("failed to delete all files from database: %w", result.Error)
		}
		return nil
	}

	// Ensure prefix ends with / for proper prefix matching
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	query := s.db.WithContext(ctx)
	query = addPathPrefixClause(s.db.Name(), query, prefix)
	result := query.Delete(&storageRow{})
	if result.Error != nil {
		return fmt.Errorf("failed to delete files with prefix '%s' from database: %w", prefix, result.Error)
	}

	return nil
}

func (s *databaseStorage) List(ctx context.Context, prefix string) ([]ObjectInfo, error) {
	prefix = filepath.ToSlash(filepath.Clean(prefix))

	var storageItems []storageRow
	query := s.db.WithContext(ctx)

	if !isRootPath(prefix) {
		// Ensure prefix matching
		if !strings.HasSuffix(prefix, "/") {
			prefix += "/"
		}
		query = addPathPrefixClause(s.db.Name(), query, prefix)
	}

	result := query.
		Select("path", "size", "mod_time").
		Find(&storageItems)
	if result.Error != nil {
		return nil, fmt.Errorf("failed to list files from database: %w", result.Error)
	}

	objects := make([]ObjectInfo, 0, len(storageItems))
	for _, item := range storageItems {
		// Filter out directory-like paths (those that contain additional slashes after the prefix)
		relativePath := strings.TrimPrefix(item.Path, prefix)
		if strings.ContainsRune(relativePath, '/') {
			continue
		}

		objects = append(objects, ObjectInfo{
			Path:    item.Path,
			Size:    item.Size,
			ModTime: time.Time(item.ModTime),
		})
	}

	return objects, nil
}

func (s *databaseStorage) Walk(ctx context.Context, root string, fn func(ObjectInfo) error) error {
	root = filepath.ToSlash(filepath.Clean(root))

	var storageItems []storageRow
	query := s.db.WithContext(ctx)

	if !isRootPath(root) {
		// Ensure root matching
		if !strings.HasSuffix(root, "/") {
			root += "/"
		}
		query = addPathPrefixClause(s.db.Name(), query, root)
	}

	result := query.
		Select("path", "size", "mod_time").
		Find(&storageItems)
	if result.Error != nil {
		return fmt.Errorf("failed to walk files from database: %w", result.Error)
	}

	for _, item := range storageItems {
		err := fn(ObjectInfo{
			Path:    item.Path,
			Size:    item.Size,
			ModTime: time.Time(item.ModTime),
		})
		if err != nil {
			return err
		}
	}

	return nil
}

func isRootPath(path string) bool {
	return path == "" || path == "/" || path == "."
}

func addPathPrefixClause(dialect string, query *gorm.DB, prefix string) *gorm.DB {
	// In SQLite, we use "GLOB" which can use the index
	switch dialect {
	case "sqlite":
		return query.Where("path GLOB ?", prefix+"*")
	case "postgres":
		return query.Where("path LIKE ?", prefix+"%")
	default:
		// Indicates a development-time error
		panic(fmt.Errorf("unsupported database dialect: %s", dialect))
	}
}
