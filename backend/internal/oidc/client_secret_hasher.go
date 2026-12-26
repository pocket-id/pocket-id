package oidc

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"runtime"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"

	"github.com/pocket-id/pocket-id/backend/internal/model"
)

// errUnsupportedHashAlgorithm is returned when a stored hash carries an algorithm this build cannot verify
var errUnsupportedHashAlgorithm = errors.New("unsupported client secret hash algorithm")

// bcryptSlots limits the concurrent bcrypt comparisons, because each takes a noticeable part of a second of CPU time and anyone can start one by naming a client
var bcryptSlots = make(chan struct{}, max(1, runtime.GOMAXPROCS(0)/2))

// verifiedBcryptSecrets maps the bcrypt hashes whose secret was presented to the SHA-256 sum of that secret, so a client in use needs no further slot and nobody can keep it waiting with wrong secrets
var verifiedBcryptSecrets sync.Map

// clientSecretHasher verifies client secrets against the hashes stored in the client's credentials document
// Fosite hands it the encoded hashes produced by model.ClientSecret.EncodedHash, which carry the algorithm they were computed with
type clientSecretHasher struct{}

// Compare checks a presented client secret against a stored, algorithm-prefixed hash
func (clientSecretHasher) Compare(ctx context.Context, hash []byte, data []byte) error {
	algorithm, encoded, found := strings.Cut(string(hash), ":")
	if !found {
		return errUnsupportedHashAlgorithm
	}

	sum := sha256.Sum256(data)
	switch model.ClientSecretHashAlgorithm(algorithm) {
	case model.ClientSecretHashSHA256:
		if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(encoded)) != 1 {
			return errors.New("client secret does not match")
		}
		return nil
	case model.ClientSecretHashBcrypt:
		// Legacy hashes migrated from the single-secret column, which cannot be re-hashed because the secret's value is not recoverable
		verified, ok := verifiedBcryptSecrets.Load(encoded)
		if ok {
			if verified != sum {
				return errors.New("client secret does not match")
			}
			return nil
		}

		select {
		case bcryptSlots <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
		defer func() { <-bcryptSlots }()
		err := bcrypt.CompareHashAndPassword([]byte(encoded), data)
		if err != nil {
			return err
		}
		verifiedBcryptSecrets.Store(encoded, sum)
		return nil
	default:
		return errUnsupportedHashAlgorithm
	}
}
