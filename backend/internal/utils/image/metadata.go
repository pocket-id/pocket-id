package profilepicture

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/gabriel-vasile/mimetype"
)

// StripMetadata removes metadata such as EXIF and XMP from JPG, PNG and WEBP images, and refuses HEIC images with ErrUnsupportedType
// Returns a *bytes.Reader so that storage backends receive a seekable reader with a known content length,
// which is required for correct checksum calculation on S3-compatible services
func StripMetadata(file io.Reader) (*bytes.Reader, error) {
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}

	// The content decides, because browsers display a photo whatever extension it was uploaded with
	switch mimetype.Detect(data).String() {
	case "image/jpeg":
		if err := rejectOversizedImage(data); err != nil {
			return nil, err
		}
		return bytes.NewReader(stripJPEGMetadata(data)), nil
	case "image/png", "image/apng":
		if err := rejectOversizedImage(data); err != nil {
			return nil, err
		}
		return bytes.NewReader(stripPNGMetadata(data)), nil
	case "image/webp":
		return bytes.NewReader(stripWEBPMetadata(data)), nil
	case "image/heic", "image/heic-sequence", "image/heif", "image/heif-sequence":
		// Only Safari displays these photos, and they would keep the location they were taken at
		return nil, ErrUnsupportedType
	default:
		return bytes.NewReader(data), nil
	}
}

func rejectOversizedImage(data []byte) error {
	_, err := validateImageDimensions(bytes.NewReader(data))
	if errors.Is(err, errImageDimensionsTooLarge) {
		return fmt.Errorf("%w: %w", ErrInvalidImage, err)
	}
	return nil
}

// The strippers read irregular files like decoders do, because returning such a file as it is would publish its metadata

func stripJPEGMetadata(data []byte) []byte {
	var out bytes.Buffer
	out.Write(data[:2])

	for pos := 2; pos+1 < len(data); {
		// Each segment starts with 0xFF followed by the marker type
		// Decoders skip any other bytes in between, and any number of 0xFF fill bytes may precede a marker
		marker := data[pos+1]
		if data[pos] != 0xFF || marker == 0xFF {
			pos++
			continue
		}

		// Photos can continue after the end of the image with previews that have EXIF data of their own or with a video
		if marker == 0xD9 {
			out.Write(data[pos : pos+2])
			break
		}

		// Markers without a length field carry no payload
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			out.Write(data[pos : pos+2])
			pos += 2
			continue
		}

		// The length field counts itself but not the marker
		if pos+4 > len(data) {
			break
		}
		segmentEnd := min(pos+max(4, 2+int(binary.BigEndian.Uint16(data[pos+2:pos+4]))), len(data))

		// The entropy-coded image data follows the SOS segment up to the next marker that is neither an escaped 0xFF nor a restart marker
		if marker == 0xDA {
			for segmentEnd+1 < len(data) && (data[segmentEnd] != 0xFF || data[segmentEnd+1] == 0 || (data[segmentEnd+1] >= 0xD0 && data[segmentEnd+1] <= 0xD7)) {
				segmentEnd++
			}
		}

		// Comments and application segments hold metadata, apart from the few that decoders need to show the right colors
		keep := marker != 0xFE && (marker < 0xE0 || marker > 0xEF)
		switch marker {
		case 0xE0: // A longer or shorter JFIF segment carries a preview of the photo
			keep = segmentEnd-pos == 18
		case 0xE2: // Color profiles share their marker with the index of the previews that follow the image
			keep = bytes.HasPrefix(data[pos+4:segmentEnd], []byte("ICC_PROFILE\x00"))
		case 0xEE: // The Adobe segment says how the colors are stored
			keep = true
		}
		if keep {
			out.Write(data[pos:segmentEnd])
		}
		pos = segmentEnd
	}

	return out.Bytes()
}

func stripPNGMetadata(data []byte) []byte {
	const signature = "\x89PNG\r\n\x1a\n"
	var out bytes.Buffer
	out.WriteString(signature)

	// Positions are int64, so adding a uint32 chunk length can't overflow them on 32-bit builds
	size := int64(len(data))
	for pos := int64(len(signature)); pos+8 <= size; {
		// Each chunk has a 4 byte length, a 4 byte type, the payload and a 4 byte CRC
		chunkType := string(data[pos+4 : pos+8])
		chunkEnd := min(pos+12+int64(binary.BigEndian.Uint32(data[pos:pos+4])), size)

		// Keep only the chunks that decoders use, because any other one can hold metadata
		// The chunks are copied whole, so their CRCs stay valid
		switch chunkType {
		case "IHDR", "PLTE", "IDAT", "IEND", "tRNS", "gAMA", "cHRM", "sRGB", "iCCP", "cICP", "mDCV", "cLLI", "sBIT", "bKGD", "pHYs", "acTL", "fcTL", "fdAT":
			out.Write(data[pos:chunkEnd])
		}
		pos = chunkEnd

		// Decoders ignore anything after the last chunk
		if chunkType == "IEND" {
			break
		}
	}

	return out.Bytes()
}

func stripWEBPMetadata(data []byte) []byte {
	var out bytes.Buffer
	// Build the WEBP header
	out.WriteString("RIFF")
	out.Write([]byte{0, 0, 0, 0}) // Size will be filled at the end
	out.WriteString("WEBP")

	// Positions are int64, so adding a uint32 chunk size can't overflow them on 32-bit builds
	size := int64(len(data))
	for pos := int64(12); pos+8 <= size; {
		// Each RIFF chunk has a 4 byte type, a 4 byte payload size and the payload, which is padded to an even size
		// Decoders accept a last chunk without the padding
		chunkType := string(data[pos : pos+4])
		chunkSize := int64(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		chunk := data[pos:min(pos+8+chunkSize+chunkSize%2, size)]
		pos += int64(len(chunk))

		// Keep only the chunks that decoders use, because any other one can hold metadata
		switch chunkType {
		case "VP8X":
			// Clear the flags that announce EXIF and XMP data, in a copy because we don't want to modify the original
			chunk = bytes.Clone(chunk)
			if len(chunk) > 8 {
				chunk[8] &^= 0x0c
			}
			out.Write(chunk)
		case "VP8 ", "VP8L", "ALPH", "ANIM", "ANMF", "ICCP":
			out.Write(chunk)
		}
	}

	// Set the size in the header (byte 4-7)
	binary.LittleEndian.PutUint32(out.Bytes()[4:8], uint32(out.Len()-8)) //nolint:gosec // Images are limited to a few megabytes
	return out.Bytes()
}
