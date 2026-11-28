package bootstrap

import (
	"context"

	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/api"
	"github.com/pocket-id/pocket-id/backend/internal/claimmappingpolicy"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/version"
)

// bootstrapBuiltInData refreshes the built-in API, and the built-in claim mapping policy and the API's permissions unless a newer version already started
// A replica of an older version that restarts during a rolling upgrade would otherwise remove the permissions the newer version added, together with every client grant on them
func bootstrapBuiltInData(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The API's resource follows APP_URL, which every version shares
		err := api.Bootstrap(ctx, tx, common.EnvConfig.AppURL)
		if err != nil {
			return err
		}

		// Record this version, which also makes a replica of another version that starts at the same time wait for this one
		older, err := version.RecordNewest(ctx, tx)
		if err != nil || older {
			return err
		}

		err = claimmappingpolicy.Bootstrap(ctx, tx)
		if err != nil {
			return err
		}
		return api.PruneBuiltInPermissions(ctx, tx)
	})
}
