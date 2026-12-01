package webauthn

import (
	"errors"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/metadata"
	"github.com/go-webauthn/webauthn/metadata/providers/memory"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAttestationMetadataWaitsBeforeRetryingAFailedDownload(t *testing.T) {
	var requests atomic.Int32
	m := &attestationMetadata{
		httpClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			requests.Add(1)
			return nil, errors.New("too many requests")
		})},
		url:  "https://mds.example.com",
		path: t.TempDir() + "/fido-mds.jwt",
	}

	_, err := m.provider()
	require.Error(t, err)
	_, err = m.provider()
	require.ErrorContains(t, err, "too many requests", "the error while waiting should still name the failed download")

	assert.Equal(t, int32(1), requests.Load())
}

func TestAttestationMetadataReplacesAnUnreadableCache(t *testing.T) {
	var requests atomic.Int32
	m := &attestationMetadata{
		httpClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			requests.Add(1)
			return nil, errors.New("offline")
		})},
		url:  "https://mds.example.com",
		path: t.TempDir() + "/fido-mds.jwt",
	}
	require.NoError(t, os.WriteFile(m.path, []byte("not a jwt"), 0600))

	// The unreadable blob is removed without a download, because the provider fails on it before downloading
	_, err := m.provider()
	require.Error(t, err)
	assert.NoFileExists(t, m.path)
	assert.Zero(t, requests.Load())

	// The next registration downloads a new blob instead of waiting for the retry interval
	_, err = m.provider()
	require.ErrorContains(t, err, "offline")
	assert.Equal(t, int32(1), requests.Load())
}

func TestAttestationMetadataRefreshesInTheBackground(t *testing.T) {
	release := make(chan struct{})
	var requests atomic.Int32
	stale, err := memory.New(memory.WithMetadata(map[uuid.UUID]*metadata.Entry{}))
	require.NoError(t, err)
	m := &attestationMetadata{
		httpClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			requests.Add(1)
			<-release
			return nil, errors.New("offline")
		})},
		url:    "https://mds.example.com",
		path:   t.TempDir() + "/fido-mds.jwt",
		loaded: stale,
	}

	// Registrations get the outdated metadata without waiting while a single refresh is still downloading
	for range 2 {
		provider, err := m.provider()
		require.NoError(t, err)
		assert.Same(t, stale, provider)
	}

	// The failed refresh keeps the outdated metadata
	close(release)
	require.Eventually(t, func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return !m.refreshing
	}, time.Second, 10*time.Millisecond)
	assert.Same(t, stale, m.loaded)
	assert.Equal(t, int32(1), requests.Load())
}

func TestAttestationMetadataNeverDownloadsWithoutAURL(t *testing.T) {
	var requests atomic.Int32
	m := &attestationMetadata{
		httpClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			requests.Add(1)
			return nil, errors.New("offline")
		})},
		path: t.TempDir() + "/fido-mds.jwt",
	}

	_, err := m.provider()
	require.ErrorContains(t, err, "downloads are disabled")
	assert.Zero(t, requests.Load())
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}
