package profilepicture

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStripMetadata(t *testing.T) {
	t.Run("removes WEBP EXIF and XMP chunks", func(t *testing.T) {
		input := webpFile(
			webpChunk("VP8X", []byte{0x0c, 0, 0, 0, 0, 0, 0, 0, 0, 0}),
			webpChunk("VP8 ", []byte{1, 2, 3, 4}),
			webpChunk("EXIF", []byte("gps")),
			webpChunk("XMP ", []byte("xmp")),
			webpChunk("ICCP", []byte("profile")),
		)

		output := stripReader(t, input)

		assert.Contains(t, string(output), "VP8 ")
		assert.NotContains(t, string(output), "gps")
		assert.NotContains(t, string(output), "xmp")
		assert.Contains(t, string(output), "profile")
		assert.Equal(t, byte(0), output[20]&0x0c)
	})

	t.Run("removes JPEG EXIF and XMP segments", func(t *testing.T) {
		var encoded bytes.Buffer
		require.NoError(t, jpeg.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 4, 4)), nil))
		app1 := func(payload string) []byte {
			return append([]byte{0xFF, 0xE1, 0, byte(len(payload) + 2)}, payload...) //nolint:gosec
		}
		// Fill bytes may precede each marker
		input := append([]byte{0xFF, 0xD8, 0xFF, 0xFF}, app1("Exif\x00\x00gps")...)
		input = append(input, app1("http://ns.adobe.com/xap/1.0/\x00xmp")...)
		input = append(input, encoded.Bytes()[2:]...)

		output := stripReader(t, input)

		assert.Equal(t, encoded.Bytes(), output)
	})

	t.Run("removes JPEG metadata outside the EXIF segment", func(t *testing.T) {
		segment := func(marker byte, payload string) []byte {
			return append([]byte{0xFF, marker, 0, byte(len(payload) + 2)}, payload...) //nolint:gosec
		}
		start := slices.Concat([]byte{0xFF, 0xD8}, segment(0xE0, "JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00"), segment(0xE2, "ICC_PROFILE\x00profile"), segment(0xEE, "Adobe"))
		// Escaped bytes and restart markers belong to the image data, and a progressive image has several scans with tables in between
		scans := slices.Concat(segment(0xDA, "scan"), []byte{1, 0xFF, 0x00, 2, 0xFF, 0xD0, 3}, segment(0xC4, "table"), segment(0xDA, "scan"), []byte{4, 5, 0xFF, 0xD9})
		preview := slices.Concat([]byte{0xFF, 0xD8}, segment(0xE1, "Exif gps"), []byte{0xFF, 0xD9})

		output := stripReader(t, slices.Concat(start, segment(0xE0, "JFXX\x00\x10preview"), segment(0xED, "Photoshop author"), segment(0xEB, "provenance"), segment(0xE2, "MPF\x00index"), segment(0xFE, "comment"), scans, preview))

		assert.Equal(t, slices.Concat(start, scans), output)
	})

	t.Run("refuses HEIC", func(t *testing.T) {
		for _, brand := range []string{"heic", "heix", "mif1"} {
			_, err := StripMetadata(strings.NewReader("\x00\x00\x00\x1cftyp" + brand))
			require.ErrorIs(t, err, ErrUnsupportedType, brand)
		}
	})

	t.Run("reads a JPEG segment with an impossible length", func(t *testing.T) {
		output := stripReader(t, []byte{0xFF, 0xD8, 0xFF, 0xE1, 0, 0, 0xFF, 0xD9})
		assert.Equal(t, []byte{0xFF, 0xD8, 0xFF, 0xD9}, output)
	})

	t.Run("removes PNG metadata chunks", func(t *testing.T) {
		var encoded bytes.Buffer
		require.NoError(t, png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 4, 4))))
		// The IHDR chunk always ends at byte 33, right after the signature
		input := append([]byte{}, encoded.Bytes()[:33]...)
		input = append(input, pngChunk("eXIf", []byte("gps"))...)
		input = append(input, pngChunk("iTXt", []byte("XML:com.adobe.xmp\x00xmp"))...)
		input = append(input, pngChunk("caBX", []byte("content credentials"))...)
		input = append(input, encoded.Bytes()[33:]...)

		output := stripReader(t, input)

		assert.Equal(t, encoded.Bytes(), output)
	})

	t.Run("leaves non photo metadata formats unchanged", func(t *testing.T) {
		input := []byte(`<svg><metadata>secret</metadata><path d="M0 0"/></svg>`)

		output := stripReader(t, input)

		assert.Equal(t, input, output)
	})

	t.Run("removes metadata from irregular files", func(t *testing.T) {
		exif := []byte{0xFF, 0xE1, 0, 5, 'g', 'p', 's'}
		jpegStart := []byte{0xFF, 0xD8, 0xFF, 0xEE, 0, 2}
		scan := []byte{0xFF, 0xDA, 0, 2, 1, 2, 3, 0xFF, 0xD9}
		for name, tc := range map[string]struct{ input, expected []byte }{
			"JPEG with bytes between the segments": {slices.Concat(jpegStart, exif, []byte{0, 0}, scan), slices.Concat(jpegStart, scan)},
			"PNG with bytes after the last chunk": {
				slices.Concat([]byte("\x89PNG\r\n\x1a\n"), pngChunk("eXIf", []byte("gps")), pngChunk("IEND", nil), []byte("trailing gps")),
				slices.Concat([]byte("\x89PNG\r\n\x1a\n"), pngChunk("IEND", nil)),
			},
			"WEBP without the last padding byte": {
				bytes.TrimSuffix(webpFile(webpChunk("VP8 ", []byte{1, 2}), webpChunk("EXIF", []byte("gps"))), []byte{0}),
				webpFile(webpChunk("VP8 ", []byte{1, 2})),
			},
			"WEBP with bytes after the last chunk": {
				slices.Concat(webpFile(webpChunk("VP8 ", []byte{1, 2}), webpChunk("EXIF", []byte("gps"))), []byte("trailing gps")),
				webpFile(webpChunk("VP8 ", []byte{1, 2})),
			},
		} {
			assert.Equal(t, tc.expected, stripReader(t, tc.input), name)
		}
	})

	t.Run("leaves chunks longer than the file unchanged", func(t *testing.T) {
		// A length near the uint32 limit wraps to a negative int on 32-bit builds
		pngInput := []byte("\x89PNG\r\n\x1a\n\xff\xff\xff\xf4IDAT")
		assert.Equal(t, pngInput, stripReader(t, pngInput))

		webpInput := webpFile([]byte("VP8 \xf8\xff\xff\xff"))
		assert.Equal(t, webpInput, stripReader(t, webpInput))
	})
}

func stripReader(t *testing.T, input []byte) []byte {
	t.Helper()

	reader, err := StripMetadata(bytes.NewReader(input))
	require.NoError(t, err)

	output, err := io.ReadAll(reader)
	require.NoError(t, err)
	return output
}

func webpFile(chunks ...[]byte) []byte {
	var out bytes.Buffer
	out.WriteString("RIFF")
	out.Write([]byte{0, 0, 0, 0})
	out.WriteString("WEBP")
	for _, chunk := range chunks {
		out.Write(chunk)
	}
	binary.LittleEndian.PutUint32(out.Bytes()[4:8], uint32(out.Len()-8)) //nolint:gosec
	return out.Bytes()
}

func webpChunk(chunkType string, data []byte) []byte {
	var out bytes.Buffer
	out.WriteString(chunkType)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(data))) //nolint:gosec
	out.Write(data)
	if len(data)%2 == 1 {
		out.WriteByte(0)
	}
	return out.Bytes()
}

func pngChunk(chunkType string, data []byte) []byte {
	var out bytes.Buffer
	_ = binary.Write(&out, binary.BigEndian, uint32(len(data))) //nolint:gosec
	out.WriteString(chunkType)
	out.Write(data)
	_ = binary.Write(&out, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(chunkType), data...)))
	return out.Bytes()
}
