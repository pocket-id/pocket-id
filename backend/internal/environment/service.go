package environment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

const (
	versionTTL      = 15 * time.Minute
	versionCheckURL = "https://api.github.com/repos/pocket-id/pocket-id/releases/latest"
	// latestVersionKey is the kv row that shares the latest release between replicas, so the cluster asks GitHub once per TTL
	latestVersionKey = "latest_version"
)

// latestVersion is the latest release GitHub reported, stored as JSON in the kv row
type latestVersion struct {
	Version   string    `json:"version"`
	FetchedAt time.Time `json:"fetchedAt"`
}

// warning identifies a problem with this instance that admins should fix, and the frontend shows the message for it
type warning string

const (
	// warningSQLiteOnNetworkedFilesystem means the SQLite database is on a networked filesystem, which is unsupported and can corrupt it
	warningSQLiteOnNetworkedFilesystem warning = "sqlite-on-networked-filesystem"

	// warningDatabaseMigratedByNewerVersion means a newer Pocket ID version migrated the database, so this one runs on a newer schema
	warningDatabaseMigratedByNewerVersion warning = "database-migrated-by-newer-version"
)

type Service struct {
	db         *gorm.DB
	httpClient *http.Client
	// fetching lets concurrent requests on this replica share one call to GitHub
	fetching singleflight.Group

	sqliteOnNetworkedFilesystem bool
}

func newService(deps Dependencies) *Service {
	return &Service{
		db:                          deps.DB,
		httpClient:                  deps.HTTPClient,
		sqliteOnNetworkedFilesystem: deps.SQLiteOnNetworkedFilesystem,
	}
}

func (s *Service) GetLatestVersion(ctx context.Context) (string, error) {
	if common.EnvConfig.VersionCheckDisabled {
		return "", nil
	}

	// Serve the version any replica fetched recently
	var row model.KV
	err := s.db.WithContext(ctx).Where("key = ?", latestVersionKey).Limit(1).Find(&row).Error
	if err != nil {
		return "", err
	}
	var stored latestVersion
	if row.Value != nil {
		err = json.Unmarshal([]byte(*row.Value), &stored)
		if err != nil {
			return "", err
		}
	}
	if time.Since(stored.FetchedAt) < versionTTL {
		return stored.Version, nil
	}

	// Ask GitHub and share the answer with the other replicas
	version, err, _ := s.fetching.Do("latest", func() (any, error) {
		version, err := s.fetchLatestVersion(ctx)
		if err != nil {
			return "", err
		}
		value, err := json.Marshal(latestVersion{Version: version, FetchedAt: time.Now()})
		if err != nil {
			return "", err
		}
		err = s.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&model.KV{Key: latestVersionKey, Value: new(string(value))}).Error
		if err != nil {
			return "", fmt.Errorf("failed to store the latest version: %w", err)
		}
		return version, nil
	})

	// An outdated version beats none while GitHub is unreachable
	if err != nil && stored.Version != "" {
		slog.WarnContext(ctx, "Failed to fetch latest version, returning the stored one", slog.Any("error", err))
		return stored.Version, nil
	}
	return version.(string), err
}

func (s *Service) fetchLatestVersion(ctx context.Context) (string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, versionCheckURL, nil)
	if err != nil {
		return "", fmt.Errorf("create GitHub request: %w", err)
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("get latest tag: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub API returned status %d", resp.StatusCode)
	}

	var payload struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", fmt.Errorf("decode payload: %w", err)
	}

	if payload.TagName == "" {
		return "", errors.New("GitHub API returned empty tag name")
	}

	return strings.TrimPrefix(payload.TagName, "v"), nil
}

// Warnings returns the problems with this instance that admins should fix
// They are checked on every call, since a newer replica can migrate the database while this one keeps running
func (s *Service) Warnings(ctx context.Context) ([]warning, error) {
	warnings := []warning{}
	if s.showSQLiteStorageWarning() {
		warnings = append(warnings, warningSQLiteOnNetworkedFilesystem)
	}

	sqlDb, err := s.db.DB()
	if err != nil {
		return nil, err
	}
	newer, err := utils.HasNewerMigrations(ctx, sqlDb, common.EnvConfig.DbProvider)
	if err != nil {
		return nil, fmt.Errorf("failed to check for migrations of a newer version: %w", err)
	}
	if newer {
		warnings = append(warnings, warningDatabaseMigratedByNewerVersion)
	}

	return warnings, nil
}

// showSQLiteStorageWarning reports whether admins should be warned that the SQLite database is on a networked filesystem
func (s *Service) showSQLiteStorageWarning() bool {
	return s.sqliteOnNetworkedFilesystem && !bool(common.EnvConfig.DismissSQLiteStorageWarning)
}
