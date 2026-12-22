package api

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/authz"
	"github.com/pocket-id/pocket-id/backend/internal/model"
)

const builtInAPIName = "Pocket ID"

// builtInAPIAccessTokenSigningAlg signs the tokens of Pocket ID's own API with an internal key, since only Pocket ID verifies them
// HMAC-SHA256 is quantum-safe, and its tokens stay far smaller than those of ML-DSA
const builtInAPIAccessTokenSigningAlg = "HS256"

// Bootstrap inserts the built-in API that represents Pocket ID itself, or refreshes it when it already exists, so its resource follows APP_URL and it has a permission for every scope in the catalog
// It must run after the database migrations, since it writes into the tables they create
func Bootstrap(ctx context.Context, db *gorm.DB, appURL string) error {
	audience := authz.ResourceURI(appURL)
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// A custom API created before the resource was reserved, or before APP_URL changed, can hold it
		// Starting anyway would let that API's tokens call Pocket ID's API with whatever permission keys it defines
		var conflict API
		err := tx.Select("id", "name").Where("audience = ? AND id <> ?", audience, BuiltInAPIID).Limit(1).Find(&conflict).Error
		if err != nil {
			return err
		}
		if conflict.ID != "" {
			return fmt.Errorf("the custom API %q (ID %s) uses the resource %s, which is reserved for Pocket ID's own API; delete that API from the database before starting Pocket ID", conflict.Name, conflict.ID, audience)
		}

		// Insert the row unless an instance booting at the same time already did
		// The insert skips a conflict on any unique column, since an upsert on the ID alone still fails on the resource when Postgres runs both inserts at once
		api := API{
			Base:                  model.Base{ID: BuiltInAPIID},
			Name:                  builtInAPIName,
			Audience:              audience,
			AccessTokenSigningAlg: builtInAPIAccessTokenSigningAlg,
		}
		err = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&api).Error
		if err != nil {
			return err
		}

		// Refresh an existing row so its resource follows APP_URL, leaving the CIMD opt-in to the admin
		err = tx.
			Model(&API{}).
			Where("id = ?", BuiltInAPIID).
			Updates(map[string]any{
				"name":                     builtInAPIName,
				"audience":                 audience,
				"access_token_signing_alg": builtInAPIAccessTokenSigningAlg,
			}).
			Error
		if err != nil {
			return err
		}

		// Every scope an OAuth token may carry for a user becomes a permission, which the frontend labels by its key
		scopes := authz.UserScopes(true, authz.KindOAuthUser)
		permissions := make([]Permission, 0, len(scopes))
		for scope := range scopes {
			permissions = append(permissions, Permission{APIID: BuiltInAPIID, Key: string(scope), Name: string(scope)})
		}
		return tx.
			Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "api_id"}, {Name: "key"}},
				DoNothing: true,
			}).
			Create(&permissions).
			Error
	})
	if err != nil {
		return fmt.Errorf("failed to bootstrap the built-in Pocket ID API: %w", err)
	}

	return nil
}

// PruneBuiltInPermissions removes the permissions of the built-in API whose scope left the catalog, together with the grants and access they implied
// Only the newest version in a cluster may call it, since an older one would remove the permissions a newer one added
func PruneBuiltInPermissions(ctx context.Context, db *gorm.DB) error {
	keys := make([]string, 0)
	for scope := range authz.UserScopes(true, authz.KindOAuthUser) {
		keys = append(keys, string(scope))
	}

	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var removedIDs []string
		err := tx.
			Model(&Permission{}).
			Where("api_id = ? AND key NOT IN ?", BuiltInAPIID, keys).
			Pluck("id", &removedIDs).
			Error
		if err != nil {
			return err
		}
		return deletePermissions(ctx, tx, removedIDs)
	})
}
