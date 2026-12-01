package webauthn

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/metadata"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pocket-id/pocket-id/backend/internal/storage"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

// exampleAttestationBlob returns the example blob of the MDS3 specification and a decoder that trusts the example root that signed it
func exampleAttestationBlob(t *testing.T) (string, *metadata.Decoder) {
	t.Helper()

	blob, err := os.ReadFile("testdata/example-mds.jwt")
	require.NoError(t, err)
	decoder, err := metadata.NewDecoder(metadata.WithIgnoreEntryParsingErrors(), metadata.WithRootCertificate(metadata.ExampleMDSRoot))
	require.NoError(t, err)
	return string(blob), decoder
}

// newTestStorage opens a file storage in dir and closes it before the test's temporary directories are removed, which Windows refuses while the storage holds the folder open
func newTestStorage(t *testing.T, dir string) storage.FileStorage {
	t.Helper()

	store, err := storage.NewFilesystemStorage(dir)
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, store.Close())
	})
	return store
}

func TestAttestationMetadataFollowsTheVersionsOfTheCluster(t *testing.T) {
	blob, decoder := exampleAttestationBlob(t)
	db := testutils.NewDatabaseForTest(t)
	store := newTestStorage(t, t.TempDir())
	triggered := 0
	m := &attestationMetadata{db: db, storage: store, decoder: decoder, trigger: func(context.Context) error {
		triggered++
		return nil
	}}

	// Without a blob the registration fails and the downloader is asked to run
	_, err := m.provider(t.Context())
	require.ErrorContains(t, err, "hasn't been downloaded yet")
	require.Equal(t, 1, triggered)

	require.NoError(t, store.Save(t.Context(), attestationMetadataPath, strings.NewReader(blob)))
	saveTestMetadataState(t, db, attestationMetadataKey, metadataState{Serial: 15, Path: attestationMetadataPath})
	loaded, err := m.provider(t.Context())
	require.NoError(t, err)
	entry, err := loaded.GetEntry(t.Context(), uuid.MustParse("0132d110-bf4e-4208-a403-ab4f5f12efe5"))
	require.NoError(t, err)
	require.NotNil(t, entry)
	assert.Empty(t, entry.MetadataStatement.Icon)

	// The same version isn't loaded again
	again, err := m.provider(t.Context())
	require.NoError(t, err)
	assert.Same(t, loaded, again)

	// A newer version that can't be verified leaves the loaded one in use
	require.NoError(t, store.Save(t.Context(), attestationMetadataPath, strings.NewReader("not a jwt")))
	saveTestMetadataState(t, db, attestationMetadataKey, metadataState{Serial: 16, Path: attestationMetadataPath})
	again, err = m.provider(t.Context())
	require.NoError(t, err)
	assert.Same(t, loaded, again)

	// A newer version replaces the loaded one
	require.NoError(t, store.Save(t.Context(), attestationMetadataPath, strings.NewReader(blob)))
	again, err = m.provider(t.Context())
	require.NoError(t, err)
	assert.NotSame(t, loaded, again)
	assert.Equal(t, 1, triggered)
}

func TestAttestationMetadataDeletesAStoredBlobItCannotVerify(t *testing.T) {
	_, decoder := exampleAttestationBlob(t)
	db := testutils.NewDatabaseForTest(t)
	store := newTestStorage(t, t.TempDir())
	triggered := 0
	m := &attestationMetadata{db: db, storage: store, decoder: decoder, trigger: func(context.Context) error {
		triggered++
		return nil
	}}
	require.NoError(t, store.Save(t.Context(), attestationMetadataPath, strings.NewReader("not a jwt")))
	saveTestMetadataState(t, db, attestationMetadataKey, metadataState{Serial: 15, Path: attestationMetadataPath})

	// The downloader only replaces a blob before its next update when the blob is missing
	_, err := m.provider(t.Context())
	require.ErrorIs(t, err, errUnverifiedAttestationMetadata)
	require.Equal(t, 1, triggered)
	_, _, err = store.Open(t.Context(), attestationMetadataPath)
	require.True(t, storage.IsNotExist(err))
}

func TestAttestationMetadataReadsTheHandPlacedBlobWithoutDownloads(t *testing.T) {
	blob, decoder := exampleAttestationBlob(t)
	store := newTestStorage(t, t.TempDir())
	m := &attestationMetadata{storage: store, handPlacedPath: attestationMetadataPath, decoder: decoder}

	_, err := m.provider(t.Context())
	require.ErrorContains(t, err, "downloads are disabled")

	require.NoError(t, store.Save(t.Context(), attestationMetadataPath, strings.NewReader(blob)))
	loaded, err := m.provider(t.Context())
	require.NoError(t, err)
	require.NotNil(t, loaded)
}
