package webauthn

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// displayMetadataRefreshInterval is how often the C-MDS blob is checked for a newer serial
	// The names and icons are only displayed, so a new authenticator showing up a few days late is worth fewer requests to a rate-limited service
	displayMetadataRefreshInterval = 7 * 24 * time.Hour
	// displayMetadataMaxSize caps the download, which was 5.5 MB at the end of 2026
	displayMetadataMaxSize = 20 << 20
)

// displayEntry is the display name and the icons of an authenticator
type displayEntry struct {
	name      string
	iconLight iconLocation
	iconDark  iconLocation
}

// iconLocation is where the JSON string with the data URL of an icon is in the cached blob, so the icons stay on disk
// A zero length means there is no icon
type iconLocation struct {
	offset int64
	length int
}

// displayMetadata loads the names and icons of authenticators from the FIDO Convenience Metadata Service (C-MDS)
// Each instance downloads and caches the blob itself, because FIDO's terms of use don't allow redistributing it
type displayMetadata struct {
	httpClient *http.Client
	// url is where the blob is downloaded from, and empty never downloads it
	url string
	// path is where the blob is cached across restarts
	path string

	// mu also guards reading icons from the cached blob, so a refresh can't replace it while its icons are located in the previous one
	mu      sync.Mutex
	serial  int64
	entries map[string]displayEntry
}

// run reads the cached blob and then keeps it up to date until the context is canceled
// The names are known shortly after the startup that way, without delaying it
func (m *displayMetadata) run(ctx context.Context) {
	refreshAt := m.loadCached()

	for {
		// Without a URL nothing ever becomes due, so the loop only waits for the shutdown
		var due <-chan time.Time
		if m.url != "" {
			due = time.After(time.Until(refreshAt))
		}

		select {
		case <-ctx.Done():
			return
		case <-due:
		}

		refreshAt = m.refresh(ctx)
	}
}

// lookup returns what is known about the authenticator behind an AAGUID, which is nothing for an unknown one
func (m *displayMetadata) lookup(aaguid string) displayEntry {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.entries[aaguid]
}

// loadCached reads the blob cached by an earlier download or placed there by an admin, and returns when it is due to be checked for a newer serial
// The file's modification time is when the blob was last checked, so a restart doesn't download it again before it is due
func (m *displayMetadata) loadCached() time.Time {
	// A blob that is missing or can't be read is due right away
	serial, entries, err := parseDisplayMetadata(m.path)
	if errors.Is(err, fs.ErrNotExist) {
		return time.Time{}
	}
	if err != nil {
		slog.Warn("Failed to parse the cached FIDO convenience metadata", slog.Any("error", err))
		return time.Time{}
	}

	m.mu.Lock()
	m.serial, m.entries = serial, entries
	m.mu.Unlock()

	// A failed stat only means the blob is checked again right away
	info, err := os.Stat(m.path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime().Add(displayMetadataRefreshInterval)
}

// refresh downloads a newer blob while lookups keep using the loaded one, and returns when the next refresh is due
func (m *displayMetadata) refresh(ctx context.Context) time.Time {
	m.mu.Lock()
	serial := m.serial
	m.mu.Unlock()

	downloadPath, newSerial, entries, err := m.download(ctx, serial)
	if downloadPath != "" {
		defer os.Remove(downloadPath)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// Replace the cached blob together with the icon locations, so an icon is never read from a blob it wasn't located in
	if err == nil && downloadPath != "" {
		err = os.Rename(downloadPath, m.path)
	}

	// Keep serving the stale blob after a failure and wait before retrying, because the service rate-limits downloads
	if err != nil {
		slog.WarnContext(ctx, "Failed to refresh the FIDO convenience metadata", slog.Any("error", err))
		return time.Now().Add(metadataRetryInterval)
	}

	if entries != nil {
		m.serial, m.entries = newSerial, entries
	}
	return time.Now().Add(displayMetadataRefreshInterval)
}

// download fetches the blob into a temporary file next to the cached one and parses it
// It returns no file when the service reports that the serial of the cached blob is still the latest
func (m *displayMetadata) download(ctx context.Context, serial int64) (string, int64, map[string]displayEntry, error) {
	// Send the cached serial so the service can answer with 304 instead of the whole blob
	u, err := url.Parse(m.url)
	if err != nil {
		return "", 0, nil, fmt.Errorf("invalid URL: %w", err)
	}
	if serial > 0 {
		query := u.Query()
		query.Set("localCopySerial", strconv.FormatInt(serial, 10))
		u.RawQuery = query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", 0, nil, err
	}
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return "", 0, nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotModified:
		// Touch the cached blob so a restart doesn't check it again before the next refresh is due
		now := time.Now()
		_ = os.Chtimes(m.path, now, now)
		return "", 0, nil, nil
	default:
		return "", 0, nil, fmt.Errorf("unexpected status %s", resp.Status)
	}

	// Stream the blob to disk instead of into memory, next to the cached one so it can replace it with a rename
	err = os.MkdirAll(filepath.Dir(m.path), 0700)
	if err != nil {
		return "", 0, nil, err
	}
	file, err := os.CreateTemp(filepath.Dir(m.path), filepath.Base(m.path)+".*.tmp")
	if err != nil {
		return "", 0, nil, err
	}

	// Copy one byte past the cap, so an oversized blob is reported as such instead of as truncated JSON
	size, err := io.Copy(file, io.LimitReader(resp.Body, displayMetadataMaxSize+1))
	err = errors.Join(err, file.Close())
	if err == nil && size > displayMetadataMaxSize {
		err = fmt.Errorf("the blob is larger than %d MB", displayMetadataMaxSize>>20)
	}

	// Only a blob that parses replaces the cached one, so a broken download leaves a working copy behind
	var entries map[string]displayEntry
	if err == nil {
		serial, entries, err = parseDisplayMetadata(file.Name())
	}
	if err != nil {
		_ = os.Remove(file.Name())
		return "", 0, nil, err
	}

	return file.Name(), serial, entries, nil
}

// parseDisplayMetadata reads a C-MDS blob, which maps every AAGUID to its details next to the serial number "no"
// It streams the file entry by entry and only keeps where the icons are, so neither the blob nor its icons are held in memory
func parseDisplayMetadata(path string) (int64, map[string]displayEntry, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, nil, err
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return 0, nil, errors.New("invalid blob: not a JSON object")
	}

	var (
		serial  int64
		entry   json.RawMessage
		entries = make(map[string]displayEntry)
	)
	for decoder.More() {
		// The members of an object always start with their name
		token, err = decoder.Token()
		if err != nil {
			return 0, nil, fmt.Errorf("invalid blob: %w", err)
		}
		name, _ := token.(string)

		if name == "no" {
			err = decoder.Decode(&serial)
			if err != nil {
				return 0, nil, fmt.Errorf("invalid serial number: %w", err)
			}
			continue
		}

		err = decoder.Decode(&entry)
		if err != nil {
			return 0, nil, fmt.Errorf("invalid blob: %w", err)
		}

		// The decoder stops right after the entry, which locates the entry and so its icons in the file
		parsed, ok := parseDisplayEntry(entry, decoder.InputOffset()-int64(len(entry)))
		if ok {
			entries[strings.ToLower(name)] = parsed
		}
	}

	if serial <= 0 {
		return 0, nil, errors.New("the blob has no serial number")
	}
	return serial, entries, nil
}

// parseDisplayEntry reads the name of an entry and locates its icons, given the offset of the entry in the blob
func parseDisplayEntry(entry json.RawMessage, offset int64) (displayEntry, bool) {
	var details struct {
		FriendlyNames     map[string]string `json:"friendlyNames"`
		Icon              json.RawMessage   `json:"icon"`
		IconDark          json.RawMessage   `json:"iconDark"`
		ProviderLogoLight json.RawMessage   `json:"providerLogoLight"`
		ProviderLogoDark  json.RawMessage   `json:"providerLogoDark"`
	}

	// One malformed entry only hides that authenticator instead of keeping the whole blob from loading
	if json.Unmarshal(entry, &details) != nil {
		return displayEntry{}, false
	}

	// An icon is located by searching the entry for its raw JSON string, where any occurrence of the same bytes is the same value
	locate := func(raw json.RawMessage) iconLocation {
		var dataURL string
		if json.Unmarshal(raw, &dataURL) != nil {
			return iconLocation{}
		}
		if _, _, ok := parseIconDataURL(dataURL); !ok {
			return iconLocation{}
		}
		return iconLocation{offset: offset + int64(bytes.Index(entry, raw)), length: len(raw)}
	}

	// The authenticator's own icon is more specific than the logo of its provider, and a missing dark icon falls back to the light one
	light := locate(details.Icon)
	if light.length == 0 {
		light = locate(details.ProviderLogoLight)
	}
	dark := locate(details.IconDark)
	if dark.length == 0 {
		dark = locate(details.ProviderLogoDark)
	}
	if dark.length == 0 {
		dark = light
	}

	return displayEntry{
		name:      details.FriendlyNames["en-US"],
		iconLight: light,
		iconDark:  dark,
	}, true
}

// icon reads the icon for the given AAGUID from the cached blob and returns its media type and content, or os.ErrNotExist if there is none
func (m *displayMetadata) icon(aaguid string, light bool) (string, []byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry := m.entries[aaguid]
	location := entry.iconLight
	if !light {
		location = entry.iconDark
	}
	if location.length == 0 {
		return "", nil, os.ErrNotExist
	}

	// Read the JSON string of the icon's data URL from where it was located
	file, err := os.Open(m.path)
	if err != nil {
		return "", nil, err
	}
	defer file.Close()

	raw := make([]byte, location.length)
	_, err = file.ReadAt(raw, location.offset)
	if err != nil {
		return "", nil, err
	}

	var dataURL string
	err = json.Unmarshal(raw, &dataURL)
	if err != nil {
		return "", nil, fmt.Errorf("invalid icon of authenticator %s: %w", aaguid, err)
	}
	mediaType, content, ok := parseIconDataURL(dataURL)
	if !ok {
		return "", nil, fmt.Errorf("invalid icon of authenticator %s", aaguid)
	}

	// Some vendors leave out the base64 padding, so it is optional
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(content, "="))
	if err != nil {
		return "", nil, fmt.Errorf("invalid icon of authenticator %s: %w", aaguid, err)
	}
	return mediaType, data, nil
}

// parseIconDataURL splits a base64 data URL into its media type and content
// Only the PNG and SVG icons the specification allows are accepted, so the icon endpoint never serves another content type
func parseIconDataURL(dataURL string) (mediaType string, content string, ok bool) {
	header, content, ok := strings.Cut(strings.TrimPrefix(dataURL, "data:"), ",")
	if !ok {
		return "", "", false
	}

	mediaType, ok = strings.CutSuffix(header, ";base64")
	if !ok || (mediaType != "image/png" && mediaType != "image/svg+xml") {
		return "", "", false
	}

	return mediaType, content, true
}
