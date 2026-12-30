package profilepicture

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
)

const maxImagePixels = 16_000_000 // e.g. 4000x4000 pixels

var errImageDimensionsTooLarge = errors.New("image dimensions exceed the allowed limit")

// maxJPEGScans is well above the ten or so scans that encoders write, while a photo with a hundred of them takes seconds to decode
const maxJPEGScans = 30

var errTooManyJPEGScans = errors.New("image has too many scans")

// validateJPEGScans checks that a JPEG doesn't have more scans than allowed
// A progressive JPEG can hold a scan in a few bytes, but the decoder walks the whole image for each one, so a small file could keep it busy for many minutes
func validateJPEGScans(r io.Reader) error {
	reader := bufio.NewReader(r)
	scans := 0
	for {
		// Skip the compressed data, or the start of the file, up to the next marker
		_, err := reader.ReadSlice(0xff)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil {
			return err
		}
		marker := byte(0xff)
		for marker == 0xff {
			marker, err = reader.ReadByte()
			if err != nil {
				return err
			}
		}

		switch {
		case marker == 0xd9: // End of the image, which can be followed by other data such as the video of a motion photo
			return nil
		case marker == 0x00 || marker >= 0xd0 && marker <= 0xd8: // Escaped data, restart markers and the start of the image have no segment
			continue
		case marker == 0xda:
			scans++
			if scans > maxJPEGScans {
				return errTooManyJPEGScans
			}
		}

		// Jump over the segment, because metadata can contain a thumbnail with markers of its own
		var length uint16
		err = binary.Read(reader, binary.BigEndian, &length)
		if err != nil {
			return err
		}
		_, err = reader.Discard(int(length) - 2)
		if err != nil {
			return err
		}
	}
}

// validateImageDimensions checks if the image dimensions exceed the maximum allowed pixel count.
func validateImageDimensions(r io.Reader) (format string, err error) {
	config, format, err := image.DecodeConfig(r)
	if err != nil {
		return "", err
	}

	if int64(config.Width)*int64(config.Height) > maxImagePixels {
		return "", fmt.Errorf("%w: got %dx%d, maximum pixel count is %d", errImageDimensionsTooLarge, config.Width, config.Height, maxImagePixels)
	}

	return format, nil
}
