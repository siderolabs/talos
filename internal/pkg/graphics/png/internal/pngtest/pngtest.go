// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package pngtest provides PNG images for tests.
package pngtest

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"iter"
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/graphics/png/pngstream"
)

// Image is an opaque image mixing gradients, noise and flat areas, so that its rows are encoded with
// every filter. png.Encode writes it as 8-bit RGB, or grayscale.
func Image(width, height int, gray bool) image.Image {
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

// Encode encodes img with image/png at the given compression level.
func Encode(t testing.TB, img image.Image, level png.CompressionLevel) []byte {
	t.Helper()

	var buf bytes.Buffer
	require.NoError(t, (&png.Encoder{CompressionLevel: level}).Encode(&buf, img))

	return buf.Bytes()
}

// Header is a PNG 100 pixels high holding only a signature and an IHDR chunk, which may be invalid.
func Header(width uint32, depth, colorType, interlace byte) []byte {
	return HeaderSized(width, 100, depth, colorType, interlace)
}

// HeaderSized is a PNG holding only a signature and an IHDR chunk, which may be invalid.
func HeaderSized(width, height uint32, depth, colorType, interlace byte) []byte {
	return pngstream.AppendHeader(nil, pngstream.Header{
		Width: int(width), Height: int(height), BitDepth: depth, ColorType: colorType, Interlace: interlace,
	})
}

// AppendChunk appends a chunk of the given kind and data to b, with a valid checksum.
func AppendChunk(b []byte, kind string, data ...byte) []byte {
	b = binary.BigEndian.AppendUint32(b, uint32(len(data)))
	start := len(b)
	b = append(b, kind...)
	b = append(b, data...)

	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[start:]))
}

// Chunks yields the kind and data of each chunk of a well-formed PNG image.
func Chunks(png []byte) iter.Seq2[string, []byte] {
	return func(yield func(string, []byte) bool) {
		for rest := png[8:]; len(rest) >= 12; {
			length := int(binary.BigEndian.Uint32(rest))

			if !yield(string(rest[4:8]), rest[8:8+length]) {
				return
			}

			rest = rest[12+length:]
		}
	}
}

// FailingWriter fails with Err after N successful writes.
type FailingWriter struct {
	N   int
	Err error
}

func (w *FailingWriter) Write(p []byte) (int, error) {
	if w.N == 0 {
		return 0, w.Err
	}

	w.N--

	return len(p), nil
}

// Rows returns the pixel bytes of a grayscale or opaque RGB image row by row, as pngstream decodes them.
func Rows(img image.Image) [][]byte {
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
