// Package version holds the version of this build and records the newest version of Pocket ID that started, so during a rolling upgrade a replica of an older version can leave alone what only a newer version knows
package version

import (
	"context"
	"errors"
	"strings"

	"golang.org/x/mod/semver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/model"
)

// Current is the version of this build, which release builds set with -ldflags
// A build without a release version counts as the newest version, so a wrong -ldflags path would make every release build act as the newest
var Current = "unknown"

// newestKey is the key of the kv row that holds the newest version without its "v" prefix
const newestKey = "newest_version"

// RecordNewest records this build as the newest version unless a newer version already started, and reports whether this build is older than that one
// It locks the row until tx ends, so replicas of different versions that start at the same time take turns
// A build without a release version counts as the newest without being recorded
func RecordNewest(ctx context.Context, tx *gorm.DB) (older bool, err error) {
	// Lock the row, creating it first if no version started yet
	err = tx.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&model.KV{Key: newestKey, Value: new("")}).Error
	if err != nil {
		return false, err
	}
	var row model.KV
	err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).Where("key = ?", newestKey).First(&row).Error
	if err != nil {
		return false, err
	}

	// Leave the row alone if a newer version started, or if this build has no release version
	if isOlder(*row.Value) {
		return true, nil
	}
	if !semver.IsValid(withPrefix(Current)) {
		return false, nil
	}

	err = tx.WithContext(ctx).Model(&model.KV{}).Where("key = ?", newestKey).Update("value", strings.TrimPrefix(Current, "v")).Error
	return false, err
}

// IsOlderThanNewest reports whether a version newer than this build has started
func IsOlderThanNewest(ctx context.Context, db *gorm.DB) (bool, error) {
	var row model.KV
	err := db.WithContext(ctx).Where("key = ?", newestKey).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return isOlder(*row.Value), nil
}

// isOlder reports whether this build is older than recorded, which it never is when either is not a release version
func isOlder(recorded string) bool {
	current, recorded := withPrefix(Current), withPrefix(recorded)
	return semver.IsValid(current) && semver.IsValid(recorded) && semver.Compare(current, recorded) < 0
}

// withPrefix adds the "v" prefix semver expects, which release builds of the next channel already carry
func withPrefix(version string) string {
	return "v" + strings.TrimPrefix(version, "v")
}
