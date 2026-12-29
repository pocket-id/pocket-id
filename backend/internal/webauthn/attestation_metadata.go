package webauthn

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/go-webauthn/webauthn/metadata"
	"github.com/go-webauthn/webauthn/metadata/providers/memory"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/kv"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
)

// errUnverifiedAttestationMetadata marks a stored blob that was read but failed verification
var errUnverifiedAttestationMetadata = errors.New("the FIDO metadata can't be verified")

// attestationMetadata loads the FIDO Metadata Service (MDS3) blob that attestations are verified against
// It is loaded on first use, so instances that don't require attestation never hold it in memory
type attestationMetadata struct {
	db      *gorm.DB
	storage storage.FileStorage
	// handPlacedPath is the file an admin places in the file storage while downloads are disabled, and empty otherwise
	handPlacedPath string
	decoder        *metadata.Decoder
	// trigger asks the cluster's downloader to run now, and is nil while there is none
	trigger func(ctx context.Context) error

	mu     sync.Mutex
	loaded metadata.Provider
	// serial is the version of the loaded blob according to the kv row, which stays zero for a hand-placed one
	serial int64
}

// provider returns the metadata to verify an attestation against, which it loads on the first call and again after the cluster downloaded a newer blob
func (m *attestationMetadata) provider(ctx context.Context) (metadata.Provider, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Find the current version, which the downloader names in the kv row
	state := metadataState{Path: m.handPlacedPath}
	if m.handPlacedPath == "" {
		var err error
		state, err = kv.Load[metadataState](ctx, m.db, attestationMetadataKey)
		if err != nil && m.loaded == nil {
			return nil, err
		}
	}
	if m.loaded != nil && (state.Path == "" || state.Serial == m.serial) {
		return m.loaded, nil
	}

	// Load the blob, and keep verifying against the previous one if that fails
	provider, err := m.load(ctx, state.Path)
	if err == nil {
		m.loaded, m.serial = provider, state.Serial
		return provider, nil
	}
	if m.loaded != nil {
		slog.WarnContext(ctx, "Failed to load the FIDO metadata", slog.Any("error", err))
		return m.loaded, nil
	}
	if m.handPlacedPath != "" {
		return nil, fmt.Errorf("FIDO metadata is unavailable because downloads are disabled and it wasn't placed at %s in the file storage: %w", m.handPlacedPath, err)
	}

	// A downloaded blob that fails verification, for example after FIDO's signing certificate expired, is deleted, so the downloader replaces it instead of waiting for its next update
	if errors.Is(err, errUnverifiedAttestationMetadata) {
		deleteErr := m.storage.Delete(ctx, state.Path)
		if deleteErr != nil {
			slog.WarnContext(ctx, "Failed to delete the FIDO metadata that can't be verified", slog.Any("error", deleteErr))
		}
	}

	// Without a blob the downloader runs right away instead of at its next hour, and it does nothing while it waits to retry a failed download
	if m.trigger != nil {
		triggerErr := m.trigger(ctx)
		if triggerErr != nil {
			slog.WarnContext(ctx, "Failed to trigger the FIDO metadata download", slog.Any("error", triggerErr))
		}
	}
	return nil, fmt.Errorf("FIDO metadata is unavailable: %w", err)
}

// load reads a blob from the storage and verifies its signature
func (m *attestationMetadata) load(ctx context.Context, path string) (metadata.Provider, error) {
	if path == "" {
		return nil, errors.New("it hasn't been downloaded yet")
	}

	blob, _, err := m.storage.Open(ctx, path)
	if err != nil {
		return nil, err
	}
	defer blob.Close()

	payload, err := m.decoder.Decode(blob)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUnverifiedAttestationMetadata, err)
	}
	parsed, err := m.decoder.Parse(payload)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUnverifiedAttestationMetadata, err)
	}

	entries := parsed.ToMap()
	roots := make(map[string]*x509.Certificate)
	for _, entry := range entries {
		// Names and icons come from the display metadata, so the icons of the statements, about half of the blob in memory, are dropped
		statement := &entry.MetadataStatement
		statement.Icon, statement.IconDark, statement.ProviderLogoLight, statement.ProviderLogoDark = nil, nil, nil, nil

		// Vendors list the same roots for each of their models, so identical roots share one parsed certificate, which verification only reads
		for i, root := range statement.AttestationRootCertificates {
			shared, ok := roots[string(root.Raw)]
			if !ok {
				roots[string(root.Raw)] = root
				continue
			}
			statement.AttestationRootCertificates[i] = shared
		}
	}

	// The memory provider's defaults require an entry for the AAGUID, a chain to its roots, an undesired-free status and a listed attestation type
	return memory.New(memory.WithMetadata(entries))
}
