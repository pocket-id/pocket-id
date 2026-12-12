package jwk

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/lestrrat-go/jwx/v4/jwk"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/model"
	cryptoutils "github.com/pocket-id/pocket-id/backend/internal/utils/crypto"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

func TestKeyProviderDatabase_Init(t *testing.T) {
	t.Run("Init fails when KEK is not provided", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		provider := &KeyProviderDatabase{}
		err := provider.Init(KeyProviderOpts{
			DB:  db,
			Kek: nil, // No KEK
		})
		require.Error(t, err, "Expected error when KEK is not provided")
		require.ErrorContains(t, err, "encryption key is required")
	})

	t.Run("Init succeeds with KEK", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		provider := &KeyProviderDatabase{}
		err := provider.Init(KeyProviderOpts{
			DB:  db,
			Kek: generateTestKEK(t),
		})
		require.NoError(t, err, "Expected no error when KEK is provided")
	})
}

func TestKeyProviderDatabase_LoadKey(t *testing.T) {
	// Generate a test key to use in our tests
	pk, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	key, err := jwk.Import[jwk.Key](pk)
	require.NoError(t, err)

	t.Run("LoadKey with no existing key", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		kek := generateTestKEK(t)

		provider := &KeyProviderDatabase{}
		err := provider.Init(KeyProviderOpts{
			DB:  db,
			Kek: kek,
		})
		require.NoError(t, err)

		// Load key when none exists
		loadedKey, err := provider.LoadKey(t.Context())
		require.NoError(t, err)
		assert.Nil(t, loadedKey, "Expected nil key when no key exists in database")
	})

	t.Run("LoadKey with existing key", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		kek := generateTestKEK(t)

		provider := &KeyProviderDatabase{}
		err := provider.Init(KeyProviderOpts{
			DB:  db,
			Kek: kek,
		})
		require.NoError(t, err)

		// Save a key
		err = provider.SaveKey(t.Context(), key)
		require.NoError(t, err)

		// Load the key
		loadedKey, err := provider.LoadKey(t.Context())
		require.NoError(t, err)
		assert.NotNil(t, loadedKey, "Expected non-nil key when key exists in database")

		// Verify the loaded key is the same as the original
		keyBytes, err := EncodeJWKBytes(key)
		require.NoError(t, err)

		loadedKeyBytes, err := EncodeJWKBytes(loadedKey)
		require.NoError(t, err)

		assert.Equal(t, keyBytes, loadedKeyBytes, "Expected loaded key to match original key")
	})

	t.Run("LoadKey with invalid base64", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		kek := generateTestKEK(t)

		provider := &KeyProviderDatabase{}
		err := provider.Init(KeyProviderOpts{
			DB:  db,
			Kek: kek,
		})
		require.NoError(t, err)

		// Insert invalid base64 data
		err = db.Create(&model.KV{
			Key:   PrivateKeyDBKey,
			Value: new("not-valid-base64"),
		}).Error
		require.NoError(t, err)

		// Attempt to load the key
		loadedKey, err := provider.LoadKey(t.Context())
		require.Error(t, err, "Expected error when loading key with invalid base64")
		require.ErrorContains(t, err, "not a valid base64-encoded value")
		assert.Nil(t, loadedKey, "Expected nil key when loading fails")
	})

	t.Run("LoadKey with invalid encrypted data", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		kek := generateTestKEK(t)

		provider := &KeyProviderDatabase{}
		err := provider.Init(KeyProviderOpts{
			DB:  db,
			Kek: kek,
		})
		require.NoError(t, err)

		// Insert valid base64 but invalid encrypted data
		err = db.Create(&model.KV{
			Key:   PrivateKeyDBKey,
			Value: new(base64.StdEncoding.EncodeToString([]byte("not-valid-encrypted-data"))),
		}).Error
		require.NoError(t, err)

		// Attempt to load the key
		loadedKey, err := provider.LoadKey(t.Context())
		require.Error(t, err, "Expected error when loading key with invalid encrypted data")
		require.ErrorContains(t, err, "failed to decrypt")
		assert.Nil(t, loadedKey, "Expected nil key when loading fails")
	})

	t.Run("LoadKey with valid encrypted data but wrong KEK", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		originalKek := generateTestKEK(t)

		// Save a key with the original KEK
		originalProvider := &KeyProviderDatabase{}
		err := originalProvider.Init(KeyProviderOpts{
			DB:  db,
			Kek: originalKek,
		})
		require.NoError(t, err)

		err = originalProvider.SaveKey(t.Context(), key)
		require.NoError(t, err)

		// Now try to load with a different KEK
		differentKek := generateTestKEK(t)
		differentProvider := &KeyProviderDatabase{}
		err = differentProvider.Init(KeyProviderOpts{
			DB:  db,
			Kek: differentKek,
		})
		require.NoError(t, err)

		// Attempt to load the key with the wrong KEK
		loadedKey, err := differentProvider.LoadKey(t.Context())
		require.Error(t, err, "Expected error when loading key with wrong KEK")
		require.ErrorContains(t, err, "failed to decrypt")
		assert.Nil(t, loadedKey, "Expected nil key when loading fails")
	})

	t.Run("LoadKey with invalid key data", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		kek := generateTestKEK(t)

		provider := &KeyProviderDatabase{}
		err := provider.Init(KeyProviderOpts{
			DB:  db,
			Kek: kek,
		})
		require.NoError(t, err)

		// Create invalid key data (valid JSON but not a valid JWK)
		invalidKeyData := []byte(`{"not": "a valid jwk"}`)

		// Encrypt the invalid key data
		encryptedData, err := cryptoutils.Encrypt(kek, invalidKeyData, nil)
		require.NoError(t, err)

		// Save to database
		err = db.Create(&model.KV{
			Key:   PrivateKeyDBKey,
			Value: new(base64.StdEncoding.EncodeToString(encryptedData)),
		}).Error
		require.NoError(t, err)

		// Attempt to load the key
		loadedKey, err := provider.LoadKey(t.Context())
		require.Error(t, err, "Expected error when loading invalid key data")
		require.ErrorContains(t, err, "failed to parse")
		assert.Nil(t, loadedKey, "Expected nil key when loading fails")
	})
}

func TestKeyProviderDatabase_SaveKey(t *testing.T) {
	// Generate a test key to use in our tests
	pk, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	key, err := jwk.Import[jwk.Key](pk)
	require.NoError(t, err)

	t.Run("SaveKey and verify database record", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		kek := generateTestKEK(t)

		provider := &KeyProviderDatabase{}
		err := provider.Init(KeyProviderOpts{
			DB:  db,
			Kek: kek,
		})
		require.NoError(t, err)

		// Save the key
		err = provider.SaveKey(t.Context(), key)
		require.NoError(t, err, "Expected no error when saving key")

		// Verify record exists in database
		var kv model.KV
		err = db.Where("key = ?", PrivateKeyDBKey).First(&kv).Error
		require.NoError(t, err, "Expected to find key in database")
		require.NotNil(t, kv.Value, "Expected non-nil value in database")
		assert.NotEmpty(t, *kv.Value, "Expected non-empty value in database")

		// Decode and decrypt to verify content
		encBytes, err := base64.StdEncoding.DecodeString(*kv.Value)
		require.NoError(t, err, "Expected valid base64 encoding")

		decBytes, err := cryptoutils.Decrypt(kek, encBytes, nil)
		require.NoError(t, err, "Expected valid encrypted data")

		parsedKey, err := jwk.ParseKey(decBytes)
		require.NoError(t, err, "Expected valid JWK data")

		// Compare keys
		keyBytes, err := EncodeJWKBytes(key)
		require.NoError(t, err)

		parsedKeyBytes, err := EncodeJWKBytes(parsedKey)
		require.NoError(t, err)

		assert.Equal(t, keyBytes, parsedKeyBytes, "Expected saved key to match original key")
	})

	t.Run("SaveKey returns the database error without the retry sentinel", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		kek := generateTestKEK(t)
		storeErr := errors.New("test database error")

		err = db.Callback().Create().Before("gorm:create").Register("fail_key_storage", func(tx *gorm.DB) {
			_ = tx.AddError(storeErr)
		})
		require.NoError(t, err)

		provider := &KeyProviderDatabase{}
		err = provider.Init(KeyProviderOpts{
			DB:  db,
			Kek: kek,
		})
		require.NoError(t, err)

		err = provider.SaveKey(t.Context(), key)
		require.ErrorIs(t, err, storeErr)
		require.NotErrorIs(t, err, ErrRetryKeyStorage)
		require.ErrorContains(t, err, "failed to store key in database")
	})

	t.Run("SaveKey keeps the first key when the row already exists", func(t *testing.T) {
		// Initialize a provider backed by an empty database
		db := testutils.NewDatabaseForTest(t)
		provider := &KeyProviderDatabase{}
		err := provider.Init(KeyProviderOpts{
			DB:  db,
			Kek: generateTestKEK(t),
		})
		require.NoError(t, err)

		// Store the key that should win the conflict
		err = provider.SaveKey(t.Context(), key)
		require.NoError(t, err)

		// Try storing a second key and verify the caller is told to reload
		replacementKey, err := GenerateKey("ES256", "")
		require.NoError(t, err)
		err = provider.SaveKey(t.Context(), replacementKey)
		require.ErrorIs(t, err, ErrRetryKeyStorage)

		// Reload the row and verify the first key was not overwritten
		loadedKey, err := provider.LoadKey(t.Context())
		require.NoError(t, err)
		loadedKeyBytes, err := EncodeJWKBytes(loadedKey)
		require.NoError(t, err)
		keyBytes, err := EncodeJWKBytes(key)
		require.NoError(t, err)
		assert.Equal(t, keyBytes, loadedKeyBytes)
	})
}

func TestKeyProviderDatabase_ReplaceKey(t *testing.T) {
	// Initialize a provider and store the original key
	db := testutils.NewDatabaseForTest(t)
	provider := &KeyProviderDatabase{}
	err := provider.Init(KeyProviderOpts{
		DB:  db,
		Kek: generateTestKEK(t),
	})
	require.NoError(t, err)

	originalKey, err := GenerateKey("ES256", "")
	require.NoError(t, err)
	err = provider.SaveKey(t.Context(), originalKey)
	require.NoError(t, err)

	// Explicitly replace the stored key
	replacementKey, err := GenerateKey("ES256", "")
	require.NoError(t, err)
	err = provider.ReplaceKey(t.Context(), replacementKey)
	require.NoError(t, err)

	// Reload the row and verify the replacement was persisted
	loadedKey, err := provider.LoadKey(t.Context())
	require.NoError(t, err)
	loadedKeyBytes, err := EncodeJWKBytes(loadedKey)
	require.NoError(t, err)
	replacementKeyBytes, err := EncodeJWKBytes(replacementKey)
	require.NoError(t, err)
	assert.Equal(t, replacementKeyBytes, loadedKeyBytes)
}

func TestKeyProviderDatabase_UpdateKeySet(t *testing.T) {
	// Replicas update the set concurrently only in high availability mode, which runs on Postgres
	for name, newDatabase := range map[string]func(t *testing.T) *gorm.DB{"sqlite": testutils.NewDatabaseForTest, "postgres": testutils.NewPostgresDatabaseForTest} {
		t.Run(name, func(t *testing.T) {
			testUpdateKeySet(t, newDatabase(t))
		})
	}
}

func testUpdateKeySet(t *testing.T, db *gorm.DB) {
	provider := &KeyProviderDatabase{}
	err := provider.Init(KeyProviderOpts{DB: db, Kek: generateTestKEK(t), DBKey: PrivateKeysDBKey})
	require.NoError(t, err)

	addKey := func(set jwk.Set) (bool, error) {
		key, err := GenerateKey("ES256", "")
		if err != nil {
			return false, err
		}
		return true, set.AddKey(key)
	}

	// The first update creates the row
	_, err = provider.UpdateKeySet(t.Context(), addKey)
	require.NoError(t, err)

	// Another writer stores its set between this update's load and store, so the update starts over on the other writer's set instead of overwriting it
	calls := 0
	set, err := provider.UpdateKeySet(t.Context(), func(set jwk.Set) (bool, error) {
		calls++
		if calls == 1 {
			competing, err := provider.LoadKeySet(t.Context())
			require.NoError(t, err)
			_, err = addKey(competing)
			require.NoError(t, err)
			require.NoError(t, provider.ReplaceKeySet(t.Context(), competing))
		}
		return addKey(set)
	})
	require.NoError(t, err)
	assert.Equal(t, 2, calls)
	assert.Equal(t, 3, set.Len())

	stored, err := provider.LoadKeySet(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 3, stored.Len())

	// An update that changes nothing leaves the row alone
	set, err = provider.UpdateKeySet(t.Context(), func(jwk.Set) (bool, error) { return false, nil })
	require.NoError(t, err)
	assert.Equal(t, 3, set.Len())
}

func TestKeyProviderDatabase_DBKey(t *testing.T) {
	t.Run("keys stored under different rows do not overwrite each other", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		kek := generateTestKEK(t)

		signingKeyProvider := &KeyProviderDatabase{}
		err := signingKeyProvider.Init(KeyProviderOpts{
			DB:    db,
			Kek:   kek,
			DBKey: PrivateKeyDBKey,
		})
		require.NoError(t, err)

		sessionKeyProvider := &KeyProviderDatabase{}
		err = sessionKeyProvider.Init(KeyProviderOpts{
			DB:    db,
			Kek:   kek,
			DBKey: SessionKeyDBKey,
		})
		require.NoError(t, err)

		// Save a different key with each provider
		signingKey, err := GenerateKey("ES256", "")
		require.NoError(t, err)
		err = signingKeyProvider.SaveKey(t.Context(), signingKey)
		require.NoError(t, err)

		sessionKey, err := GenerateSessionKey()
		require.NoError(t, err)
		err = sessionKeyProvider.SaveKey(t.Context(), sessionKey)
		require.NoError(t, err)

		// Each provider must load back the key it saved
		loadedSigningKey, err := signingKeyProvider.LoadKey(t.Context())
		require.NoError(t, err)
		require.NotNil(t, loadedSigningKey)
		signingKid, _ := signingKey.KeyID()
		loadedSigningKid, _ := loadedSigningKey.KeyID()
		assert.Equal(t, signingKid, loadedSigningKid)

		loadedSessionKey, err := sessionKeyProvider.LoadKey(t.Context())
		require.NoError(t, err)
		require.NotNil(t, loadedSessionKey)
		sessionKid, _ := sessionKey.KeyID()
		loadedSessionKid, _ := loadedSessionKey.KeyID()
		assert.Equal(t, sessionKid, loadedSessionKid)

		// Both rows must exist in the database
		var count int64
		err = db.Model(&model.KV{}).Where("key IN ?", []string{PrivateKeyDBKey, SessionKeyDBKey}).Count(&count).Error
		require.NoError(t, err)
		assert.Equal(t, int64(2), count)
	})

	t.Run("defaults to the token signing key row when not set", func(t *testing.T) {
		db := testutils.NewDatabaseForTest(t)
		kek := generateTestKEK(t)

		provider := &KeyProviderDatabase{}
		require.NoError(t, provider.Init(KeyProviderOpts{
			DB:  db,
			Kek: kek,
		}))

		key, err := GenerateKey("ES256", "")
		require.NoError(t, err)
		require.NoError(t, provider.SaveKey(t.Context(), key))

		var kv model.KV
		err = db.Where("key = ?", PrivateKeyDBKey).First(&kv).Error
		require.NoError(t, err, "Expected the key to be stored in the token signing key row")
	})
}

func generateTestKEK(t *testing.T) []byte {
	t.Helper()

	// Generate a 32-byte kek
	kek := make([]byte, 32)
	_, err := rand.Read(kek)
	require.NoError(t, err)
	return kek
}
