package webauthn

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"

	"github.com/pocket-id/pocket-id/backend/internal/storage"
	testutils "github.com/pocket-id/pocket-id/backend/internal/utils/testing"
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

// loadTestBlob places the blob in the file storage by hand and returns the metadata loaded from it
func loadTestBlob(t *testing.T, blob string) *displayMetadata {
	t.Helper()

	store, err := storage.NewFilesystemStorage(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, store.Save(t.Context(), handPlacedDisplayMetadataPath, strings.NewReader(blob)))

	m := &displayMetadata{storage: store, handPlacedPath: handPlacedDisplayMetadataPath}
	require.NoError(t, m.reload(t.Context()))
	return m
}

func TestDisplayMetadataLookups(t *testing.T) {
	m := loadTestBlob(t, testDisplayBlob)

	icon := func(aaguid string, light bool) string {
		mediaType, data, err := m.icon(t.Context(), aaguid, light)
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

func TestParseDisplayMetadataRejectsBlobsInAnotherFormat(t *testing.T) {
	_, _, err := parseDisplayMetadata(strings.NewReader(`{"00000000-0000-0000-0000-00000000000a": {}}`))
	require.EqualError(t, err, "the blob has no serial number")

	_, _, err = parseDisplayMetadata(strings.NewReader(`{"no": 8, "legalHeader": "Terms", "entries": [{}]}`))
	require.EqualError(t, err, "the blob has no authenticators")
}

func TestDisplayMetadataFollowsTheVersionsOfTheCluster(t *testing.T) {
	const aaguid = "00000000-0000-0000-0000-00000000000c"
	db := testutils.NewDatabaseForTest(t)
	store, err := storage.NewFilesystemStorage(t.TempDir())
	require.NoError(t, err)
	m := &displayMetadata{db: db, storage: store}
	icon := func() string {
		_, data, err := m.icon(t.Context(), aaguid, true)
		require.NoError(t, err)
		return string(data)
	}

	// Nothing is loaded before the cluster downloaded a blob
	require.NoError(t, m.reload(t.Context()))
	require.Empty(t, m.lookup(aaguid).name)

	require.NoError(t, store.Save(t.Context(), "fido/c-mds-7.json", strings.NewReader(testDisplayBlob)))
	saveTestMetadataState(t, db, displayMetadataKey, metadataState{Serial: 7, Path: "fido/c-mds-7.json"})
	require.NoError(t, m.reload(t.Context()))
	require.Equal(t, "Light only", m.lookup(aaguid).name)
	require.Equal(t, "<svg>light!</svg>", icon())

	// A newer version doesn't disturb the icons of the loaded one, which are at other offsets
	newer := `{"no": 8, "` + aaguid + `": {"friendlyNames": {"en-US": "Renamed"}, "icon": "` + dataURL("image/svg+xml", "<svg>new</svg>") + `"}}`
	require.NoError(t, store.Save(t.Context(), "fido/c-mds-8.json", strings.NewReader(newer)))
	saveTestMetadataState(t, db, displayMetadataKey, metadataState{Serial: 8, Path: "fido/c-mds-8.json"})
	require.Equal(t, "<svg>light!</svg>", icon())

	require.NoError(t, m.reload(t.Context()))
	require.Equal(t, "Renamed", m.lookup(aaguid).name)
	require.Equal(t, "<svg>new</svg>", icon())
}
