package cmds

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/italypaleale/francis/actor"
	"github.com/lestrrat-go/jwx/v4/jwk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/common"
	"github.com/pocket-id/pocket-id/backend/internal/instanceid"
	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
	"github.com/pocket-id/pocket-id/backend/internal/scimsync"
	jwkutils "github.com/pocket-id/pocket-id/backend/internal/utils/jwk"
	testingutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

// unavailableActorStore fails to save, like a store that goes away in the middle of the rotation
type unavailableActorStore struct {
	actor.Host
}

func (unavailableActorStore) SetState(context.Context, string, string, any, *actor.SetStateOpts) error {
	return errors.New("store unavailable")
}

func TestEncryptionKeyRotate(t *testing.T) {
	oldKey := []byte("old-encryption-key-123456")
	newKey := []byte("new-encryption-key-654321")

	envConfig := &common.EnvConfigSchema{
		EncryptionKey: oldKey,
	}

	db := testingutils.NewDatabaseForTest(t)

	instanceID, err := instanceid.Load(t.Context(), db)
	require.NoError(t, err)

	oldKek, err := jwkutils.LoadKeyEncryptionKey(envConfig, instanceID)
	require.NoError(t, err)

	oldProvider := &jwkutils.KeyProviderDatabase{}
	require.NoError(t, oldProvider.Init(jwkutils.KeyProviderOpts{
		DB:  db,
		Kek: oldKek,
	}))

	signingKey, err := jwkutils.GenerateKey("RS256", "")
	require.NoError(t, err)
	require.NoError(t, oldProvider.SaveKey(t.Context(), signingKey))

	oldSessionKeyProvider := &jwkutils.KeyProviderDatabase{}
	err = oldSessionKeyProvider.Init(jwkutils.KeyProviderOpts{
		DB:    db,
		Kek:   oldKek,
		DBKey: jwkutils.SessionKeyDBKey,
	})
	require.NoError(t, err)

	sessionKey, err := jwkutils.GenerateSessionKey()
	require.NoError(t, err)
	err = oldSessionKeyProvider.SaveKey(t.Context(), sessionKey)
	require.NoError(t, err)

	// The signing keys for the other algorithms live in a key set of their own
	oldKeySetProvider := &jwkutils.KeyProviderDatabase{}
	require.NoError(t, oldKeySetProvider.Init(jwkutils.KeyProviderOpts{DB: db, Kek: oldKek, DBKey: jwkutils.PrivateKeysDBKey}))
	otherKey, err := jwkutils.GenerateKey("ES384", "")
	require.NoError(t, err)
	keySet := jwk.NewSet()
	require.NoError(t, keySet.AddKey(otherKey))
	require.NoError(t, oldKeySetProvider.ReplaceKeySet(t.Context(), keySet))

	oldEncKey, err := datatype.DeriveEncryptedStringKey(oldKey)
	require.NoError(t, err)
	encToken, err := datatype.EncryptEncryptedStringWithKey(oldEncKey, []byte("scim-token-123"))
	require.NoError(t, err)

	err = db.Exec(
		`INSERT INTO scim_service_providers (id, created_at, endpoint, token, client_id) VALUES (?, ?, ?, ?, ?)`,
		"scim-1",
		time.Now(),
		"https://example.com/scim",
		encToken,
		"client-1",
	).Error
	require.NoError(t, err)

	encSmtpPassword, err := datatype.EncryptEncryptedStringWithKey(oldEncKey, []byte("smtp-secret"))
	require.NoError(t, err)
	actorStore := testingutils.NewActorHostForTest(t, nil)
	err = actorStore.SetState(t.Context(), appconfig.AppConfigActorType, actor.SingletonActorID, &appconfig.AppConfigModel{
		SmtpPassword: appconfig.AppConfigValue("encrypted:" + encSmtpPassword),
	}, nil)
	require.NoError(t, err)

	flags := encryptionKeyRotateFlags{
		NewKey: string(newKey),
		Yes:    true,
	}

	// The database is already rotated when saving the app config fails, so running the command again has to finish the rest
	err = encryptionKeyRotate(t.Context(), flags, db, unavailableActorStore{actorStore}, instanceID, envConfig)
	require.ErrorContains(t, err, "store unavailable")
	err = encryptionKeyRotate(t.Context(), flags, db, actorStore, instanceID, envConfig)
	require.NoError(t, err)

	newKek, err := jwkutils.LoadKeyEncryptionKey(&common.EnvConfigSchema{EncryptionKey: newKey}, instanceID)
	require.NoError(t, err)

	newProvider := &jwkutils.KeyProviderDatabase{}
	require.NoError(t, newProvider.Init(jwkutils.KeyProviderOpts{
		DB:  db,
		Kek: newKek,
	}))

	rotatedKey, err := newProvider.LoadKey(t.Context())
	require.NoError(t, err)
	require.NotNil(t, rotatedKey)

	// The session key must be re-encrypted with the new encryption key too, so sessions survive the rotation
	newSessionKeyProvider := &jwkutils.KeyProviderDatabase{}
	err = newSessionKeyProvider.Init(jwkutils.KeyProviderOpts{
		DB:    db,
		Kek:   newKek,
		DBKey: jwkutils.SessionKeyDBKey,
	})
	require.NoError(t, err)

	rotatedSessionKey, err := newSessionKeyProvider.LoadKey(t.Context())
	require.NoError(t, err)
	require.NotNil(t, rotatedSessionKey)

	newKeySetProvider := &jwkutils.KeyProviderDatabase{}
	require.NoError(t, newKeySetProvider.Init(jwkutils.KeyProviderOpts{DB: db, Kek: newKek, DBKey: jwkutils.PrivateKeysDBKey}))
	rotatedKeySet, err := newKeySetProvider.LoadKeySet(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, rotatedKeySet.Len())

	sessionKeyID, _ := sessionKey.KeyID()
	rotatedSessionKeyID, _ := rotatedSessionKey.KeyID()
	assert.Equal(t, sessionKeyID, rotatedSessionKeyID, "The session key should be unchanged, only re-encrypted")

	var storedToken string
	err = db.Model(&scimsync.ServiceProvider{}).
		Where("id = ?", "scim-1").
		Pluck("token", &storedToken).
		Error
	require.NoError(t, err)

	newEncKey, err := datatype.DeriveEncryptedStringKey(newKey)
	require.NoError(t, err)

	decBytes, err := datatype.DecryptEncryptedStringWithKey(newEncKey, storedToken)
	require.NoError(t, err)
	assert.Equal(t, "scim-token-123", string(decBytes))

	var appConfig appconfig.AppConfigModel
	err = actorStore.GetState(t.Context(), appconfig.AppConfigActorType, actor.SingletonActorID, &appConfig)
	require.NoError(t, err)
	encSmtpPassword, ok := strings.CutPrefix(appConfig.SmtpPassword.String(), "encrypted:")
	require.True(t, ok)
	decBytes, err = datatype.DecryptEncryptedStringWithKey(newEncKey, encSmtpPassword)
	require.NoError(t, err)
	assert.Equal(t, "smtp-secret", string(decBytes))
}
