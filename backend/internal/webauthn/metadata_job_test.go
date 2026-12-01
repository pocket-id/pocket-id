package webauthn

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func saveTestMetadataState(t *testing.T, db *gorm.DB, key string, state metadataState) {
	t.Helper()

	value, err := json.Marshal(state)
	require.NoError(t, err)
	require.NoError(t, db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&model.KV{Key: key, Value: new(string(value))}).Error)
}

// testMetadataJob is a downloader whose requests to FIDO are recorded and answered by respond
type testMetadataJob struct {
	*metadataJob

	// storagePath is the folder of the file storage
	storagePath string
	requests    []string
	respond     func(url string) (status int, body string)
}

func newTestMetadataJob(t *testing.T, attestation appconfig.AppConfigValue) *testMetadataJob {
	t.Helper()

	job := &testMetadataJob{storagePath: t.TempDir()}
	store, err := storage.NewFilesystemStorage(job.storagePath)
	require.NoError(t, err)
	_, decoder := exampleAttestationBlob(t)

	job.metadataJob = newMetadataJob(Dependencies{
		DB:          testutils.NewDatabaseForTest(t),
		FileStorage: store,
		MetadataHTTPClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			job.requests = append(job.requests, req.URL.String())
			status, body := job.respond(req.URL.String())
			return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(strings.NewReader(body))}, nil
		})},
		AttestationMetadataURL: "https://mds.example.com",
		DisplayMetadataURL:     "https://c-mds.example.com/",
		AppConfig:              appconfig.StaticResolver{Config: &appconfig.AppConfigModel{WebauthnAttestation: attestation}},
	}, decoder)
	return job
}

func (j *testMetadataJob) state(t *testing.T, key string) metadataState {
	t.Helper()

	state, err := loadMetadataState(t.Context(), j.db, key)
	require.NoError(t, err)
	return state
}

func (j *testMetadataJob) stored(t *testing.T, path string) string {
	t.Helper()

	file, _, err := j.storage.Open(t.Context(), path)
	require.NoError(t, err)
	defer file.Close()
	content, err := io.ReadAll(file)
	require.NoError(t, err)
	return string(content)
}

func TestMetadataJobDownloadsTheDisplayMetadata(t *testing.T) {
	job := newTestMetadataJob(t, "none")

	// The first run downloads the whole blob, and not the attestation metadata that nothing requires
	job.respond = func(string) (int, string) { return http.StatusOK, testDisplayBlob }
	job.run(t.Context())
	require.Equal(t, []string{"https://c-mds.example.com/"}, job.requests)
	state := job.state(t, displayMetadataKey)
	require.Equal(t, int64(7), state.Serial)
	require.Equal(t, "fido/c-mds-7.json", state.Path)
	require.WithinDuration(t, time.Now().Add(displayMetadataRefreshInterval), state.DueAt, time.Minute)
	require.Equal(t, testDisplayBlob, job.stored(t, state.Path))
	require.Empty(t, job.state(t, attestationMetadataKey))

	// Nothing is requested before the blob is due again
	job.run(t.Context())
	require.Len(t, job.requests, 1)

	// Once it is due, the service only confirms that the serial is still the latest
	state.DueAt = time.Now().Add(-time.Minute)
	saveTestMetadataState(t, job.db, displayMetadataKey, state)
	job.respond = func(string) (int, string) { return http.StatusNotModified, "" }
	job.run(t.Context())
	require.Equal(t, "https://c-mds.example.com/?localCopySerial=7", job.requests[1])
	checked := job.state(t, displayMetadataKey)
	require.Equal(t, state.Path, checked.Path)
	require.WithinDuration(t, time.Now().Add(displayMetadataRefreshInterval), checked.DueAt, time.Minute)
}

func TestMetadataJobKeepsTheCurrentBlobWhenADownloadFails(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{name: "rate-limited", status: http.StatusTooManyRequests, body: "Too many requests"},
		{name: "truncated blob", status: http.StatusOK, body: `{"no": 8, "broken`},
		{name: "blob without AAGUID keys", status: http.StatusOK, body: `{"no": 8, "entries": [{"friendlyNames": {"en-US": "Another format"}}]}`},
		{name: "blob cut off after an entry", status: http.StatusOK, body: strings.TrimSuffix(strings.TrimSpace(strings.Replace(testDisplayBlob, `"no": 7`, `"no": 8`, 1)), "}")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := newTestMetadataJob(t, "none")
			require.NoError(t, job.storage.Save(t.Context(), "fido/c-mds-7.json", strings.NewReader(testDisplayBlob)))
			saveTestMetadataState(t, job.db, displayMetadataKey, metadataState{Serial: 7, Path: "fido/c-mds-7.json"})

			job.respond = func(string) (int, string) { return tt.status, tt.body }
			job.run(t.Context())
			require.Len(t, job.requests, 1)
			state := job.state(t, displayMetadataKey)
			require.Equal(t, "fido/c-mds-7.json", state.Path)
			require.WithinDuration(t, time.Now().Add(metadataRetryInterval), state.DueAt, time.Minute)
			require.Equal(t, testDisplayBlob, job.stored(t, state.Path))

			// The download isn't retried before the retry interval is over
			job.run(t.Context())
			require.Len(t, job.requests, 1)
		})
	}
}

func TestMetadataJobDownloadsBothBlobsInOneRun(t *testing.T) {
	blob, _ := exampleAttestationBlob(t)
	job := newTestMetadataJob(t, "verified")
	job.respond = func(url string) (int, string) {
		if strings.HasPrefix(url, "https://mds.example.com") {
			return http.StatusOK, blob
		}
		return http.StatusOK, testDisplayBlob
	}

	job.run(t.Context())

	require.Equal(t, []string{"https://mds.example.com", "https://c-mds.example.com/"}, job.requests)
	state := job.state(t, attestationMetadataKey)
	require.Equal(t, metadataState{Serial: 15, Path: attestationMetadataPath, DueAt: state.DueAt}, state)
	require.WithinDuration(t, time.Now().Add(metadataRetryInterval), state.DueAt, time.Minute, "the example blob's next update is long past")
	require.Equal(t, blob, job.stored(t, attestationMetadataPath))
	require.Equal(t, int64(7), job.state(t, displayMetadataKey).Serial)
}

func TestMetadataJobRejectsAttestationMetadataItCannotVerify(t *testing.T) {
	blob, _ := exampleAttestationBlob(t)
	job := newTestMetadataJob(t, "verified")

	// One changed character in the payload breaks the signature
	payloadStart := strings.Index(blob, ".") + 1
	forged := blob[:payloadStart] + "f" + blob[payloadStart+1:]
	job.respond = func(string) (int, string) { return http.StatusOK, forged }
	job.run(t.Context())

	require.Contains(t, job.requests, "https://mds.example.com")
	require.Empty(t, job.state(t, attestationMetadataKey).Path)
	_, _, err := job.storage.Open(t.Context(), attestationMetadataPath)
	require.True(t, storage.IsNotExist(err))
}

func TestMetadataJobDeletesOutdatedDisplayMetadataAfterTheGracePeriod(t *testing.T) {
	job := newTestMetadataJob(t, "none")
	require.NoError(t, job.storage.Save(t.Context(), "fido/c-mds-6.json", strings.NewReader("outdated")))
	require.NoError(t, job.storage.Save(t.Context(), "fido/c-mds-7.json", strings.NewReader(testDisplayBlob)))
	require.NoError(t, job.storage.Save(t.Context(), attestationMetadataPath, strings.NewReader("kept")))
	saveTestMetadataState(t, job.db, displayMetadataKey, metadataState{Serial: 7, Path: "fido/c-mds-7.json", DueAt: time.Now().Add(time.Hour)})

	// Replicas may still read icons from the previous version right after a new one became current
	job.run(t.Context())
	require.Equal(t, "outdated", job.stored(t, "fido/c-mds-6.json"))

	past := time.Now().Add(-displayMetadataGracePeriod - time.Minute)
	require.NoError(t, os.Chtimes(filepath.Join(job.storagePath, "fido", "c-mds-7.json"), past, past))
	job.run(t.Context())
	_, _, err := job.storage.Open(t.Context(), "fido/c-mds-6.json")
	require.True(t, storage.IsNotExist(err))
	require.Equal(t, testDisplayBlob, job.stored(t, "fido/c-mds-7.json"))
	require.Equal(t, "kept", job.stored(t, attestationMetadataPath))
	require.Empty(t, job.requests)
}

func TestMetadataJobDownloadsABlobThatIsMissingFromTheStorage(t *testing.T) {
	job := newTestMetadataJob(t, "none")
	saveTestMetadataState(t, job.db, displayMetadataKey, metadataState{Serial: 7, Path: "fido/c-mds-7.json", DueAt: time.Now().Add(time.Hour)})

	// A backup that was restored brings the row back without the file, which is no reason to ask for a 304
	job.respond = func(string) (int, string) { return http.StatusOK, testDisplayBlob }
	job.run(t.Context())

	require.Equal(t, []string{"https://c-mds.example.com/"}, job.requests)
	require.Equal(t, testDisplayBlob, job.stored(t, job.state(t, displayMetadataKey).Path))
}

func TestMetadataJobLeavesBlobsWithDisabledDownloadsAlone(t *testing.T) {
	job := newTestMetadataJob(t, "verified")
	job.attestation.url, job.display.url = "", ""
	blob, _ := exampleAttestationBlob(t)
	require.NoError(t, job.storage.Save(t.Context(), attestationMetadataPath, strings.NewReader(blob)))
	require.NoError(t, job.storage.Save(t.Context(), handPlacedDisplayMetadataPath, strings.NewReader(testDisplayBlob)))

	job.run(t.Context())

	// The hand-placed blobs stay where the replicas read them
	require.Empty(t, job.requests)
	require.Empty(t, job.state(t, displayMetadataKey))
	require.Equal(t, blob, job.stored(t, attestationMetadataPath))
	require.Equal(t, testDisplayBlob, job.stored(t, handPlacedDisplayMetadataPath))
}

func TestMetadataJobKeepsTheStoredBlobWhenTheDownloadIsNoNewer(t *testing.T) {
	blob, _ := exampleAttestationBlob(t)
	job := newTestMetadataJob(t, "verified")
	require.NoError(t, job.storage.Save(t.Context(), attestationMetadataPath, strings.NewReader("serial 16")))
	saveTestMetadataState(t, job.db, attestationMetadataKey, metadataState{Serial: 16, Path: attestationMetadataPath})
	require.NoError(t, job.storage.Save(t.Context(), "fido/c-mds-7.json", strings.NewReader(testDisplayBlob)))
	saveTestMetadataState(t, job.db, displayMetadataKey, metadataState{Serial: 7, Path: "fido/c-mds-7.json"})

	// An outdated MDS3 blob and a reformatted C-MDS blob with the current serial only move the due times
	job.respond = func(url string) (int, string) {
		if strings.HasPrefix(url, "https://mds.example.com") {
			return http.StatusOK, blob
		}
		return http.StatusOK, strings.ReplaceAll(testDisplayBlob, "\t", " ")
	}
	job.run(t.Context())

	require.Len(t, job.requests, 2)
	attestation := job.state(t, attestationMetadataKey)
	require.Equal(t, int64(16), attestation.Serial)
	require.WithinDuration(t, time.Now().Add(metadataRetryInterval), attestation.DueAt, time.Minute)
	require.Equal(t, "serial 16", job.stored(t, attestationMetadataPath))
	display := job.state(t, displayMetadataKey)
	require.Equal(t, "fido/c-mds-7.json", display.Path)
	require.WithinDuration(t, time.Now().Add(displayMetadataRefreshInterval), display.DueAt, time.Minute)
	require.Equal(t, testDisplayBlob, job.stored(t, "fido/c-mds-7.json"))
}

func TestMetadataJobKeepsThePreviousDisplayMetadataForTheGracePeriodOfALateRow(t *testing.T) {
	job := newTestMetadataJob(t, "none")
	require.NoError(t, job.storage.Save(t.Context(), "fido/c-mds-6.json", strings.NewReader("previous")))
	require.NoError(t, job.storage.Save(t.Context(), "fido/c-mds-7.json", strings.NewReader(testDisplayBlob)))
	saveTestMetadataState(t, job.db, displayMetadataKey, metadataState{Serial: 6, Path: "fido/c-mds-6.json"})

	// An earlier run saved serial 7 long ago but couldn't update the row, so replicas still read icons from serial 6
	past := time.Now().Add(-displayMetadataGracePeriod - time.Minute)
	require.NoError(t, os.Chtimes(filepath.Join(job.storagePath, "fido", "c-mds-7.json"), past, past))
	job.respond = func(string) (int, string) { return http.StatusOK, testDisplayBlob }
	job.run(t.Context())

	require.Equal(t, "fido/c-mds-7.json", job.state(t, displayMetadataKey).Path)
	require.Equal(t, "previous", job.stored(t, "fido/c-mds-6.json"))
}

func TestMetadataJobRetriesAfterAnUnrequested304(t *testing.T) {
	job := newTestMetadataJob(t, "none")

	// Without a stored blob nothing asked for a 304, so it can't confirm a version and must not postpone the first download for a week
	job.respond = func(string) (int, string) { return http.StatusNotModified, "" }
	job.run(t.Context())

	require.Equal(t, []string{"https://c-mds.example.com/"}, job.requests)
	state := job.state(t, displayMetadataKey)
	require.Empty(t, state.Path)
	require.WithinDuration(t, time.Now().Add(metadataRetryInterval), state.DueAt, time.Minute)
}
