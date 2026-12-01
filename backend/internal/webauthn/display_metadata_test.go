package webauthn

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func dataURL(mediaType, content string) string {
	return "data:" + mediaType + ";base64," + base64.StdEncoding.EncodeToString([]byte(content))
}

// testDisplayBlob has one entry for every way the icons can be chosen
var testDisplayBlob = `{
	"no": 7,
	"00000000-0000-0000-0000-00000000000a": {
		"friendlyNames": {"en-US": "Own icons", "de-DE": "Eigene Icons"},
		"icon": "` + dataURL("image/png", "light png") + `",
		"iconDark": "` + dataURL("image/svg+xml", "<svg>dark</svg>") + `",
		"providerLogoLight": "` + dataURL("image/svg+xml", "<svg>provider light</svg>") + `",
		"providerLogoDark": "` + dataURL("image/svg+xml", "<svg>provider dark</svg>") + `"
	},
	"00000000-0000-0000-0000-00000000000B": {
		"friendlyNames": {"en-US": "Provider logos"},
		"providerLogoLight": "` + dataURL("image/svg+xml", "<svg>provider light</svg>") + `",
		"providerLogoDark": "` + dataURL("image/svg+xml", "<svg>provider dark</svg>") + `"
	},
	"00000000-0000-0000-0000-00000000000c": {
		"friendlyNames": {"en-US": "Light only"},
		"icon": "` + strings.TrimRight(dataURL("image/svg+xml", "<svg>light!</svg>"), "=") + `"
	},
	"00000000-0000-0000-0000-00000000000d": {
		"friendlyNames": {"de-DE": "Nur Deutsch"},
		"icon": "` + dataURL("text/html", "<script></script>") + `"
	},
	"00000000-0000-0000-0000-00000000000e": {"friendlyNames": "malformed"},
	"00000000-0000-0000-0000-00000000000f": {
		"friendlyNames": {"en-US": "Escaped"},
		"icon": "` + strings.ReplaceAll(dataURL("image/svg+xml", "<svg>???</svg>"), "/", `\/`) + `"
	}
}`

// loadTestBlob caches the blob in a temporary file and returns the metadata loaded from it
func loadTestBlob(t *testing.T, blob string) *displayMetadata {
	t.Helper()

	m := &displayMetadata{path: filepath.Join(t.TempDir(), "c-mds.json")}
	require.NoError(t, os.WriteFile(m.path, []byte(blob), 0600))
	m.loadCached()
	return m
}

func TestDisplayMetadataLookups(t *testing.T) {
	m := loadTestBlob(t, testDisplayBlob)
	require.EqualValues(t, 7, m.serial)

	icon := func(aaguid string, light bool) string {
		mediaType, data, err := m.icon(aaguid, light)
		if err != nil {
			require.ErrorIs(t, err, os.ErrNotExist)
			return ""
		}
		return mediaType + " " + string(data)
	}

	tests := []struct {
		name      string
		aaguid    string
		wantName  string
		wantLight string
		wantDark  string
	}{
		{
			name:      "own icons win over the provider logos",
			aaguid:    "00000000-0000-0000-0000-00000000000a",
			wantName:  "Own icons",
			wantLight: "image/png light png",
			wantDark:  "image/svg+xml <svg>dark</svg>",
		},
		{
			name:      "provider logos stand in for missing icons and the AAGUID is lowercased",
			aaguid:    "00000000-0000-0000-0000-00000000000b",
			wantName:  "Provider logos",
			wantLight: "image/svg+xml <svg>provider light</svg>",
			wantDark:  "image/svg+xml <svg>provider dark</svg>",
		},
		{
			name:      "dark falls back to the light icon",
			aaguid:    "00000000-0000-0000-0000-00000000000c",
			wantName:  "Light only",
			wantLight: "image/svg+xml <svg>light!</svg>",
			wantDark:  "image/svg+xml <svg>light!</svg>",
		},
		{
			name:      "escaped JSON string",
			aaguid:    "00000000-0000-0000-0000-00000000000f",
			wantName:  "Escaped",
			wantLight: "image/svg+xml <svg>???</svg>",
			wantDark:  "image/svg+xml <svg>???</svg>",
		},
		{
			name:   "no English name and an icon type outside PNG and SVG",
			aaguid: "00000000-0000-0000-0000-00000000000d",
		},
		{
			name:   "malformed entry",
			aaguid: "00000000-0000-0000-0000-00000000000e",
		},
		{
			name:   "unknown AAGUID",
			aaguid: "ffffffff-ffff-ffff-ffff-ffffffffffff",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantName, m.lookup(tt.aaguid).name)
			assert.Equal(t, tt.wantLight, icon(tt.aaguid, true))
			assert.Equal(t, tt.wantDark, icon(tt.aaguid, false))
		})
	}
}

func TestParseDisplayMetadataRequiresSerial(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c-mds.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"00000000-0000-0000-0000-00000000000a": {}}`), 0600))

	_, _, err := parseDisplayMetadata(path)
	require.EqualError(t, err, "the blob has no serial number")
}

func TestDisplayMetadataRun(t *testing.T) {
	t.Run("downloads when due and waits longer after a failure", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			// The first download is rate-limited and the later ones succeed
			var requests atomic.Int32
			m := &displayMetadata{
				httpClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					if requests.Add(1) == 1 {
						return &http.Response{StatusCode: http.StatusTooManyRequests, Body: http.NoBody}, nil
					}
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(testDisplayBlob))}, nil
				})},
				url:  "https://c-mds.example.com/",
				path: filepath.Join(t.TempDir(), "c-mds.json"),
			}
			ctx, cancel := context.WithCancel(t.Context())
			stopped := make(chan struct{})
			go func() {
				defer close(stopped)
				m.run(ctx)
			}()

			// Nothing is cached, so the blob is downloaded right away
			synctest.Wait()
			require.EqualValues(t, 1, requests.Load())

			// The failed download is retried after the retry interval
			time.Sleep(metadataRetryInterval - time.Minute)
			synctest.Wait()
			require.EqualValues(t, 1, requests.Load())
			time.Sleep(2 * time.Minute)
			synctest.Wait()
			require.EqualValues(t, 2, requests.Load())
			require.Equal(t, "Own icons", m.lookup("00000000-0000-0000-0000-00000000000a").name)

			// The downloaded blob is checked again after the refresh interval
			time.Sleep(displayMetadataRefreshInterval - 2*time.Minute)
			synctest.Wait()
			require.EqualValues(t, 2, requests.Load())
			time.Sleep(2 * time.Minute)
			synctest.Wait()
			require.EqualValues(t, 3, requests.Load())

			cancel()
			<-stopped
		})
	})

	t.Run("without a URL only the cached blob is loaded", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var requests atomic.Int32
			m := &displayMetadata{
				httpClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					requests.Add(1)
					return nil, errors.New("offline")
				})},
				path: filepath.Join(t.TempDir(), "c-mds.json"),
			}
			require.NoError(t, os.WriteFile(m.path, []byte(testDisplayBlob), 0600))
			ctx, cancel := context.WithCancel(t.Context())
			stopped := make(chan struct{})
			go func() {
				defer close(stopped)
				m.run(ctx)
			}()

			time.Sleep(2 * displayMetadataRefreshInterval)
			synctest.Wait()
			require.Equal(t, "Own icons", m.lookup("00000000-0000-0000-0000-00000000000a").name)
			require.Zero(t, requests.Load())

			cancel()
			<-stopped
		})
	})
}

func TestDisplayMetadataRefresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c-mds.json")

	// Each request is answered with the status and body set by respond, and its URL is recorded
	var requests []string
	var status int
	var body string
	respond := func(s int, b string) {
		status, body = s, b
	}
	m := &displayMetadata{
		httpClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			requests = append(requests, req.URL.String())
			return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(strings.NewReader(body))}, nil
		})},
		url:  "https://c-mds.example.com/",
		path: path,
	}
	var refreshAt time.Time
	refresh := func() {
		refreshAt = m.refresh(t.Context())
	}

	t.Run("download caches the blob", func(t *testing.T) {
		respond(http.StatusOK, testDisplayBlob)
		refresh()

		require.Equal(t, []string{"https://c-mds.example.com/"}, requests)
		require.EqualValues(t, 7, m.serial)
		require.Equal(t, "Light only", m.entries["00000000-0000-0000-0000-00000000000c"].name)
		require.WithinDuration(t, time.Now().Add(displayMetadataRefreshInterval), refreshAt, time.Minute)
		require.FileExists(t, path)
	})

	t.Run("not modified keeps the blob", func(t *testing.T) {
		// Backdate the cached file to see that the check touches it
		past := time.Now().Add(-48 * time.Hour)
		require.NoError(t, os.Chtimes(path, past, past))

		respond(http.StatusNotModified, "")
		refresh()

		require.Equal(t, "https://c-mds.example.com/?localCopySerial=7", requests[len(requests)-1])
		require.EqualValues(t, 7, m.serial)
		require.Len(t, m.entries, 5)
		info, err := os.Stat(path)
		require.NoError(t, err)
		require.WithinDuration(t, time.Now(), info.ModTime(), time.Minute)
	})

	t.Run("failures keep the stale blob and back off", func(t *testing.T) {
		respond(http.StatusTooManyRequests, "Too many requests")
		refresh()
		respond(http.StatusOK, `{"no": 8, "broken`)
		refresh()

		require.EqualValues(t, 7, m.serial)
		require.Len(t, m.entries, 5)
		require.WithinDuration(t, time.Now().Add(metadataRetryInterval), refreshAt, time.Minute)
	})

	t.Run("a newer blob replaces the cached one and its icons", func(t *testing.T) {
		respond(http.StatusOK, `{"no": 8, "00000000-0000-0000-0000-00000000000c": {"icon": "`+dataURL("image/svg+xml", "<svg>new</svg>")+`"}}`)
		refresh()

		require.EqualValues(t, 8, m.serial)
		require.Len(t, m.entries, 1)
		mediaType, data, err := m.icon("00000000-0000-0000-0000-00000000000c", true)
		require.NoError(t, err)
		require.Equal(t, "image/svg+xml <svg>new</svg>", mediaType+" "+string(data))

		// Only the cached blob is left behind
		entries, err := os.ReadDir(filepath.Dir(path))
		require.NoError(t, err)
		require.Len(t, entries, 1)
	})

	t.Run("a restart reads the cached blob without downloading it", func(t *testing.T) {
		restarted := &displayMetadata{url: m.url, path: path}
		refreshAt := restarted.loadCached()

		require.EqualValues(t, 8, restarted.serial)
		require.Len(t, restarted.entries, 1)
		require.WithinDuration(t, time.Now().Add(displayMetadataRefreshInterval), refreshAt, time.Minute)
	})
}
