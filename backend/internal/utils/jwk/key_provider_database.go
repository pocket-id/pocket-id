package jwk

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/lestrrat-go/jwx/v4/jwk"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/model"
	cryptoutils "github.com/pocket-id/pocket-id/backend/internal/utils/crypto"
)

const (
	// PrivateKeyDBKey is the row in the "kv" table containing the key used to sign tokens that are consumed externally
	PrivateKeyDBKey = "jwt_private_key.json"

	// SessionKeyDBKey is the row in the "kv" table containing the secret that the keys of internal tokens are derived from
	SessionKeyDBKey = "session_key.json"

	// PrivateKeysDBKey is the row in the "kv" table containing the key set with the signing keys for the algorithms other than the default key's, followed by the keys the last rotation replaced
	PrivateKeysDBKey = "jwt_private_keys.json"
)

// ErrRetryKeyStorage signals that the caller should reload the key before trying to store it again
var ErrRetryKeyStorage = errors.New("retry key storage")

type KeyProviderDatabase struct {
	db    *gorm.DB
	kek   []byte
	dbKey string
}

func (f *KeyProviderDatabase) Init(opts KeyProviderOpts) error {
	if len(opts.Kek) == 0 {
		return errors.New("an encryption key is required when using the 'database' key provider")
	}

	f.db = opts.DB
	f.kek = opts.Kek

	// Callers that don't ask for a specific row get the token signing key, which is the key most of the codebase deals with
	f.dbKey = opts.DBKey
	if f.dbKey == "" {
		f.dbKey = PrivateKeyDBKey
	}

	return nil
}

func (f *KeyProviderDatabase) LoadKey(ctx context.Context) (jwk.Key, error) {
	_, data, err := f.loadRow(ctx)
	if err != nil || data == nil {
		return nil, err
	}

	key, err := jwk.ParseKey(data)
	if err != nil {
		return nil, fmt.Errorf("failed to parse encrypted key: %w", err)
	}
	return key, nil
}

// LoadKeySet loads the stored key set, which is empty when none is stored yet
func (f *KeyProviderDatabase) LoadKeySet(ctx context.Context) (jwk.Set, error) {
	_, set, err := f.loadKeySet(ctx)
	return set, err
}

func (f *KeyProviderDatabase) loadKeySet(ctx context.Context) (*string, jwk.Set, error) {
	stored, data, err := f.loadRow(ctx)
	if err != nil {
		return nil, nil, err
	}
	if data == nil {
		return nil, jwk.NewSet(), nil
	}

	set, err := jwk.Parse(data)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse encrypted key set: %w", err)
	}
	return stored, set, nil
}

// UpdateKeySet lets update change the stored key set and stores the result, starting over when another writer changed the set first
// The update reports whether it changed the set, so an unchanged set is never written
func (f *KeyProviderDatabase) UpdateKeySet(ctx context.Context, update func(set jwk.Set) (bool, error)) (jwk.Set, error) {
	var set jwk.Set
	err := retryKeyStorage(ctx, func() error {
		stored, loaded, err := f.loadKeySet(ctx)
		if err != nil {
			return err
		}
		set = loaded
		changed, err := update(set)
		if err != nil || !changed {
			return err
		}

		data, err := json.Marshal(set)
		if err != nil {
			return fmt.Errorf("failed to encode key set to JSON: %w", err)
		}
		return f.storeRow(ctx, stored, data)
	})
	return set, err
}

// ReplaceKeySet stores the key set, replacing any stored one
func (f *KeyProviderDatabase) ReplaceKeySet(ctx context.Context, set jwk.Set) error {
	data, err := json.Marshal(set)
	if err != nil {
		return fmt.Errorf("failed to encode key set to JSON: %w", err)
	}
	return f.replaceRow(ctx, data)
}

// loadRow returns the stored value and the data it decrypts to, or nil for both when nothing is stored
func (f *KeyProviderDatabase) loadRow(ctx context.Context) (*string, []byte, error) {
	row := model.KV{
		Key: f.dbKey,
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	err := f.db.WithContext(ctx).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, fmt.Errorf("failed to retrieve key from the database: %w", err)
	}
	if row.Value == nil || *row.Value == "" {
		return nil, nil, nil
	}

	// Decode from base64
	enc, err := base64.StdEncoding.DecodeString(*row.Value)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to read encrypted key: not a valid base64-encoded value: %w", err)
	}

	// Decrypt the data
	data, err := cryptoutils.Decrypt(f.kek, enc, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to decrypt key: %w", err)
	}

	return row.Value, data, nil
}

func (f *KeyProviderDatabase) SaveKey(ctx context.Context, key jwk.Key) error {
	data, err := EncodeJWKBytes(key)
	if err != nil {
		return fmt.Errorf("failed to encode key to JSON: %w", err)
	}
	return f.storeRow(ctx, nil, data)
}

// storeRow stores the data only if the row still holds the previously loaded value, or doesn't exist yet when there was none
// It returns ErrRetryKeyStorage when another writer changed the row first, so the caller can reload the winner's data
func (f *KeyProviderDatabase) storeRow(ctx context.Context, previous *string, data []byte) error {
	value, err := f.encrypt(data)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var result *gorm.DB
	if previous == nil {
		result = f.db.
			WithContext(ctx).
			Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "key"}},
				DoNothing: true,
			}).
			Create(&model.KV{Key: f.dbKey, Value: &value})
	} else {
		result = f.db.
			WithContext(ctx).
			Model(&model.KV{}).
			Where("key = ? AND value = ?", f.dbKey, *previous).
			Update("value", value)
	}
	if result.Error != nil {
		// Preserve ordinary database failures because only a changed row can be resolved by reloading
		return fmt.Errorf("failed to store key in database: %w", result.Error)
	}

	if result.RowsAffected == 0 {
		return ErrRetryKeyStorage
	}
	return nil
}

func (f *KeyProviderDatabase) ReplaceKey(ctx context.Context, key jwk.Key) error {
	data, err := EncodeJWKBytes(key)
	if err != nil {
		return fmt.Errorf("failed to encode key to JSON: %w", err)
	}
	return f.replaceRow(ctx, data)
}

func (f *KeyProviderDatabase) replaceRow(ctx context.Context, data []byte) error {
	value, err := f.encrypt(data)
	if err != nil {
		return err
	}

	// Upsert explicitly because key rotation must replace an existing key and can also recover a missing row
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	err = f.db.
		WithContext(ctx).
		Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "key"}},
			DoUpdates: clause.AssignmentColumns([]string{"value"}),
		}).
		Create(&model.KV{Key: f.dbKey, Value: &value}).
		Error
	if err != nil {
		return fmt.Errorf("failed to replace key in database: %w", err)
	}

	return nil
}

// encrypt encrypts the data with the key encryption key and encodes it as the row value
func (f *KeyProviderDatabase) encrypt(data []byte) (string, error) {
	enc, err := cryptoutils.Encrypt(f.kek, data, nil)
	if err != nil {
		return "", fmt.Errorf("failed to encrypt key: %w", err)
	}
	return base64.StdEncoding.EncodeToString(enc), nil
}

// ReencryptKeyRow re-encrypts the key or key set stored in the row with a new key encryption key
func ReencryptKeyRow(ctx context.Context, db *gorm.DB, oldKek []byte, newKek []byte, dbKey string) error {
	// A rotation that stopped halfway may already have re-encrypted the row
	updated := &KeyProviderDatabase{db: db, kek: newKek, dbKey: dbKey}
	_, _, err := updated.loadRow(ctx)
	if !errors.Is(err, cryptoutils.ErrDecrypt) {
		return err
	}

	old := &KeyProviderDatabase{db: db, kek: oldKek, dbKey: dbKey}
	_, data, err := old.loadRow(ctx)
	if err != nil || data == nil {
		return err
	}
	return updated.replaceRow(ctx, data)
}

// Compile-time interface check
var _ KeyProvider = (*KeyProviderDatabase)(nil)
