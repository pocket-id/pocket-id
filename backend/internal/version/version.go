// Package version holds the version of this build and records the newest version of Pocket ID that started, so during a rolling upgrade a replica of an older version can leave alone what only a newer version knows
package version

import (
	"context"
	"runtime/debug"
	"strings"

	"golang.org/x/mod/semver"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/kv"
)

// Current is the version of this build, which release builds set with -ldflags and other builds take from the commit they were built from
// A build without a release version counts as the newest version, so a wrong -ldflags path would make every release build act as the newest
var Current string

func init() {
	if Current == "" {
		Current = commit()
	}
}

// commit returns the commit Go recorded for this build, with a "-dirty" suffix if the checkout had uncommitted changes, or "unknown" if there is none
func commit() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	var revision, modified string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value
		}
	}
	if revision == "" {
		return "unknown"
	}

	revision = revision[:min(len(revision), 7)]
	if modified == "true" {
		revision += "-dirty"
	}
	return revision
}

// newestKey is the key of the kv row that holds the newest version without its "v" prefix
const newestKey = "newest_version"

// RecordNewest records this build as the newest version unless a newer version already started, and reports whether this build is older than that one
// It locks the row until tx ends, so replicas of different versions that start at the same time take turns
// A build without a release version counts as the newest without being recorded
func RecordNewest(ctx context.Context, tx *gorm.DB) (older bool, err error) {
	recorded, err := kv.Lock(ctx, tx, newestKey)
	if err != nil {
		return false, err
	}

	// Leave the row alone if a newer version started, or if this build has no release version
	if isOlder(recorded) {
		return true, nil
	}
	if !isRelease(Current) {
		return false, nil
	}

	return false, kv.Set(ctx, tx, newestKey, strings.TrimPrefix(Current, "v"))
}

// IsOlderThanNewest reports whether a version newer than this build has started
func IsOlderThanNewest(ctx context.Context, db *gorm.DB) (bool, error) {
	recorded, err := kv.Get(ctx, db, newestKey)
	return isOlder(recorded), err
}

// isOlder reports whether this build is older than recorded, which it never is when either is not a release version
func isOlder(recorded string) bool {
	return isRelease(Current) && isRelease(recorded) && semver.Compare(withPrefix(Current), withPrefix(recorded)) < 0
}

// isRelease reports whether version is a full release version, which a commit made only of digits, such as "1234567", is not although semver reads it as major version 1234567
func isRelease(version string) bool {
	version = withPrefix(version)
	return semver.Canonical(version) == version
}

// withPrefix adds the "v" prefix semver expects, which release builds of the next channel already carry
func withPrefix(version string) string {
	return "v" + strings.TrimPrefix(version, "v")
}
