package environment

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/background"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestShowSQLiteStorageWarning(t *testing.T) {
	tests := []struct {
		name                        string
		sqliteOnNetworkedFilesystem bool
		dismissed                   bool
		want                        bool
	}{
		{name: "warns when the database is on a networked filesystem", sqliteOnNetworkedFilesystem: true, want: true},
		{name: "does not warn when the database is on a local filesystem", sqliteOnNetworkedFilesystem: false, want: false},
		{name: "does not warn when the warning has been dismissed", sqliteOnNetworkedFilesystem: true, dismissed: true, want: false},
		{name: "does not warn when dismissed and the database is on a local filesystem", sqliteOnNetworkedFilesystem: false, dismissed: true, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prevConfig := common.EnvConfig
			t.Cleanup(func() {
				common.EnvConfig = prevConfig
			})
			common.EnvConfig.DismissSQLiteStorageWarning = common.DismissSQLiteStorageWarningConfig(tt.dismissed)

			svc := newService(Dependencies{SQLiteOnNetworkedFilesystem: tt.sqliteOnNetworkedFilesystem})
			assert.Equal(t, tt.want, svc.showSQLiteStorageWarning())
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestGetLatestVersionIsSharedBetweenReplicas(t *testing.T) {
	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		// GitHub answers with the current tag, or fails while it's down
		tag, down, requests := "v3.1.0", false, 0
		client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			requests++
			if down {
				return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: http.NoBody}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"tag_name":"` + tag + `"}`))}, nil
		})}
		replicaA := newService(Dependencies{DB: db, HTTPClient: client})
		replicaB := newService(Dependencies{DB: db, HTTPClient: client})

		// getLatest returns what a replica serves right away, then waits for the refresh it started
		getLatest := func(replica *Service) string {
			version, err := replica.GetLatestVersion(t.Context())
			require.NoError(t, err)
			require.NoError(t, background.Wait(t.Context()))
			return version
		}

		// Nothing is served before the first fetch finished, and the version one replica fetched is served by the other without asking GitHub again
		assert.Empty(t, getLatest(replicaA))
		assert.Equal(t, "3.1.0", getLatest(replicaB))
		assert.Equal(t, 1, requests)

		// Once the stored version expired, it's still served while it's fetched again
		expire := func() {
			err := db.Model(&model.KV{}).Where("key = ?", latestVersionKey).Update("value", `{"version":"3.1.0","fetchedAt":"`+time.Now().Add(-versionTTL).Format(time.RFC3339)+`"}`).Error
			require.NoError(t, err)
		}
		expire()
		tag = "v3.2.0"
		assert.Equal(t, "3.1.0", getLatest(replicaB))
		assert.Equal(t, "3.2.0", getLatest(replicaA))
		assert.Equal(t, 2, requests)

		// While GitHub is down, the expired version keeps being served
		expire()
		down = true
		assert.Equal(t, "3.1.0", getLatest(replicaA))
		assert.Equal(t, "3.1.0", getLatest(replicaA))
		assert.Equal(t, 4, requests)
	})
}
