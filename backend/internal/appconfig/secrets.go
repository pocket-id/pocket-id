package appconfig

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/italypaleale/francis/actor"

	datatype "github.com/pocket-id/pocket-id/backend/internal/model/types"
)

// encryptedSecretPrefix marks the sensitive values that are encrypted in the actor state
const encryptedSecretPrefix = "encrypted:"

// encryptSecrets returns a copy of the config with its sensitive values encrypted with the ENCRYPTION_KEY
func (m *AppConfigModel) encryptSecrets() (*AppConfigModel, error) {
	return m.mapSecrets(func(value string) (string, error) {
		encrypted, err := datatype.EncryptedString(value).Value()
		if err != nil {
			return "", err
		}
		return encryptedSecretPrefix + fmt.Sprint(encrypted), nil
	})
}

// decryptSecrets returns a copy of the config with its encrypted sensitive values decrypted
// A replica decrypts the secrets the actor returned as stored, which happens when the actor runs an older version that does not know them
func (m *AppConfigModel) decryptSecrets() (*AppConfigModel, error) {
	return m.mapSecrets(func(value string) (string, error) {
		if !strings.HasPrefix(value, encryptedSecretPrefix) {
			return value, nil
		}
		var decrypted datatype.EncryptedString
		err := decrypted.Scan(strings.TrimPrefix(value, encryptedSecretPrefix))
		return string(decrypted), err
	})
}

// mapSecrets returns a copy of the config with fn applied to each sensitive value that is set
func (m *AppConfigModel) mapSecrets(fn func(value string) (string, error)) (*AppConfigModel, error) {
	clone := m.Clone()
	rv := reflect.ValueOf(clone).Elem()
	for i := range rv.NumField() {
		field := rv.Type().Field(i)
		if field.Tag.Get("sensitive") != "true" || rv.Field(i).String() == "" {
			continue
		}

		value, err := fn(rv.Field(i).String())
		if err != nil {
			return nil, fmt.Errorf("failed to process the value of %s: %w", field.Name, err)
		}
		rv.Field(i).SetString(value)
	}

	return clone, nil
}

// ReencryptSecrets returns the saved config with its encrypted values re-encrypted from oldKey to newKey, or nil if no config is saved yet
// It goes by the prefix instead of the sensitive fields, so it also re-encrypts the secrets of a newer version
// The keys are the ones datatype.DeriveEncryptedStringKey derives from the old and the new ENCRYPTION_KEY
func ReencryptSecrets(ctx context.Context, store actor.Host, oldKey []byte, newKey []byte) (map[string]string, error) {
	var state map[string]string
	err := store.GetState(ctx, AppConfigActorType, actor.SingletonActorID, &state)
	if errors.Is(err, actor.ErrStateNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("failed to load the app config: %w", err)
	}

	for key, value := range state {
		ciphertext, encrypted := strings.CutPrefix(value, encryptedSecretPrefix)
		if !encrypted {
			continue
		}

		// A rotation that stopped halfway may already have re-encrypted the value
		_, err := datatype.DecryptEncryptedStringWithKey(newKey, ciphertext)
		if err == nil {
			continue
		}

		decrypted, err := datatype.DecryptEncryptedStringWithKey(oldKey, ciphertext)
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt the value of %s: %w", key, err)
		}
		reencrypted, err := datatype.EncryptEncryptedStringWithKey(newKey, decrypted)
		if err != nil {
			return nil, fmt.Errorf("failed to encrypt the value of %s: %w", key, err)
		}
		state[key] = encryptedSecretPrefix + reencrypted
	}
	return state, nil
}
