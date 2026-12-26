package profilepicture

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
)

// StripMetadata removes EXIF/XMP metadata from JPG, PNG and WEBP images
// Returns a *bytes.Reader so that storage backends receive a seekable reader with a known content length,
// which is required for correct checksum calculation on S3-compatible services
func StripMetadata(file io.Reader) (*bytes.Reader, error) {
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}

	// The content decides, because browsers display a photo whatever extension it was uploaded with
	switch http.DetectContentType(data) {
	case "image/jpeg":
		if err := rejectOversizedImage(data); err != nil {
			return nil, err
		}
		return bytes.NewReader(stripJPEGMetadata(data)), nil
	case "image/png":
		if err := rejectOversizedImage(data); err != nil {
			return nil, err
		}
		return bytes.NewReader(stripPNGMetadata(data)), nil
	case "image/webp":
		return bytes.NewReader(stripWEBPMetadata(data)), nil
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

		// Markers without a length field carry no payload
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			out.Write(data[pos : pos+2])
			pos += 2
			continue
		}

		// The entropy-coded image data follows the SOS segment, so everything from here on is copied as is
		if marker == 0xDA {
			out.Write(data[pos:])
			break
		}

		// The length field counts itself but not the marker
		if pos+4 > len(data) {
			break
		}
		segmentEnd := min(pos+2+int(binary.BigEndian.Uint16(data[pos+2:pos+4])), len(data))

		// APP1 segments hold the EXIF and XMP data
		if marker != 0xE1 {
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

		// Drop the EXIF chunk and the text chunks, which also carry XMP
		// The chunks are copied whole, so their CRCs stay valid
		switch chunkType {
		case "eXIf", "tEXt", "iTXt", "zTXt":
		default:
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
