// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package pngscale_test

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"io"
	"runtime"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/graphics/png/internal/pngtest"
	"github.com/siderolabs/talos/internal/pkg/graphics/png/pngscale"
	"github.com/siderolabs/talos/internal/pkg/graphics/png/pngstream"
	"github.com/siderolabs/talos/internal/pkg/graphics/scale"
)

// scaleRows scales rows to width × height with package scale directly, as a reference for Shrink.
func scaleRows(t *testing.T, rows [][]byte, width, height, channels int) [][]byte {
	t.Helper()

	var out [][]byte

	s, err := scale.New(len(rows[0])/channels, len(rows), width, height, channels, func(row []byte) error {
		out = append(out, bytes.Clone(row))

		return nil
	})
	require.NoError(t, err)

	for _, row := range rows {
		require.NoError(t, s.AddRow(row))
	}

	return out
}

// TestShrink checks that Shrink writes a PNG image of the fitting size, holding the rows package scale makes.
func TestShrink(t *testing.T) {
	for _, tt := range []struct {
		name                string
		width, height       int
		gray                bool
		level               png.CompressionLevel
		maxWidth, maxHeight int
		expected            image.Rectangle
	}{
		{"half", 320, 200, false, png.DefaultCompression, 160, 160, image.Rect(0, 0, 160, 100)},
		{"width bound", 321, 199, false, png.BestSpeed, 124, 0, image.Rect(0, 0, 124, 77)},
		{"height bound", 321, 199, false, png.BestCompression, 0, 77, image.Rect(0, 0, 124, 77)},
		{"one axis", 320, 200, false, png.NoCompression, 0, 199, image.Rect(0, 0, 318, 199)},
		{"gray", 320, 200, true, png.DefaultCompression, 100, 0, image.Rect(0, 0, 100, 63)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := pngtest.Image(tt.width, tt.height, tt.gray)

			var scaled bytes.Buffer
			require.NoError(t, pngscale.Shrink(bytes.NewReader(pngtest.Encode(t, src, tt.level)), &scaled, tt.maxWidth, tt.maxHeight))

			img, err := png.Decode(&scaled)
			require.NoError(t, err)
			require.Equal(t, tt.expected, img.Bounds())

			_, isGray := img.(*image.Gray)
			require.Equal(t, tt.gray, isGray, "the color type must be kept")

			rows := pngtest.Rows(src)
			require.Equal(t, scaleRows(t, rows, tt.expected.Dx(), tt.expected.Dy(), len(rows[0])/tt.width), pngtest.Rows(img))
		})
	}
}

func TestShrinkFits(t *testing.T) {
	data := pngtest.Encode(t, pngtest.Image(320, 200, false), png.DefaultCompression)

	for _, bounds := range [][2]int{{0, 0}, {320, 200}, {1000, 0}, {0, 1000}} {
		var out bytes.Buffer
		require.NoError(t, pngscale.Shrink(bytes.NewReader(data), &out, bounds[0], bounds[1]))
		require.Equal(t, data, out.Bytes(), "an image which fits %v must be copied as is", bounds)
	}

	// An image which fits is not decoded, so its layout does not matter.
	data = pngtest.Header(100, 16, 6, 1)

	var out bytes.Buffer
	require.NoError(t, pngscale.Shrink(bytes.NewReader(data), &out, 0, 0))
	require.Equal(t, data, out.Bytes())
}

// TestShrinkSmallReads feeds the image a byte at a time, as a stream may deliver it.
func TestShrinkSmallReads(t *testing.T) {
	data := pngtest.Encode(t, pngtest.Image(64, 48, false), png.DefaultCompression)

	var expected, scaled bytes.Buffer
	require.NoError(t, pngscale.Shrink(bytes.NewReader(data), &expected, 20, 0))
	require.NoError(t, pngscale.Shrink(iotest.OneByteReader(bytes.NewReader(data)), &scaled, 20, 0))
	require.Equal(t, expected.Bytes(), scaled.Bytes())
}

// TestShrinkLarge checks that large images are scaled, while the memory Shrink takes stays small.
func TestShrinkLarge(t *testing.T) {
	data := pngtest.Encode(t, image.NewGray(image.Rect(0, 0, 3840, 2160)), png.BestSpeed)

	var before, after runtime.MemStats

	runtime.ReadMemStats(&before)
	require.NoError(t, pngscale.Shrink(bytes.NewReader(data), io.Discard, 3839, 0))
	runtime.ReadMemStats(&after)

	// A decoded 3840×2160 image takes 8 MB in grayscale; Shrink holds a few rows and the zlib state.
	allocated := after.TotalAlloc - before.TotalAlloc
	require.Less(t, allocated, uint64(4<<20), "Shrink allocated %d bytes", allocated)
}

func TestShrinkUnsupported(t *testing.T) {
	for _, tt := range []struct {
		name   string
		header []byte
		err    error
	}{
		{"16-bit", pngtest.Header(100, 16, 2, 0), pngscale.ErrUnsupported},
		{"RGBA", pngtest.Header(100, 8, 6, 0), pngscale.ErrUnsupported},
		{"palette", pngtest.Header(100, 8, 3, 0), pngscale.ErrUnsupported},
		{"interlaced", pngtest.Header(100, 8, 2, 1), pngscale.ErrUnsupported},
		{"too wide", pngtest.Header(pngscale.MaxWidth+1, 8, 2, 0), pngscale.ErrTooLarge},
		{"too tall", pngtest.HeaderSized(100, pngscale.MaxHeight+1, 8, 2, 0), pngscale.ErrTooLarge},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer

			err := pngscale.Shrink(bytes.NewReader(tt.header), &out, 10, 10)
			require.ErrorIs(t, err, tt.err)
			require.Empty(t, out.Bytes(), "nothing is written before the header is checked")
		})
	}
}

// TestShrinkMalformed checks that errors in the header and the image data are returned; pngstream tests them all.
func TestShrinkMalformed(t *testing.T) {
	valid := pngtest.Encode(t, pngtest.Image(64, 48, false), png.DefaultCompression)

	corrupt := bytes.Clone(valid)
	corrupt[len(corrupt)/2] ^= 0xff

	for _, tt := range []struct {
		name string
		data []byte
		err  error
	}{
		{"not PNG", []byte("not a PNG image, but long enough to hold a header"), pngscale.ErrMalformed},
		{"truncated data", valid[:len(valid)/2], pngscale.ErrMalformed},
		{"corrupt data", corrupt, pngscale.ErrMalformed},
		{"unknown critical chunk", pngtest.AppendChunk(bytes.Clone(valid[:33]), "ABCD"), pngscale.ErrUnsupported},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := pngscale.Shrink(bytes.NewReader(tt.data), io.Discard, 10, 10)
			require.ErrorIs(t, err, tt.err)
		})
	}
}

// TestShrinkReadError checks that an error reading the image is returned as it is.
func TestShrinkReadError(t *testing.T) {
	errRead := errors.New("capture failed")
	data := pngtest.Encode(t, pngtest.Image(64, 48, false), png.DefaultCompression)

	for _, n := range []int{0, 10, 40, len(data) / 2, len(data) - 1} {
		r := io.MultiReader(bytes.NewReader(data[:n]), iotest.ErrReader(errRead))

		err := pngscale.Shrink(r, io.Discard, 10, 10)
		require.ErrorIs(t, err, errRead, "after %d bytes", n)
		require.NotErrorIs(t, err, pngscale.ErrMalformed, "after %d bytes", n)
	}
}

// TestShrinkWriteError checks that an error writing the image is returned as it is.
func TestShrinkWriteError(t *testing.T) {
	errWrite := errors.New("send failed")
	data := pngtest.Encode(t, pngtest.Image(64, 48, false), png.DefaultCompression)

	for _, bound := range []int{10, 100} {
		err := pngscale.Shrink(bytes.NewReader(data), &pngtest.FailingWriter{Err: errWrite}, bound, 0)
		require.ErrorIs(t, err, errWrite, "bound %d", bound)
	}
}

// TestShrinkTrailingData checks that the reader is read to its end, so that its writer is not left blocked.
func TestShrinkTrailingData(t *testing.T) {
	data := append(pngtest.Encode(t, pngtest.Image(64, 48, false), png.DefaultCompression), "trailing"...)
	r := bytes.NewReader(data)

	require.NoError(t, pngscale.Shrink(r, io.Discard, 10, 0))
	require.Zero(t, r.Len())
}

func FuzzShrink(f *testing.F) {
	f.Add(pngtest.Encode(f, pngtest.Image(16, 9, false), png.DefaultCompression), 5, 0)
	f.Add(pngtest.Encode(f, pngtest.Image(7, 13, true), png.BestSpeed), 0, 4)
	f.Add(pngtest.Header(100, 8, 2, 0), 10, 10)

	f.Fuzz(func(t *testing.T, data []byte, maxWidth, maxHeight int) {
		if maxWidth < 0 || maxHeight < 0 {
			return
		}

		var out bytes.Buffer

		if err := pngscale.Shrink(bytes.NewReader(data), &out, maxWidth, maxHeight); err != nil {
			return
		}

		// Whatever Shrink accepts and scales, it writes as a valid PNG image.
		header, err := pngstream.ReadHeader(bytes.NewReader(data))
		require.NoError(t, err)

		width, height := scale.Fit(header.Width, header.Height, maxWidth, maxHeight)
		if width == header.Width && height == header.Height {
			return
		}

		img, err := png.Decode(&out)
		require.NoError(t, err)
		require.Equal(t, image.Rect(0, 0, width, height), img.Bounds())
	})
}
