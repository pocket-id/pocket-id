package cmds

import (
	"context"
	"errors"
	"fmt"

	"github.com/italypaleale/francis/actor"
	francishost "github.com/italypaleale/francis/host"
	"github.com/spf13/cobra"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/bootstrap"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/instanceid"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/scimsync"
	jwkutils "github.com/pocket-id/pocket-id/backend/internal/utils/jwk"
)

type encryptionKeyRotateFlags struct {
	NewKey                string
	Yes                   bool
	ForcefullyAcquireLock bool
}

func init() {
	var flags encryptionKeyRotateFlags

	encryptionKeyRotateCmd := &cobra.Command{
		Use:   "encryption-key-rotate",
		Short: "Re-encrypts data using a new encryption key",
		RunE: func(cmd *cobra.Command, args []string) error {
			db, pg, err := bootstrap.NewDatabase(cmd.Context())
			if err != nil {
				return err
			}

			instanceID, err := instanceid.Load(cmd.Context(), db)
			if err != nil {
				return err
			}

			// Validate and confirm before taking the lease, which may terminate the running instances
			err = prepareEncryptionKeyRotate(flags)
			if err != nil {
				return err
			}

			// Every replica must be stopped, since a running one would save the app config with the old key over the rotated one, and its peers derive their certificates from the key
			return withExclusiveAccess(cmd.Context(), pg, flags.ForcefullyAcquireLock, func(ctx context.Context) error {
				// The app config lives in the actor state store, which a standalone Francis runtime owns and which is in Pocket ID's own database otherwise
				if !common.EnvConfig.HasEmbeddedFrancisRuntime() {
					return bootstrap.WithActorClient(ctx, &common.EnvConfig, func(ctx context.Context, client francishost.Host) error {
						return encryptionKeyRotate(ctx, flags, db, client, instanceID, &common.EnvConfig)
					})
				}
				actorStore, err := bootstrap.NewActorStateStore(bootstrap.NewActorsOpts{
					Postgres:   pg,
					EnvConfig:  &common.EnvConfig,
					InstanceID: instanceID,
				})
				if err != nil {
					return fmt.Errorf("failed to initialize the actor state store: %w", err)
				}

				return encryptionKeyRotate(ctx, flags, db, actorStore, instanceID, &common.EnvConfig)
			})
		},
	}

	encryptionKeyRotateCmd.Flags().StringVar(&flags.NewKey, "new-key", "", "New encryption key to re-encrypt data with")
	encryptionKeyRotateCmd.Flags().BoolVarP(&flags.Yes, "yes", "y", false, "Do not prompt for confirmation")
	encryptionKeyRotateCmd.Flags().BoolVarP(&flags.ForcefullyAcquireLock, "forcefully-acquire-lock", "", false, "Forcefully acquire exclusive access by terminating any running Pocket ID instance")

	rootCmd.AddCommand(encryptionKeyRotateCmd)
}

// prepareEncryptionKeyRotate validates the new key and asks for confirmation
func prepareEncryptionKeyRotate(flags encryptionKeyRotateFlags) error {
	if flags.NewKey == "" {
		return errors.New("new encryption key is required (--new-key)")
	}
	if len(flags.NewKey) < 16 {
		return errors.New("new encryption key must be at least 16 bytes long")
	}

	return confirmRotation(flags.Yes, "WARNING: Rotating the encryption key will re-encrypt secrets in the database. Stop every Pocket ID instance first, and start them again with the new ENCRYPTION_KEY once the rotation is complete.", "Continue")
}

// encryptionKeyRotate re-encrypts the data from the current ENCRYPTION_KEY to the new key prepareEncryptionKeyRotate validated
func encryptionKeyRotate(ctx context.Context, flags encryptionKeyRotateFlags, db *gorm.DB, actorStore actor.Host, instanceID string, envConfig *common.EnvConfigSchema) error {
	oldKey := envConfig.EncryptionKey
	newKey := []byte(flags.NewKey)

	// Derive the encryption keys used for the JWK encryption
	oldKek, err := jwkutils.LoadKeyEncryptionKey(&common.EnvConfigSchema{EncryptionKey: oldKey}, instanceID)
	if err != nil {
		return fmt.Errorf("failed to derive old key encryption key: %w", err)
	}
	newKek, err := jwkutils.LoadKeyEncryptionKey(&common.EnvConfigSchema{EncryptionKey: newKey}, instanceID)
	if err != nil {
		return fmt.Errorf("failed to derive new key encryption key: %w", err)
	}

	// Derive the encryption keys used for EncryptedString fields
	oldEncKey, err := datatype.DeriveEncryptedStringKey(oldKey)
	if err != nil {
		return fmt.Errorf("failed to derive old encrypted string key: %w", err)
	}
	newEncKey, err := datatype.DeriveEncryptedStringKey(newKey)
	if err != nil {
		return fmt.Errorf("failed to derive new encrypted string key: %w", err)
	}

	// Re-encrypt the app config secrets before touching the database, so a key that cannot decrypt them aborts the rotation before anything changed
	appConfig, err := appconfig.ReencryptSecrets(ctx, actorStore, oldEncKey, newEncKey)
	if err != nil {
		return fmt.Errorf("failed to re-encrypt the app config secrets: %w", err)
	}

	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Both the key used for tokens meant for external consumption and the session key are encrypted with the KEK
		for _, dbKey := range []string{jwkutils.PrivateKeyDBKey, jwkutils.SessionKeyDBKey} {
			err = rotateJWKEncryption(ctx, tx, oldKek, newKek, dbKey)
			if err != nil {
				return err
			}
		}

		err = rotateScimTokens(tx, oldEncKey, newEncKey)
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return err
	}

	// The actor state store is separate from the database transaction, so the app config is saved once the rest has been committed
	// The save is detached from ctx, since the database already holds the data under the new key and stopping now would leave the app config under the old one
	if appConfig != nil {
		err = actorStore.SetState(context.WithoutCancel(ctx), appconfig.AppConfigActorType, actor.SingletonActorID, appConfig, nil)
		if err != nil {
			return fmt.Errorf("failed to save the re-encrypted app config secrets: %w", err)
		}
	}

	fmt.Println("Encryption key rotation completed successfully.")
	fmt.Println("Restart pocket-id with the new ENCRYPTION_KEY to use the rotated data.")

	return nil
}

func rotateJWKEncryption(ctx context.Context, db *gorm.DB, oldKek []byte, newKek []byte, dbKey string) error {
	oldProvider := &jwkutils.KeyProviderDatabase{}
	err := oldProvider.Init(jwkutils.KeyProviderOpts{
		DB:    db,
		Kek:   oldKek,
		DBKey: dbKey,
	})
	if err != nil {
		return fmt.Errorf("failed to init key provider for %q with old encryption key: %w", dbKey, err)
	}

	key, err := oldProvider.LoadKey(ctx)
	if err != nil {
		return fmt.Errorf("failed to load key %q using old encryption key: %w", dbKey, err)
	}
	if key == nil {
		return nil
	}

	newProvider := &jwkutils.KeyProviderDatabase{}
	err = newProvider.Init(jwkutils.KeyProviderOpts{
		DB:    db,
		Kek:   newKek,
		DBKey: dbKey,
	})
	if err != nil {
		return fmt.Errorf("failed to init key provider for %q with new encryption key: %w", dbKey, err)
	}

	err = newProvider.ReplaceKey(ctx, key)
	if err != nil {
		return fmt.Errorf("failed to store key %q with new encryption key: %w", dbKey, err)
	}

	return nil
}

type scimTokenRow struct {
	ID    string
	Token string
}

func rotateScimTokens(db *gorm.DB, oldEncKey []byte, newEncKey []byte) error {
	var rows []scimTokenRow
	err := db.Model(&scimsync.ServiceProvider{}).
		Select("id, token").
		Scan(&rows).Error
	if err != nil {
		return fmt.Errorf("failed to list SCIM service providers: %w", err)
	}

	for _, row := range rows {
		if row.Token == "" {
			continue
		}

		decBytes, err := datatype.DecryptEncryptedStringWithKey(oldEncKey, row.Token)
		if err != nil {
			return fmt.Errorf("failed to decrypt SCIM token for provider %s: %w", row.ID, err)
		}

		encValue, err := datatype.EncryptEncryptedStringWithKey(newEncKey, decBytes)
		if err != nil {
			return fmt.Errorf("failed to encrypt SCIM token for provider %s: %w", row.ID, err)
		}

		err = db.Model(&scimsync.ServiceProvider{}).
			Where("id = ?", row.ID).
			Update("token", encValue).Error
		if err != nil {
			return fmt.Errorf("failed to update SCIM token for provider %s: %w", row.ID, err)
		}
	}

	return nil
}
