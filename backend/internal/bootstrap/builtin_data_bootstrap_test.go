package bootstrap

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/api"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
	"github.com/pocket-id/pocket-id/backend/internal/version"
)

func TestBootstrapBuiltInData(t *testing.T) {
	prevConfig, prevVersion := common.EnvConfig, version.Current
	t.Cleanup(func() {
		common.EnvConfig, version.Current = prevConfig, prevVersion
	})
	common.EnvConfig.AppURL = "https://id.example.com"

	testutils.ForEachDatabase(t, func(t *testing.T, db *gorm.DB) {
		// A newer version refreshed the data and added a permission this version does not know
		version.Current = "3.2.0"
		require.NoError(t, bootstrapBuiltInData(t.Context(), db))
		require.NoError(t, db.Create(&api.Permission{APIID: api.BuiltInAPIID, Key: "newer:read", Name: "newer:read"}).Error)
		countNewer := func() int64 {
			var count int64
			require.NoError(t, db.Model(&api.Permission{}).Where("key = ?", "newer:read").Count(&count).Error)
			return count
		}

		// An older replica leaves it alone, also when it is a build of the next channel
		version.Current = "v3.1.0-next"
		require.NoError(t, bootstrapBuiltInData(t.Context(), db))
		assert.EqualValues(t, 1, countNewer())

		// The same version refreshes the data, which removes the permission since it is not in this version's catalog
		version.Current = "3.2.0"
		require.NoError(t, bootstrapBuiltInData(t.Context(), db))
		assert.Zero(t, countNewer())
	})
}
