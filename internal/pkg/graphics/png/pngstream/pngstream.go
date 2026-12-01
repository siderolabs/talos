// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package pngstream decodes and encodes PNG images row by row, holding a few rows of the image, never all of it.
//
// Only 8-bit grayscale and RGB images without interlacing are supported, as QEMU writes them.
package pngstream

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
)

var (
	// ErrMalformed reports data which is not a valid PNG image.
	ErrMalformed = errors.New("malformed PNG image")

	// ErrUnsupported reports a PNG layout which is not decoded nor encoded.
	ErrUnsupported = errors.New("unsupported PNG layout")
)

// PNG color types.
const (
	ColorGray = 0
	ColorRGB  = 2
)

var signature = []byte("\x89PNG\r\n\x1a\n")

// headerSize is the size of the signature and IHDR chunk which start every PNG image.
const headerSize = 8 + 8 + 13 + 4

// Header is the IHDR chunk of a PNG image.
type Header struct {
	Width, Height                                       int
	BitDepth, ColorType, Compression, Filter, Interlace uint8
}

// Check returns ErrUnsupported if images with this header are not decoded nor encoded.
func (h Header) Check() error {
	if h.BitDepth != 8 || (h.ColorType != ColorGray && h.ColorType != ColorRGB) ||
		h.Compression != 0 || h.Filter != 0 || h.Interlace != 0 {
		return fmt.Errorf("%w: bit depth %d, color type %d, compression %d, filter %d, interlace %d",
			ErrUnsupported, h.BitDepth, h.ColorType, h.Compression, h.Filter, h.Interlace)
	}

	return nil
}

// Channels returns the number of bytes per pixel of a supported image.
func (h Header) Channels() int {
	if h.ColorType == ColorRGB {
		return 3
	}

	return 1
}

// AppendHeader appends the signature and IHDR chunk of a PNG image with header h to b.
func AppendHeader(b []byte, h Header) []byte {
	ihdr := binary.BigEndian.AppendUint32(make([]byte, 0, 13), uint32(h.Width))
	ihdr = binary.BigEndian.AppendUint32(ihdr, uint32(h.Height))
	ihdr = append(ihdr, h.BitDepth, h.ColorType, h.Compression, h.Filter, h.Interlace)

	return appendChunk(append(b, signature...), "IHDR", ihdr...)
}

// appendChunk appends a chunk of the given kind and data to b.
func appendChunk(b []byte, kind string, data ...byte) []byte {
	b = binary.BigEndian.AppendUint32(b, uint32(len(data)))
	start := len(b)
	b = append(b, kind...)
	b = append(b, data...)

	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[start:]))
}

// ReadHeader reads the signature and IHDR chunk of a PNG image from r.
func ReadHeader(r io.Reader) (Header, error) {
	raw := make([]byte, headerSize)
	if _, err := io.ReadFull(r, raw); err != nil {
		return Header{}, dataError(err)
	}

	if !bytes.Equal(raw[:8], signature) || binary.BigEndian.Uint32(raw[8:]) != 13 || string(raw[12:16]) != "IHDR" {
		return Header{}, fmt.Errorf("%w: no PNG signature and IHDR chunk", ErrMalformed)
	}

	if crc32.ChecksumIEEE(raw[12:29]) != binary.BigEndian.Uint32(raw[29:]) {
		return Header{}, fmt.Errorf("%w: IHDR checksum mismatch", ErrMalformed)
	}

	ihdr := raw[16:29]
	h := Header{
		// Values over 2^31-1 are invalid, and turn negative as int on 32-bit platforms.
		Width:       int(binary.BigEndian.Uint32(ihdr)),
		Height:      int(binary.BigEndian.Uint32(ihdr[4:])),
		BitDepth:    ihdr[8],
		ColorType:   ihdr[9],
		Compression: ihdr[10],
		Filter:      ihdr[11],
		Interlace:   ihdr[12],
	}

	if h.Width <= 0 || h.Height <= 0 || h.Width > 1<<31-1 || h.Height > 1<<31-1 {
		return Header{}, fmt.Errorf("%w: invalid size %d×%d", ErrMalformed, h.Width, h.Height)
	}

	return h, nil
}

// dataError marks the premature end or corruption of the image data as ErrMalformed,
// and returns other errors as they are.
func dataError(err error) error {
	var corrupt flate.CorruptInputError

	switch {
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return fmt.Errorf("%w: %w", ErrMalformed, io.ErrUnexpectedEOF)
	case errors.As(err, &corrupt), errors.Is(err, zlib.ErrChecksum), errors.Is(err, zlib.ErrHeader), errors.Is(err, zlib.ErrDictionary):
		return fmt.Errorf("%w: %w", ErrMalformed, err)
	default:
		return err
	}
}
