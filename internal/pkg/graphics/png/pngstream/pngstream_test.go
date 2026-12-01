// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package pngstream_test

import (
	"bytes"
	"compress/zlib"
	"errors"
	"image"
	"image/png"
	"io"
	"maps"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/graphics/png/internal/pngtest"
	"github.com/siderolabs/talos/internal/pkg/graphics/png/pngstream"
)

func TestReadHeader(t *testing.T) {
	data := pngtest.Encode(t, pngtest.Image(61, 47, false), png.DefaultCompression)
	r := bytes.NewReader(data)

	header, err := pngstream.ReadHeader(r)
	require.NoError(t, err)
	require.Equal(t, pngstream.Header{Width: 61, Height: 47, BitDepth: 8, ColorType: pngstream.ColorRGB}, header)
	require.Equal(t, len(data)-33, r.Len(), "only the signature and IHDR chunk are read")
	require.Equal(t, data[:33], pngstream.AppendHeader(nil, header), "AppendHeader writes what ReadHeader reads")
}

func TestReadHeaderMalformed(t *testing.T) {
	badCRC := pngtest.Header(100, 8, 2, 0)
	badCRC[30] ^= 0xff

	for _, tt := range []struct {
		name string
		data []byte
	}{
		{"not PNG", []byte("not a PNG image, but long enough to hold a header")},
		{"short", []byte("\x89PNG")},
		{"empty", nil},
		{"checksum", badCRC},
		{"zero width", pngtest.Header(0, 8, 2, 0)},
		{"huge width", pngtest.Header(1<<32-1, 8, 2, 0)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := pngstream.ReadHeader(bytes.NewReader(tt.data))
			require.ErrorIs(t, err, pngstream.ErrMalformed)
		})
	}
}

func TestCheck(t *testing.T) {
	for _, tt := range []struct {
		name      string
		header    []byte
		supported bool
	}{
		{"RGB", pngtest.Header(100, 8, 2, 0), true},
		{"gray", pngtest.Header(100, 8, 0, 0), true},
		{"16-bit", pngtest.Header(100, 16, 2, 0), false},
		{"RGBA", pngtest.Header(100, 8, 6, 0), false},
		{"palette", pngtest.Header(100, 8, 3, 0), false},
		{"interlaced", pngtest.Header(100, 8, 2, 1), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			header, err := pngstream.ReadHeader(bytes.NewReader(tt.header))
			require.NoError(t, err)

			if tt.supported {
				require.NoError(t, header.Check())

				return
			}

			require.ErrorIs(t, header.Check(), pngstream.ErrUnsupported)
			require.ErrorIs(t, pngstream.Decode(bytes.NewReader(nil), header, nil), pngstream.ErrUnsupported)

			var out bytes.Buffer

			_, err = pngstream.NewEncoder(&out, header)
			require.ErrorIs(t, err, pngstream.ErrUnsupported)
			require.Empty(t, out.Bytes(), "nothing is written for an unsupported header")
		})
	}
}

// filterTypes returns the set of row filter types a PNG image made by image/png uses.
func filterTypes(t *testing.T, data []byte) map[byte]bool {
	t.Helper()

	var idat []byte

	for kind, chunk := range pngtest.Chunks(data) {
		if kind == "IDAT" {
			idat = append(idat, chunk...)
		}
	}

	zr, err := zlib.NewReader(bytes.NewReader(idat))
	require.NoError(t, err)

	raw, err := io.ReadAll(zr)
	require.NoError(t, err)

	header, err := pngstream.ReadHeader(bytes.NewReader(data))
	require.NoError(t, err)

	types := map[byte]bool{}
	stride := 1 + header.Width*header.Channels()

	for i := 0; i < len(raw); i += stride {
		types[raw[i]] = true
	}

	return types
}

// decode decodes a whole PNG image from r with ReadHeader and Decode.
func decode(r io.Reader) (pngstream.Header, [][]byte, error) {
	header, err := pngstream.ReadHeader(r)
	if err != nil {
		return header, nil, err
	}

	var rows [][]byte

	err = pngstream.Decode(r, header, func(row []byte) error {
		rows = append(rows, bytes.Clone(row))

		return nil
	})

	return header, rows, err
}

// TestDecode compares Decode with image/png, on images whose rows use every filter.
func TestDecode(t *testing.T) {
	for _, gray := range []bool{false, true} {
		// The decoder is the only code handling filters, so the inputs must exercise all of them.
		types := map[byte]bool{}

		for _, level := range []png.CompressionLevel{png.DefaultCompression, png.NoCompression} {
			maps.Copy(types, filterTypes(t, pngtest.Encode(t, pngtest.Image(61, 47, gray), level)))
		}

		require.Len(t, types, 5, "gray %v", gray)
	}

	for _, level := range []png.CompressionLevel{png.DefaultCompression, png.NoCompression, png.BestSpeed, png.BestCompression} {
		for _, gray := range []bool{false, true} {
			data := pngtest.Encode(t, pngtest.Image(61, 47, gray), level)

			expected, err := png.Decode(bytes.NewReader(data))
			require.NoError(t, err)

			r := bytes.NewReader(data)

			_, rows, err := decode(r)
			require.NoError(t, err)
			require.Equal(t, pngtest.Rows(expected), rows, "level %d, gray %v", level, gray)
			require.Zero(t, r.Len(), "Decode reads up to IEND")
		}
	}
}

// TestDecodeSmallReads feeds the image a byte at a time, as a stream may deliver it.
func TestDecodeSmallReads(t *testing.T) {
	data := pngtest.Encode(t, pngtest.Image(64, 48, false), png.DefaultCompression)

	_, expected, err := decode(bytes.NewReader(data))
	require.NoError(t, err)

	_, rows, err := decode(iotest.OneByteReader(bytes.NewReader(data)))
	require.NoError(t, err)
	require.Equal(t, expected, rows)
}

func TestDecodeMalformed(t *testing.T) {
	valid := pngtest.Encode(t, pngtest.Image(64, 48, false), png.DefaultCompression)
	header := valid[:33]

	corrupt := bytes.Clone(valid)
	corrupt[len(corrupt)/2] ^= 0xff

	// An IDAT chunk with a valid checksum, but data which is not zlib.
	notZlib := pngtest.AppendChunk(bytes.Clone(header), "IDAT", []byte("not zlib data")...)
	notZlib = pngtest.AppendChunk(notZlib, "IEND")

	noIDAT := pngtest.AppendChunk(bytes.Clone(header), "IEND")

	for _, tt := range []struct {
		name string
		data []byte
		err  error
	}{
		{"header only", header, pngstream.ErrMalformed},
		{"truncated data", valid[:len(valid)/2], pngstream.ErrMalformed},
		{"no IEND", valid[:len(valid)-12], pngstream.ErrMalformed},
		{"no IDAT", noIDAT, pngstream.ErrMalformed},
		{"corrupt data", corrupt, pngstream.ErrMalformed},
		{"not zlib", notZlib, pngstream.ErrMalformed},
		{"unknown critical chunk", pngtest.AppendChunk(bytes.Clone(header), "ABCD"), pngstream.ErrUnsupported},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := decode(bytes.NewReader(tt.data))
			require.ErrorIs(t, err, tt.err)
		})
	}
}

// TestDecodeAncillary checks that ancillary chunks and PLTE, before or after the image data, are skipped.
func TestDecodeAncillary(t *testing.T) {
	valid := pngtest.Encode(t, pngtest.Image(64, 48, false), png.DefaultCompression)

	_, expected, err := decode(bytes.NewReader(valid))
	require.NoError(t, err)

	data := pngtest.AppendChunk(bytes.Clone(valid[:33]), "tEXt", []byte("Comment\x00hello")...)
	data = pngtest.AppendChunk(data, "PLTE", 1, 2, 3)
	data = append(data, valid[33:len(valid)-12]...)
	data = pngtest.AppendChunk(data, "tIME", 0, 0, 0, 0, 0, 0, 0)
	data = append(data, valid[len(valid)-12:]...)

	_, rows, err := decode(bytes.NewReader(data))
	require.NoError(t, err)
	require.Equal(t, expected, rows)
}

func TestDecodeRowError(t *testing.T) {
	errRow := errors.New("row failed")
	r := bytes.NewReader(pngtest.Encode(t, pngtest.Image(64, 48, false), png.DefaultCompression))

	header, err := pngstream.ReadHeader(r)
	require.NoError(t, err)

	err = pngstream.Decode(r, header, func([]byte) error { return errRow })
	require.ErrorIs(t, err, errRow)
}

// TestDecodeReadError checks that an error reading the image is returned as it is.
func TestDecodeReadError(t *testing.T) {
	errRead := errors.New("capture failed")
	data := pngtest.Encode(t, pngtest.Image(64, 48, false), png.DefaultCompression)

	for _, n := range []int{0, 10, 40, len(data) / 2, len(data) - 1} {
		_, _, err := decode(io.MultiReader(bytes.NewReader(data[:n]), iotest.ErrReader(errRead)))
		require.ErrorIs(t, err, errRead, "after %d bytes", n)
		require.NotErrorIs(t, err, pngstream.ErrMalformed, "after %d bytes", n)
	}
}

func encode(t *testing.T, w io.Writer, h pngstream.Header, rows [][]byte) error {
	t.Helper()

	e, err := pngstream.NewEncoder(w, h)
	if err != nil {
		return err
	}

	for _, row := range rows {
		if err = e.WriteRow(row); err != nil {
			return err
		}
	}

	return e.Close()
}

// TestEncode checks that image/png and Decode decode what the Encoder writes.
func TestEncode(t *testing.T) {
	for _, tt := range []struct {
		name          string
		width, height int
		gray          bool
	}{
		{"RGB", 300, 100, false},
		{"gray", 300, 100, true},
		{"one pixel", 1, 1, false},
		// Its noise does not compress, so it takes several IDAT chunks.
		{"large", 640, 480, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := pngtest.Image(tt.width, tt.height, tt.gray)
			rows := pngtest.Rows(src)

			h := pngstream.Header{Width: tt.width, Height: tt.height, BitDepth: 8, ColorType: pngstream.ColorRGB}
			if tt.gray {
				h.ColorType = pngstream.ColorGray
			}

			var buf bytes.Buffer
			require.NoError(t, encode(t, &buf, h, rows))

			img, err := png.Decode(bytes.NewReader(buf.Bytes()))
			require.NoError(t, err)
			require.Equal(t, rows, pngtest.Rows(img))

			header, decoded, err := decode(bytes.NewReader(buf.Bytes()))
			require.NoError(t, err)
			require.Equal(t, h, header)
			require.Equal(t, rows, decoded)
		})
	}
}

func TestEncodeChunks(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, encode(t, &buf, pngstream.Header{Width: 640, Height: 480, BitDepth: 8, ColorType: pngstream.ColorRGB},
		pngtest.Rows(pngtest.Image(640, 480, false))))

	var kinds []string

	for kind, data := range pngtest.Chunks(buf.Bytes()) {
		require.LessOrEqual(t, len(data), 64*1024)

		kinds = append(kinds, kind)
	}

	require.Equal(t, "IHDR", kinds[0])
	require.Equal(t, "IEND", kinds[len(kinds)-1])
	require.Greater(t, len(kinds), 3, "the image data is split into several IDAT chunks")

	for _, kind := range kinds[1 : len(kinds)-1] {
		require.Equal(t, "IDAT", kind)
	}
}

func TestEncodeRows(t *testing.T) {
	h := pngstream.Header{Width: 4, Height: 2, BitDepth: 8, ColorType: pngstream.ColorRGB}
	row := make([]byte, 12)

	for _, tt := range []struct {
		name string
		rows [][]byte
	}{
		{"short row", [][]byte{row, make([]byte, 11)}},
		{"long row", [][]byte{row, make([]byte, 13)}},
		{"too many rows", [][]byte{row, row, row}},
		{"too few rows", [][]byte{row}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Error(t, encode(t, io.Discard, h, tt.rows))
		})
	}
}

// TestEncodeWriteError checks that an error writing the image is returned as it is.
func TestEncodeWriteError(t *testing.T) {
	errWrite := errors.New("send failed")
	h := pngstream.Header{Width: 640, Height: 480, BitDepth: 8, ColorType: pngstream.ColorRGB}
	rows := pngtest.Rows(pngtest.Image(640, 480, false))

	// Fail the header, an IDAT chunk, or IEND.
	for _, n := range []int{0, 1, 3} {
		err := encode(t, &pngtest.FailingWriter{N: n, Err: errWrite}, h, rows)
		require.ErrorIs(t, err, errWrite, "after %d writes", n)
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(pngtest.Encode(f, pngtest.Image(16, 9, false), png.DefaultCompression))
	f.Add(pngtest.Encode(f, pngtest.Image(7, 13, true), png.BestSpeed))
	f.Add(pngtest.Header(100, 8, 2, 0))

	f.Fuzz(func(t *testing.T, data []byte) {
		header, rows, err := decode(bytes.NewReader(data))
		if err != nil {
			return
		}

		// Whatever both accept, Decode decodes as image/png does. image/png is stricter about some chunks, as PLTE.
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return
		}

		require.Equal(t, image.Rect(0, 0, header.Width, header.Height), img.Bounds())
		require.Equal(t, pngtest.Rows(img), rows)
	})
}
