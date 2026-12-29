package webauthn

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/pocket-id/pocket-id/backend/internal/kv"
	"github.com/pocket-id/pocket-id/backend/internal/storage"
)

const (
	// displayMetadataReloadInterval is how often a replica checks whether the cluster downloaded a newer C-MDS blob
	displayMetadataReloadInterval = 5 * time.Minute
	// displayMetadataFirstReloadInterval is how often a replica checks while the cluster's first download is still running, so the first passkeys of a new instance already get their names
	displayMetadataFirstReloadInterval = 10 * time.Second
)

// displayEntry is the display name and the icons of an authenticator
type displayEntry struct {
	name      string
	iconLight iconLocation
	iconDark  iconLocation
}

// iconLocation is where the JSON string with the data URL of an icon is in the blob, so the icons stay in the file storage
// A zero length means there is no icon
type iconLocation struct {
	offset int64
	length int
}

// displayMetadata serves the names and icons of authenticators from the FIDO Convenience Metadata Service (C-MDS) blob
// The cluster downloads the blob itself, because FIDO's terms of use don't allow redistributing it
type displayMetadata struct {
	db      *gorm.DB
	storage storage.FileStorage
	// handPlacedPath is the file an admin places in the file storage while downloads are disabled, and empty otherwise
	handPlacedPath string

	mu sync.Mutex
	// path is the file the icons were located in, which is the only one they may be read from
	path    string
	entries map[string]displayEntry
}

// run loads the blob and then keeps up with the versions the cluster downloads, until the context is canceled
// The names are known shortly after the startup that way, without delaying it
func (m *displayMetadata) run(ctx context.Context) {
	for {
		err := m.reload(ctx)
		if err != nil {
			slog.WarnContext(ctx, "Failed to load the FIDO convenience metadata", slog.Any("error", err))
		}

		// Check again soon while there is nothing to show yet
		interval := displayMetadataReloadInterval
		m.mu.Lock()
		if m.path == "" && m.handPlacedPath == "" {
			interval = displayMetadataFirstReloadInterval
		}
		m.mu.Unlock()

		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// reload indexes the current version of the blob unless it already is the loaded one
func (m *displayMetadata) reload(ctx context.Context) error {
	// Find the current version, which the downloader names in the kv row
	path := m.handPlacedPath
	if path == "" {
		state, err := kv.Load[metadataState](ctx, m.db, displayMetadataKey)
		if err != nil {
			return err
		}
		path = state.Path
	}

	m.mu.Lock()
	loaded := m.path
	m.mu.Unlock()
	if path == "" || path == loaded {
		return nil
	}

	// Without a blob the passkeys get generic names and no icons, which isn't worth a warning while nobody placed one
	blob, _, err := m.storage.Open(ctx, path)
	if m.handPlacedPath != "" && storage.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer blob.Close()

	_, entries, err := parseDisplayMetadata(blob)
	if err != nil {
		return err
	}

	// Swap the icon locations together with the file they belong to, so an icon is never read from another version
	m.mu.Lock()
	defer m.mu.Unlock()
	m.path, m.entries = path, entries
	return nil
}

// lookup returns what is known about the authenticator behind an AAGUID, which is nothing for an unknown one
func (m *displayMetadata) lookup(aaguid string) displayEntry {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.entries[aaguid]
}

// parseDisplayMetadata reads a C-MDS blob, which maps every AAGUID to its details next to the serial number "no"
// It streams the blob entry by entry and only keeps where the icons are, so neither the blob nor its icons are held in memory
func parseDisplayMetadata(blob io.Reader) (int64, map[string]displayEntry, error) {
	decoder := json.NewDecoder(blob)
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

		// Other members than authenticators are skipped
		if uuid.Validate(name) != nil {
			continue
		}

		// The decoder stops right after the entry, which locates the entry and so its icons in the blob
		parsed, ok := parseDisplayEntry(entry, decoder.InputOffset()-int64(len(entry)))
		if ok {
			entries[strings.ToLower(name)] = parsed
		}
	}

	// A blob that ends early can still end after a complete entry, so only the closing brace shows that it is whole
	token, err = decoder.Token()
	if err != nil || token != json.Delim('}') {
		return 0, nil, errors.New("invalid blob: it ends before its closing brace")
	}

	if serial <= 0 {
		return 0, nil, errors.New("the blob has no serial number")
	}

	// A blob in another format than expected must not replace the names and icons with nothing
	if len(entries) == 0 {
		return 0, nil, errors.New("the blob has no authenticators")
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

// icon reads the icon for the given AAGUID from the blob and returns its media type and content, or os.ErrNotExist if there is none
func (m *displayMetadata) icon(ctx context.Context, aaguid string, light bool) (string, []byte, error) {
	m.mu.Lock()
	path, entry := m.path, m.entries[aaguid]
	m.mu.Unlock()

	location := entry.iconLight
	if !light {
		location = entry.iconDark
	}
	if location.length == 0 {
		return "", nil, os.ErrNotExist
	}

	// Read the JSON string of the icon's data URL from where it was located
	file, err := m.storage.OpenRange(ctx, path, location.offset, int64(location.length))
	if err != nil {
		return "", nil, err
	}
	defer file.Close()
	// A backend that ignores the range must not make every icon request read the whole blob
	raw, err := io.ReadAll(io.LimitReader(file, int64(location.length)))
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
