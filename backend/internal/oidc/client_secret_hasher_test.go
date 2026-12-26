package oidc

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/utils"
)

func TestClientSecretHasherCompare(t *testing.T) {
	const value = "client-secret-value"

	bcryptHash, err := bcrypt.GenerateFromPassword([]byte(value), bcrypt.MinCost)
	require.NoError(t, err)

	for _, test := range []struct {
		name    string
		hash    string
		data    string
		wantErr bool
	}{
		{
			name: "matching SHA-256 hash",
			hash: "sha256:" + utils.CreateSha256Hash(value),
			data: value,
		},
		{
			name:    "SHA-256 hash of another secret",
			hash:    "sha256:" + utils.CreateSha256Hash(value),
			data:    "some-other-value",
			wantErr: true,
		},
		{
			name: "bcrypt hash migrated from the single-secret column",
			hash: "bcrypt:" + string(bcryptHash),
			data: value,
		},
		{
			name:    "bcrypt hash of another secret",
			hash:    "bcrypt:" + string(bcryptHash),
			data:    "some-other-value",
			wantErr: true,
		},
		{
			name:    "hash without an algorithm",
			hash:    utils.CreateSha256Hash(value),
			data:    value,
			wantErr: true,
		},
		{
			name:    "unknown algorithm",
			hash:    "md5:" + utils.CreateSha256Hash(value),
			data:    value,
			wantErr: true,
		},
		{
			name:    "empty hash, as returned for a client without secrets",
			hash:    "",
			data:    value,
			wantErr: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := clientSecretHasher{}.Compare(t.Context(), []byte(test.hash), []byte(test.data))
			if test.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestClientSecretHasherAcceptsModelEncoding(t *testing.T) {
	const value = "client-secret-value"

	secret := model.ClientSecret{
		Algorithm: model.ClientSecretHashSHA256,
		Hash:      utils.CreateSha256Hash(value),
	}
	err := clientSecretHasher{}.Compare(t.Context(), secret.EncodedHash(), []byte(value))
	require.NoError(t, err)
}

func TestClientSecretHasherStopsWaitingWhenTheRequestIsGone(t *testing.T) {
	hash := newBcryptHash(t)
	occupyBcryptSlots(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := clientSecretHasher{}.Compare(ctx, hash, []byte("client-secret-value"))
	require.ErrorIs(t, err, context.Canceled)
}

// Anyone can fill the slots by sending wrong secrets, which must not keep a client in use from signing in
func TestClientSecretHasherNeedsNoSlotForAVerifiedSecret(t *testing.T) {
	hash := newBcryptHash(t)
	require.NoError(t, clientSecretHasher{}.Compare(t.Context(), hash, []byte("client-secret-value")))
	occupyBcryptSlots(t)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	require.NoError(t, clientSecretHasher{}.Compare(ctx, hash, []byte("client-secret-value")))
	err := clientSecretHasher{}.Compare(ctx, hash, []byte("some-other-value"))
	require.ErrorContains(t, err, "does not match")
}

func newBcryptHash(t *testing.T) []byte {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("client-secret-value"), bcrypt.MinCost)
	require.NoError(t, err)
	return append([]byte("bcrypt:"), hash...)
}

func occupyBcryptSlots(t *testing.T) {
	t.Helper()
	for range cap(bcryptSlots) {
		bcryptSlots <- struct{}{}
	}
	t.Cleanup(func() {
		for range cap(bcryptSlots) {
			<-bcryptSlots
		}
	})
}
