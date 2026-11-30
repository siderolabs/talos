// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package pngscale_test

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"maps"
	"math/rand/v2"
	"runtime"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/pngscale"
)

func TestFit(t *testing.T) {
	for _, tt := range []struct {
		name                               string
		width, height, maxWidth, maxHeight int
		expectedWidth, expectedHeight      int
	}{
		{"unbounded", 1280, 800, 0, 0, 1280, 800},
		{"already fits", 1280, 800, 1920, 1080, 1280, 800},
		{"exact fit", 1280, 800, 1280, 800, 1280, 800},
		{"never enlarged", 640, 480, 6400, 4800, 640, 480},
		{"width bound", 1280, 800, 640, 0, 640, 400},
		{"height bound", 1280, 800, 0, 400, 640, 400},
		{"width binds tighter", 1280, 800, 320, 400, 320, 200},
		{"height binds tighter", 1280, 800, 1000, 200, 320, 200},
		{"portrait", 800, 1280, 400, 400, 250, 400},
		{"rounds half up", 1024, 768, 100, 0, 100, 75},
		{"rounds to nearest", 1000, 333, 100, 0, 100, 33},
		{"rounds fraction up", 1000, 335, 100, 0, 100, 34},
		{"other axis already fits", 1280, 800, 640, 4000, 640, 400},
		{"thin strip clamps to 1", 10000, 10, 100, 0, 100, 1},
		{"tall strip clamps to 1", 10, 10000, 0, 100, 1, 100},
		{"huge header", 1<<31 - 1, 1<<31 - 1, 1<<31 - 1, 100, 100, 100},
	} {
		t.Run(tt.name, func(t *testing.T) {
			width, height := pngscale.Fit(tt.width, tt.height, tt.maxWidth, tt.maxHeight)
			require.Equal(t, tt.expectedWidth, width, "width")
			require.Equal(t, tt.expectedHeight, height, "height")
		})
	}
}

// testImage is an opaque image mixing gradients, noise and flat areas, so that its rows are encoded with
// every filter. png.Encode writes it as 8-bit RGB, or grayscale.
func testImage(width, height int, gray bool) image.Image {
	rng := rand.New(rand.NewPCG(uint64(width), uint64(height)))

	var img interface {
		image.Image
		Set(x, y int, c color.Color)
	}

	if gray {
		img = image.NewGray(image.Rect(0, 0, width, height))
	} else {
		img = image.NewRGBA(image.Rect(0, 0, width, height))
	}

	for y := range height {
		for x := range width {
			c := color.RGBA{R: uint8(x * 7), G: uint8(y * 3), B: uint8(x + y), A: 0xff}

			switch (y / 8) % 3 {
			case 1:
				c = color.RGBA{R: uint8(rng.Uint32()), G: uint8(rng.Uint32()), B: uint8(rng.Uint32()), A: 0xff}
			case 2:
				c = color.RGBA{R: 0x20, G: 0x40, B: 0x60, A: 0xff}
			}

			img.Set(x, y, c)
		}
	}

	return img
}

func encode(t testing.TB, img image.Image, level png.CompressionLevel) []byte {
	t.Helper()

	var buf bytes.Buffer
	require.NoError(t, (&png.Encoder{CompressionLevel: level}).Encode(&buf, img))

	return buf.Bytes()
}

// areaAverage is a reference for Shrink: each output pixel is the mean of the input area it covers.
func areaAverage(src image.Image, width, height int) [][]float64 {
	b := src.Bounds()
	sw, sh := float64(b.Dx()), float64(b.Dy())
	sx, sy := sw/float64(width), sh/float64(height)
	out := make([][]float64, width*height)

	for y := range height {
		for x := range width {
			var sum [3]float64

			for iy := int(float64(y) * sy); float64(iy) < float64(y+1)*sy; iy++ {
				wy := min(float64(iy+1), float64(y+1)*sy) - max(float64(iy), float64(y)*sy)

				for ix := int(float64(x) * sx); float64(ix) < float64(x+1)*sx; ix++ {
					wx := min(float64(ix+1), float64(x+1)*sx) - max(float64(ix), float64(x)*sx)
					r, g, bl, _ := src.At(b.Min.X+ix, b.Min.Y+iy).RGBA()

					sum[0] += float64(r>>8) * wx * wy
					sum[1] += float64(g>>8) * wx * wy
					sum[2] += float64(bl>>8) * wx * wy
				}
			}

			out[y*width+x] = []float64{sum[0] / (sx * sy), sum[1] / (sx * sy), sum[2] / (sx * sy)}
		}
	}

	return out
}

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
		{"slight", 320, 200, false, png.DefaultCompression, 300, 0, image.Rect(0, 0, 300, 188)},
		{"large ratio", 320, 200, false, png.BestCompression, 50, 0, image.Rect(0, 0, 50, 31)},
		{"odd ratio", 321, 199, false, png.BestSpeed, 0, 77, image.Rect(0, 0, 124, 77)},
		{"to a pixel", 320, 200, false, png.NoCompression, 1, 1, image.Rect(0, 0, 1, 1)},
		{"one axis", 320, 200, false, png.DefaultCompression, 0, 199, image.Rect(0, 0, 318, 199)},
		{"thin strip", 1000, 3, false, png.DefaultCompression, 100, 0, image.Rect(0, 0, 100, 1)},
		{"gray", 320, 200, true, png.DefaultCompression, 100, 0, image.Rect(0, 0, 100, 63)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := testImage(tt.width, tt.height, tt.gray)

			var scaled bytes.Buffer
			require.NoError(t, pngscale.Shrink(bytes.NewReader(encode(t, src, tt.level)), &scaled, tt.maxWidth, tt.maxHeight))

			img, err := png.Decode(&scaled)
			require.NoError(t, err)
			require.Equal(t, tt.expected, img.Bounds())

			_, isGray := img.(*image.Gray)
			require.Equal(t, tt.gray, isGray, "the color type must be kept")

			expected := areaAverage(src, tt.expected.Dx(), tt.expected.Dy())

			for y := range tt.expected.Dy() {
				for x := range tt.expected.Dx() {
					r, g, b, a := img.At(x, y).RGBA()
					require.EqualValues(t, 0xffff, a)

					for k, v := range []uint32{r >> 8, g >> 8, b >> 8} {
						require.InDelta(t, expected[y*tt.expected.Dx()+x][k], float64(v), 0.5+1e-9, "pixel (%d, %d) channel %d", x, y, k)
					}
				}
			}
		})
	}
}

// TestShrinkFlat checks that the averaging weights add up exactly: a flat image stays flat.
func TestShrinkFlat(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 997, 613))
	for i := range src.Pix {
		src.Pix[i] = []byte{0x12, 0xab, 0xff, 0xff}[i%4]
	}

	var scaled bytes.Buffer
	require.NoError(t, pngscale.Shrink(bytes.NewReader(encode(t, src, png.DefaultCompression)), &scaled, 101, 0))

	img, err := png.Decode(&scaled)
	require.NoError(t, err)

	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			require.Equal(t, color.RGBA{R: 0x12, G: 0xab, B: 0xff, A: 0xff}, color.RGBAModel.Convert(img.At(x, y)))
		}
	}
}

func TestShrinkFits(t *testing.T) {
	data := encode(t, testImage(320, 200, false), png.DefaultCompression)

	for _, bounds := range [][2]int{{0, 0}, {320, 200}, {1000, 0}, {0, 1000}} {
		var out bytes.Buffer
		require.NoError(t, pngscale.Shrink(bytes.NewReader(data), &out, bounds[0], bounds[1]))
		require.Equal(t, data, out.Bytes(), "an image which fits %v must be copied as is", bounds)
	}

	// An image which fits is not decoded, so its layout does not matter.
	data = pngHeader(100, 16, 6, 1)

	var out bytes.Buffer
	require.NoError(t, pngscale.Shrink(bytes.NewReader(data), &out, 0, 0))
	require.Equal(t, data, out.Bytes())
}

// TestShrinkSmallReads feeds the image a byte at a time, as a stream may deliver it.
func TestShrinkSmallReads(t *testing.T) {
	data := encode(t, testImage(64, 48, false), png.DefaultCompression)

	var expected, scaled bytes.Buffer
	require.NoError(t, pngscale.Shrink(bytes.NewReader(data), &expected, 20, 0))
	require.NoError(t, pngscale.Shrink(iotest.OneByteReader(bytes.NewReader(data)), &scaled, 20, 0))
	require.Equal(t, expected.Bytes(), scaled.Bytes())
}

// TestShrinkLarge checks that large images are scaled, while the memory Shrink takes stays small.
func TestShrinkLarge(t *testing.T) {
	data := encode(t, image.NewGray(image.Rect(0, 0, 3840, 2160)), png.BestSpeed)

	var before, after runtime.MemStats

	runtime.ReadMemStats(&before)
	require.NoError(t, pngscale.Shrink(bytes.NewReader(data), io.Discard, 3839, 0))
	runtime.ReadMemStats(&after)

	// A decoded 3840×2160 image takes 8 MB in grayscale; Shrink holds a few rows and the zlib state.
	allocated := after.TotalAlloc - before.TotalAlloc
	require.Less(t, allocated, uint64(4<<20), "Shrink allocated %d bytes", allocated)
}

// pngHeader is a PNG 100 pixels high holding only a signature and an IHDR chunk, which may be invalid.
func pngHeader(width uint32, depth, colorType, interlace byte) []byte {
	ihdr := binary.BigEndian.AppendUint32(nil, width)
	ihdr = binary.BigEndian.AppendUint32(ihdr, 100)
	ihdr = append(ihdr, depth, colorType, 0, 0, interlace)

	return pngscale.AppendChunk([]byte("\x89PNG\r\n\x1a\n"), "IHDR", ihdr...)
}

func TestShrinkUnsupported(t *testing.T) {
	for _, tt := range []struct {
		name   string
		header []byte
		err    error
	}{
		{"16-bit", pngHeader(100, 16, 2, 0), pngscale.ErrUnsupported},
		{"RGBA", pngHeader(100, 8, 6, 0), pngscale.ErrUnsupported},
		{"palette", pngHeader(100, 8, 3, 0), pngscale.ErrUnsupported},
		{"interlaced", pngHeader(100, 8, 2, 1), pngscale.ErrUnsupported},
		{"too wide", pngHeader(pngscale.MaxWidth+1, 8, 2, 0), pngscale.ErrTooWide},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer

			err := pngscale.Shrink(bytes.NewReader(tt.header), &out, 10, 10)
			require.ErrorIs(t, err, tt.err)
			require.Empty(t, out.Bytes(), "nothing is written before the header is checked")

			header, err := pngscale.ReadHeader(bytes.NewReader(tt.header))
			require.NoError(t, err)
			require.ErrorIs(t, header.Check(), tt.err)
		})
	}
}

func TestShrinkMalformed(t *testing.T) {
	valid := encode(t, testImage(64, 48, false), png.DefaultCompression)
	header := valid[:33]

	corrupt := bytes.Clone(valid)
	corrupt[len(corrupt)/2] ^= 0xff

	badHeaderCRC := bytes.Clone(valid)
	badHeaderCRC[30] ^= 0xff

	// An IDAT chunk with a valid checksum, but data which is not zlib.
	notZlib := pngscale.AppendChunk(bytes.Clone(header), "IDAT", []byte("not zlib data")...)
	notZlib = pngscale.AppendChunk(notZlib, "IEND")

	unknownCritical := pngscale.AppendChunk(bytes.Clone(header), "ABCD")

	for _, tt := range []struct {
		name string
		data []byte
		err  error
	}{
		{"not PNG", []byte("not a PNG image, but long enough to hold a header"), pngscale.ErrMalformed},
		{"short", []byte("\x89PNG"), pngscale.ErrMalformed},
		{"header only", header, pngscale.ErrMalformed},
		{"truncated data", valid[:len(valid)/2], pngscale.ErrMalformed},
		{"no IEND", valid[:len(valid)-12], pngscale.ErrMalformed},
		{"corrupt data", corrupt, pngscale.ErrMalformed},
		{"header checksum", badHeaderCRC, pngscale.ErrMalformed},
		{"not zlib", notZlib, pngscale.ErrMalformed},
		{"unknown critical chunk", unknownCritical, pngscale.ErrUnsupported},
		{"zero width", pngHeader(0, 8, 2, 0), pngscale.ErrMalformed},
		{"huge width", pngHeader(1<<32-1, 8, 2, 0), pngscale.ErrMalformed},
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
	data := encode(t, testImage(64, 48, false), png.DefaultCompression)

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
	data := encode(t, testImage(64, 48, false), png.DefaultCompression)

	for _, bound := range []int{10, 100} {
		err := pngscale.Shrink(bytes.NewReader(data), failingWriter{errWrite}, bound, 0)
		require.ErrorIs(t, err, errWrite, "bound %d", bound)
	}
}

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

// TestShrinkTrailingData checks that the reader is read to its end, so that its writer is not left blocked.
func TestShrinkTrailingData(t *testing.T) {
	data := append(encode(t, testImage(64, 48, false), png.DefaultCompression), "trailing"...)
	r := bytes.NewReader(data)

	require.NoError(t, pngscale.Shrink(r, io.Discard, 10, 0))
	require.Zero(t, r.Len())
}

func FuzzShrink(f *testing.F) {
	f.Add(encode(f, testImage(16, 9, false), png.DefaultCompression), 5, 0)
	f.Add(encode(f, testImage(7, 13, true), png.BestSpeed), 0, 4)
	f.Add(pngHeader(100, 8, 2, 0), 10, 10)

	f.Fuzz(func(t *testing.T, data []byte, maxWidth, maxHeight int) {
		if maxWidth < 0 || maxHeight < 0 {
			return
		}

		var out bytes.Buffer

		if err := pngscale.Shrink(bytes.NewReader(data), &out, maxWidth, maxHeight); err != nil {
			return
		}

		// Whatever Shrink accepts and scales, it writes as a valid PNG image.
		header, err := pngscale.ReadHeader(bytes.NewReader(data))
		require.NoError(t, err)

		width, height := pngscale.Fit(header.Width, header.Height, maxWidth, maxHeight)
		if width == header.Width && height == header.Height {
			return
		}

		img, err := png.Decode(&out)
		require.NoError(t, err)
		require.Equal(t, image.Rect(0, 0, width, height), img.Bounds())
	})
}

// rowsOf returns the pixel bytes of a grayscale or opaque RGB image row by row, as Decode passes them.
func rowsOf(img image.Image) [][]byte {
	var rows [][]byte

	switch img := img.(type) {
	case *image.Gray:
		for y := range img.Rect.Dy() {
			rows = append(rows, img.Pix[y*img.Stride:y*img.Stride+img.Rect.Dx()])
		}
	case *image.RGBA:
		for y := range img.Rect.Dy() {
			row := make([]byte, 0, 3*img.Rect.Dx())

			for x := range img.Rect.Dx() {
				row = append(row, img.Pix[y*img.Stride+x*4:y*img.Stride+x*4+3]...)
			}

			rows = append(rows, row)
		}
	}

	return rows
}

// filterTypes returns the set of row filter types a PNG image made by image/png uses, one IDAT chunk at most.
func filterTypes(t *testing.T, data []byte, bytesPerPixel int) map[byte]bool {
	t.Helper()

	var idat []byte

	for rest := data[8:]; len(rest) >= 12; {
		length := int(binary.BigEndian.Uint32(rest))

		if string(rest[4:8]) == "IDAT" {
			idat = append(idat, rest[8:8+length]...)
		}

		rest = rest[12+length:]
	}

	zr, err := zlib.NewReader(bytes.NewReader(idat))
	require.NoError(t, err)

	raw, err := io.ReadAll(zr)
	require.NoError(t, err)

	header, err := pngscale.ReadHeader(bytes.NewReader(data))
	require.NoError(t, err)

	types := map[byte]bool{}
	stride := 1 + header.Width*bytesPerPixel

	for i := 0; i < len(raw); i += stride {
		types[raw[i]] = true
	}

	return types
}

// TestDecode compares Decode with image/png, on images whose rows use every filter.
func TestDecode(t *testing.T) {
	for _, gray := range []bool{false, true} {
		bpp := 3
		if gray {
			bpp = 1
		}

		// The decoder is the only code handling filters, so the inputs must exercise all of them.
		types := map[byte]bool{}

		for _, level := range []png.CompressionLevel{png.DefaultCompression, png.NoCompression} {
			maps.Copy(types, filterTypes(t, encode(t, testImage(61, 47, gray), level), bpp))
		}

		require.Len(t, types, 5, "gray %v", gray)
	}

	for _, level := range []png.CompressionLevel{png.DefaultCompression, png.NoCompression, png.BestSpeed, png.BestCompression} {
		for _, gray := range []bool{false, true} {
			data := encode(t, testImage(61, 47, gray), level)

			expected, err := png.Decode(bytes.NewReader(data))
			require.NoError(t, err)

			r := bytes.NewReader(data)
			header, err := pngscale.ReadHeader(r)
			require.NoError(t, err)
			require.NoError(t, header.Check())

			var rows [][]byte

			require.NoError(t, pngscale.Decode(r, header, func(row []byte) error {
				rows = append(rows, bytes.Clone(row))

				return nil
			}))
			require.Equal(t, rowsOf(expected), rows, "level %d, gray %v", level, gray)
			require.Zero(t, r.Len(), "Decode reads up to IEND")
		}
	}
}

// TestEncode checks that image/png decodes what the encoder writes.
func TestEncode(t *testing.T) {
	rows := rowsOf(testImage(300, 100, false))

	var buf bytes.Buffer
	require.NoError(t, pngscale.Encode(&buf, pngscale.Header{Width: 300, Height: 100, BitDepth: 8, ColorType: 2}, rows))

	img, err := png.Decode(&buf)
	require.NoError(t, err)
	require.Equal(t, rows, rowsOf(img))
}
