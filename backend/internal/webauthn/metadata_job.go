package webauthn

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/metadata"
	"github.com/italypaleale/francis/builtin/cronjob"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/pocket-id/pocket-id/backend/internal/appconfig"
	"github.com/pocket-id/pocket-id/backend/internal/model"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
)

const (
	// attestationMetadataPath is overwritten in place, because replicas read the blob as a whole and every backend replaces a file atomically
	attestationMetadataPath = storage.FidoMetadataPrefix + "/mds.jwt"
	// displayMetadataPathPrefix is followed by the serial, because replicas read icons by their offset and a version must never change under them
	displayMetadataPathPrefix = storage.FidoMetadataPrefix + "/c-mds-"

	// attestationMetadataKey and displayMetadataKey are the kv rows that tell the replicas which version of a blob is current
	attestationMetadataKey = "fido_mds"
	displayMetadataKey     = "fido_cmds"

	// handPlacedDisplayMetadataPath is where an admin places the C-MDS blob by hand while its download is disabled, because downloaded versions carry their serial in the name
	// A hand-placed MDS3 blob goes to attestationMetadataPath, where downloads also go
	handPlacedDisplayMetadataPath = storage.FidoMetadataPrefix + "/c-mds.json"

	// metadataJobInterval is how often the downloader checks whether a blob is due
	// FIDO's MDS changelog limits MDS3 to one download per hour and IP address, and C-MDS blocks a second download too, for an undocumented time
	metadataJobInterval = time.Hour
	// metadataRetryInterval keeps a run that a registration triggered from repeating a failed download, and ends in time for the scheduled run after a failed scheduled one
	// A download that fails in a triggered run waits for the first scheduled run after its retry time, up to two hours later
	metadataRetryInterval = metadataJobInterval - 5*time.Minute
	// displayMetadataRefreshInterval is how often the C-MDS blob is checked for a newer serial
	// The names and icons are only displayed, so a new authenticator showing up a few days late is worth fewer requests to a rate-limited service
	displayMetadataRefreshInterval = 7 * 24 * time.Hour
	// displayMetadataGracePeriod is how long a new C-MDS version is current before the older ones are deleted
	// It has to be longer than displayMetadataReloadInterval, so no replica still reads icons from them
	displayMetadataGracePeriod = time.Hour

	// attestationMetadataMaxSize caps the download of the MDS3 blob, which was 11 MB at the end of 2026
	attestationMetadataMaxSize = 64 << 20
	// displayMetadataMaxSize caps the download of the C-MDS blob, which was 5.5 MB at the end of 2026
	displayMetadataMaxSize = 20 << 20
)

// metadataState is what the cluster knows about one FIDO blob, stored as JSON in its kv row
type metadataState struct {
	// Serial is the number FIDO gave the current version
	Serial int64 `json:"serial"`
	// Path is where the current version is in the file storage, and empty while there is none
	Path string `json:"path"`
	// DueAt is when the blob is due to be downloaded or checked again, which is also when a failed download may be retried
	DueAt time.Time `json:"dueAt"`
}

func loadMetadataState(ctx context.Context, db *gorm.DB, key string) (metadataState, error) {
	var row model.KV
	err := db.WithContext(ctx).Where("key = ?", key).Limit(1).Find(&row).Error

	var state metadataState
	if err == nil && row.Value != nil {
		err = json.Unmarshal([]byte(*row.Value), &state)
	}
	return state, err
}

// metadataBlob describes one of the two FIDO blobs to the downloader
type metadataBlob struct {
	key string
	// url is where the blob is downloaded from, and empty never downloads it
	url     string
	maxSize int64
	// conditional sends the serial of the current version along, so the service can answer with 304 instead of the whole blob
	conditional bool
	// validate checks a blob and returns its serial, where it is saved and when it is due again
	validate func(blob io.Reader) (metadataState, error)
}

// metadataJob downloads the FIDO blobs into the file storage once for the whole cluster, where every replica reads them
// Replicas usually share an IP address, so downloading per replica would leave all but the first one rate-limited
type metadataJob struct {
	db         *gorm.DB
	storage    storage.FileStorage
	httpClient *http.Client
	appConfig  appconfig.AppConfigResolver

	attestation metadataBlob
	display     metadataBlob
}

func newMetadataJob(deps Dependencies, decoder *metadata.Decoder) *metadataJob {
	return &metadataJob{
		db:         deps.DB,
		storage:    deps.FileStorage,
		httpClient: deps.MetadataHTTPClient,
		appConfig:  deps.AppConfig,
		attestation: metadataBlob{
			key:     attestationMetadataKey,
			url:     deps.AttestationMetadataURL,
			maxSize: attestationMetadataMaxSize,
			validate: func(blob io.Reader) (metadataState, error) {
				// Decoding verifies the signature of the blob up to FIDO's root certificate
				payload, err := decoder.Decode(blob)
				if err != nil {
					return metadataState{}, err
				}
				parsed, err := decoder.Parse(payload)
				if err != nil {
					return metadataState{}, err
				}

				// The service may still serve the previous blob past its announced next update, so downloads stay spaced out regardless
				dueAt := parsed.Parsed.NextUpdate
				if retryAt := time.Now().Add(metadataRetryInterval); dueAt.Before(retryAt) {
					dueAt = retryAt
				}
				return metadataState{Serial: int64(parsed.Parsed.Number), Path: attestationMetadataPath, DueAt: dueAt}, nil
			},
		},
		display: metadataBlob{
			key:         displayMetadataKey,
			url:         deps.DisplayMetadataURL,
			maxSize:     displayMetadataMaxSize,
			conditional: true,
			validate: func(blob io.Reader) (metadataState, error) {
				serial, _, err := parseDisplayMetadata(blob)
				if err != nil {
					return metadataState{}, err
				}
				return metadataState{
					Serial: serial,
					Path:   displayMetadataPathPrefix + strconv.FormatInt(serial, 10) + ".json",
					DueAt:  time.Now().Add(displayMetadataRefreshInterval),
				}, nil
			},
		},
	}
}

// cronJob returns the cron job actor that runs the downloader on one replica at a time
func (j *metadataJob) cronJob() (*cronjob.CronJob, error) {
	cronActor, err := cronjob.New(
		"DownloadFidoMetadata",
		cronjob.WithJob(func(ctx context.Context) error {
			j.run(ctx)
			return nil
		}),
		cronjob.WithInterval(metadataJobInterval),
		// Also run right after the job is first registered, so a new instance doesn't wait an hour for the names and icons
		cronjob.WithImmediate(),
		cronjob.WithLogger(slog.Default()),
	)
	if err != nil {
		return nil, fmt.Errorf("error creating FIDO metadata cron job: %w", err)
	}

	return cronActor, nil
}

// run downloads the blob that is due, the one for attestations first, and deletes the versions no replica reads anymore
// It reports failures in the log only, because Francis would retry a failed run and send FIDO another request
func (j *metadataJob) run(ctx context.Context) {
	// List the stored blobs once, to notice a missing one and to find the outdated ones
	objects, err := j.storage.List(ctx, storage.FidoMetadataPrefix)
	if err != nil && !storage.IsNotExist(err) {
		slog.WarnContext(ctx, "Failed to list the stored FIDO metadata", slog.Any("error", err))
		return
	}
	stored := make(map[string]time.Time, len(objects))
	for _, object := range objects {
		stored[object.Path] = object.ModTime
	}

	// Only instances that require attestation need the MDS3 blob, and they can't register a passkey without it
	dbConfig, err := j.appConfig.GetConfig(ctx)
	if err != nil {
		slog.WarnContext(ctx, "Failed to load the app configuration for the FIDO metadata", slog.Any("error", err))
		return
	}
	if _, required := requiredAttestation(dbConfig); required {
		j.refresh(ctx, j.attestation, stored)
	}

	// The two services rate-limit separately, so both blobs can be downloaded in the same run
	j.refresh(ctx, j.display, stored)

	// Delete the C-MDS versions that the replicas had time to move on from, which FIDO's terms of use also ask for
	current, err := loadMetadataState(ctx, j.db, displayMetadataKey)
	currentSince, isStored := stored[current.Path]
	if err != nil || !isStored || time.Since(currentSince) < displayMetadataGracePeriod {
		return
	}
	for path := range stored {
		if path == current.Path || !strings.HasPrefix(path, displayMetadataPathPrefix) {
			continue
		}
		err = j.storage.Delete(ctx, path)
		if err != nil {
			slog.WarnContext(ctx, "Failed to delete outdated FIDO convenience metadata", slog.String("path", path), slog.Any("error", err))
		}
	}
}

// refresh brings one blob up to date in the file storage
func (j *metadataJob) refresh(ctx context.Context, blob metadataBlob, stored map[string]time.Time) {
	log := slog.With(slog.String("blob", blob.key))

	// Downloads of this blob are disabled, so replicas read the file an admin placed in the file storage
	if blob.url == "" {
		return
	}

	state, err := loadMetadataState(ctx, j.db, blob.key)
	if err != nil {
		log.WarnContext(ctx, "Failed to load the state of the FIDO metadata", slog.Any("error", err))
		return
	}
	previous := state

	// A row that points at a missing file, for example after a backup was restored, counts as no blob at all
	if _, isStored := stored[state.Path]; state.Path != "" && !isStored {
		state = metadataState{}
	}

	// Download the blob once it is due, and wait before retrying after a failure because the service rate-limits downloads
	if !time.Now().Before(state.DueAt) {
		downloaded, err := j.download(ctx, blob, state)
		if err != nil {
			log.WarnContext(ctx, "Failed to download the FIDO metadata", slog.Any("error", err))
			state.DueAt = time.Now().Add(metadataRetryInterval)
		} else {
			// A version saved in this run is new, even if an earlier run that couldn't update the row already saved it, so the cleanup waits its grace period
			if downloaded.Path != state.Path {
				stored[downloaded.Path] = time.Now()
			}
			state = downloaded
		}
	}

	// Tell the replicas only now that the blob is saved, so the row never points at a missing file
	if state != previous {
		value, err := json.Marshal(state)
		if err == nil {
			err = j.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&model.KV{Key: blob.key, Value: new(string(value))}).Error
		}
		if err != nil {
			log.WarnContext(ctx, "Failed to store the state of the FIDO metadata", slog.Any("error", err))
		}
	}
}

// download fetches a blob and saves it, and returns the state unchanged but for its due time when the service reports that the current version is still the latest
func (j *metadataJob) download(ctx context.Context, blob metadataBlob, state metadataState) (metadataState, error) {
	// Ask for the blob only if it is newer than the stored version, where the service supports that
	u, err := url.Parse(blob.url)
	if err != nil {
		return metadataState{}, fmt.Errorf("invalid URL: %w", err)
	}
	conditional := blob.conditional && state.Path != ""
	if conditional {
		query := u.Query()
		query.Set("localCopySerial", strconv.FormatInt(state.Serial, 10))
		u.RawQuery = query.Encode()
	}

	// Request the blob
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return metadataState{}, err
	}
	resp, err := j.httpClient.Do(req)
	if err != nil {
		return metadataState{}, err
	}
	defer resp.Body.Close()

	// Save a new blob, and count a 304 as confirmation only after asking for one, so a stray one can't postpone the first download
	switch {
	case resp.StatusCode == http.StatusOK:
		return j.save(ctx, blob, state, resp.Body)
	case resp.StatusCode == http.StatusNotModified && conditional:
		state.DueAt = time.Now().Add(displayMetadataRefreshInterval)
		return state, nil
	default:
		return metadataState{}, fmt.Errorf("unexpected status %s", resp.Status)
	}
}

// save validates a blob and saves it to the file storage unless it is no newer than the current version
// Only a valid blob replaces the current one, so a broken or forged download leaves a working copy behind
func (j *metadataJob) save(ctx context.Context, blob metadataBlob, current metadataState, data io.Reader) (metadataState, error) {
	// Stream the blob to disk instead of into memory, because it is read twice
	file, err := os.CreateTemp("", "pocket-id-fido-*")
	if err != nil {
		return metadataState{}, err
	}
	defer os.Remove(file.Name())
	defer file.Close()

	// Copy one byte past the cap, so an oversized blob is reported as such instead of as a truncated one
	size, err := io.Copy(file, io.LimitReader(data, blob.maxSize+1))
	if err != nil {
		return metadataState{}, err
	}
	if size > blob.maxSize {
		return metadataState{}, fmt.Errorf("the blob is larger than %d MB", blob.maxSize>>20)
	}

	_, err = file.Seek(0, io.SeekStart)
	if err != nil {
		return metadataState{}, err
	}
	state, err := blob.validate(file)
	if err != nil {
		return metadataState{}, err
	}

	// A blob that isn't newer only moves the due time, so an outdated mirror can't roll back revocations and replicas keep reading icons from an unchanged file
	if current.Path != "" && state.Serial <= current.Serial {
		current.DueAt = state.DueAt
		return current, nil
	}

	_, err = file.Seek(0, io.SeekStart)
	if err != nil {
		return metadataState{}, err
	}
	return state, j.storage.Save(ctx, state.Path, file)
}
