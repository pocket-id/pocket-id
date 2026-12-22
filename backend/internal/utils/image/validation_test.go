package profilepicture

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCreateProfilePictureRejectsOversizedPixelCountBeforeDecode(t *testing.T) {
	_, err := CreateProfilePicture(t.Context(), bytes.NewReader(pngHeaderWithDimensions(12_000, 12_000)))

	require.ErrorIs(t, err, ErrInvalidImage)
	require.ErrorIs(t, err, errImageDimensionsTooLarge)
}

func TestCreateProfilePictureAcceptsImageWithinLimits(t *testing.T) {
	var input bytes.Buffer
	require.NoError(t, png.Encode(&input, image.NewNRGBA(image.Rect(0, 0, 400, 300))))

	output, err := CreateProfilePicture(t.Context(), bytes.NewReader(input.Bytes()))
	require.NoError(t, err)

	config, format, err := image.DecodeConfig(output)
	require.NoError(t, err)
	require.Equal(t, "png", format)
	require.Equal(t, 300, config.Width)
	require.Equal(t, 300, config.Height)
}

func TestCreateProfilePictureStopsWaitingWhenTheRequestIsGone(t *testing.T) {
	for range cap(resizeSlots) {
		resizeSlots <- struct{}{}
	}
	t.Cleanup(func() {
		for range cap(resizeSlots) {
			<-resizeSlots
		}
	})
	var input bytes.Buffer
	require.NoError(t, png.Encode(&input, image.NewNRGBA(image.Rect(0, 0, 1, 1))))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := CreateProfilePicture(ctx, bytes.NewReader(input.Bytes()))
	require.ErrorIs(t, err, context.Canceled)
	require.NotErrorIs(t, err, ErrInvalidImage)
}

func TestCreateProfilePictureLimitsJPEGScans(t *testing.T) {
	withScans := func(scans int) []byte {
		// A thumbnail inside the metadata must not count, and neither does what follows the end of the image
		noise := bytes.Repeat([]byte{0xff, 0xda}, 2*maxJPEGScans)
		file := []byte{0xff, 0xd8, 0xff, 0xe1}
		file = binary.BigEndian.AppendUint16(file, uint16(len(noise)+2)) //nolint:gosec
		file = append(file, noise...)

		// A quantization table, a progressive frame of 8x8 grey pixels and a Huffman table whose only code ends the block
		file = append(file, 0xff, 0xdb, 0, 67, 0)
		file = append(file, bytes.Repeat([]byte{1}, 64)...)
		file = append(file, 0xff, 0xc2, 0, 11, 8, 0, 8, 0, 8, 1, 1, 0x11, 0)
		file = append(file, 0xff, 0xc4, 0, 20, 0x10, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
		for range scans {
			file = append(file, 0xff, 0xda, 0, 8, 1, 1, 0, 1, 63, 0, 0)
		}
		return append(append(file, 0xff, 0xd9), noise...)
	}

	_, err := CreateProfilePicture(t.Context(), bytes.NewReader(withScans(maxJPEGScans)))
	require.NoError(t, err)
	_, err = CreateProfilePicture(t.Context(), bytes.NewReader(withScans(maxJPEGScans+1)))
	require.ErrorIs(t, err, ErrInvalidImage)
	require.ErrorIs(t, err, errTooManyJPEGScans)
}

func TestStripMetadataRejectsOversizedPixelCount(t *testing.T) {
	_, err := StripMetadata(bytes.NewReader(pngHeaderWithDimensions(12_000, 12_000)), "png")

	require.ErrorIs(t, err, ErrInvalidImage)
	require.ErrorIs(t, err, errImageDimensionsTooLarge)
}

func pngHeaderWithDimensions(width, height uint32) []byte {
	var out bytes.Buffer
	out.Write([]byte("\x89PNG\r\n\x1a\n"))

	const headerLength = 13
	data := make([]byte, headerLength)
	binary.BigEndian.PutUint32(data[0:4], width)
	binary.BigEndian.PutUint32(data[4:8], height)
	data[8] = 8

	_ = binary.Write(&out, binary.BigEndian, uint32(headerLength))
	out.WriteString("IHDR")
	out.Write(data)
	_ = binary.Write(&out, binary.BigEndian, crc32.ChecksumIEEE(append([]byte("IHDR"), data...)))

	return out.Bytes()
}
