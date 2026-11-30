// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package pngscale shrinks PNG images to fit a bounding box, keeping their aspect ratio.
//
// Images are streamed: decoding, scaling and encoding hold a few rows of the image, never all of it.
package pngscale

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

	// ErrUnsupported reports a PNG layout which Shrink does not decode.
	// Only 8-bit grayscale and RGB images without interlacing are decoded, as QEMU writes them.
	ErrUnsupported = errors.New("unsupported PNG layout")

	// ErrTooWide reports an image wider than MaxWidth.
	ErrTooWide = errors.New("PNG image is too wide to scale")
)

// MaxWidth bounds the width of an image which is decoded to be scaled, as its rows are held in memory.
const MaxWidth = 16384

// PNG color types.
const (
	colorGray = 0
	colorRGB  = 2
)

var signature = []byte("\x89PNG\r\n\x1a\n")

// headerSize is the size of the signature and IHDR chunk which start every PNG image.
const headerSize = 8 + 8 + 13 + 4

// Header is the IHDR chunk of a PNG image.
type Header struct {
	Width, Height                                       int
	BitDepth, ColorType, Compression, Filter, Interlace uint8
}

// Check returns an error if Shrink cannot scale an image with this header.
func (h Header) Check() error {
	if h.BitDepth != 8 || (h.ColorType != colorGray && h.ColorType != colorRGB) ||
		h.Compression != 0 || h.Filter != 0 || h.Interlace != 0 {
		return fmt.Errorf("%w: bit depth %d, color type %d, compression %d, filter %d, interlace %d",
			ErrUnsupported, h.BitDepth, h.ColorType, h.Compression, h.Filter, h.Interlace)
	}

	if h.Width > MaxWidth {
		return fmt.Errorf("%w: %d pixels", ErrTooWide, h.Width)
	}

	return nil
}

func (h Header) channels() int {
	if h.ColorType == colorRGB {
		return 3
	}

	return 1
}

// appendHeader appends the signature and IHDR chunk of a PNG image with header h to b.
func appendHeader(b []byte, h Header) []byte {
	ihdr := binary.BigEndian.AppendUint32(make([]byte, 0, 13), uint32(h.Width))
	ihdr = binary.BigEndian.AppendUint32(ihdr, uint32(h.Height))
	ihdr = append(ihdr, h.BitDepth, h.ColorType, h.Compression, h.Filter, h.Interlace)

	return appendChunk(append(b, signature...), "IHDR", ihdr...)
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

// Fit returns the size of a width × height image scaled down to fit within maxWidth × maxHeight, keeping its
// aspect ratio up to rounding. A zero bound leaves its axis unbounded. It never enlarges, nor scales a side below 1.
func Fit(width, height, maxWidth, maxHeight int) (int, int) {
	if maxWidth == 0 {
		maxWidth = width
	}

	if maxHeight == 0 {
		maxHeight = height
	}

	// int64, as the products overflow a 32-bit int; the results never exceed width and height.
	w, h := int64(width), int64(height)
	mw, mh := int64(min(maxWidth, width)), int64(min(maxHeight, height))

	// The width bounds the scale when mw/w <= mh/h. Divisions round half up.
	if mw*h <= mh*w {
		return int(mw), int(max(1, (h*mw+w/2)/w))
	}

	return int(max(1, (w*mh+h/2)/h)), int(mh)
}

// Shrink copies the PNG image read from r to w, scaled down to fit within maxWidth × maxHeight as Fit does.
// An image which already fits is copied unchanged, without being decoded.
//
// The image is written while it is read, so on error w may have received part of it. Errors reading r are
// returned as they are, except for its premature end, which is ErrMalformed. On success, r is read to its end.
func Shrink(r io.Reader, w io.Writer, maxWidth, maxHeight int) error {
	h, err := ReadHeader(r)
	if err != nil {
		return err
	}

	width, height := Fit(h.Width, h.Height, maxWidth, maxHeight)
	if width == h.Width && height == h.Height {
		_, err = io.Copy(w, io.MultiReader(bytes.NewReader(appendHeader(nil, h)), r))

		return err
	}

	if err = h.Check(); err != nil {
		return err
	}

	enc, err := newEncoder(w, Header{Width: width, Height: height, BitDepth: 8, ColorType: h.ColorType})
	if err != nil {
		return err
	}

	if err = decode(r, h, newScaler(h, width, height, enc.writeRow).addRow); err != nil {
		return err
	}

	if err = enc.close(); err != nil {
		return err
	}

	// Anything after IEND is ignored, but read, so that the writer of r is not left blocked.
	_, err = io.Copy(io.Discard, r)

	return err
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
