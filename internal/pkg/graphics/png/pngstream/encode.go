// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package pngstream

import (
	"compress/zlib"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"sync"
)

// idatSize is the most image data written in one IDAT chunk.
const idatSize = 64 * 1024

// zlibWriters holds zlib writers for reuse, as each holds about 1 MB of compression state.
var zlibWriters = sync.Pool{
	New: func() any {
		zw, err := zlib.NewWriterLevel(io.Discard, zlib.BestSpeed)
		if err != nil {
			panic(err) // The level is a valid constant.
		}

		return zw
	},
}

// noFilter starts each row: other filters compress screenshots worse at BestSpeed,
// as differencing breaks up the exact repeats it finds.
var noFilter = []byte{0}

// Encoder writes a PNG image row by row, starting with its header.
type Encoder struct {
	idat     *chunkWriter
	zw       *zlib.Writer
	rowSize  int
	rowsLeft int
}

// NewEncoder writes the header h, and returns an Encoder for its rows.
func NewEncoder(w io.Writer, h Header) (*Encoder, error) {
	if err := h.Check(); err != nil {
		return nil, err
	}

	if _, err := w.Write(AppendHeader(nil, h)); err != nil {
		return nil, err
	}

	e := &Encoder{
		idat:     &chunkWriter{w: w, buf: make([]byte, 8, 8+idatSize+4)},
		zw:       zlibWriters.Get().(*zlib.Writer), //nolint:forcetypeassert // The pool holds only those.
		rowSize:  h.Width * h.Channels(),
		rowsLeft: h.Height,
	}

	e.zw.Reset(e.idat)

	return e, nil
}

// WriteRow writes the next row, of Width pixels of Channels bytes each.
func (e *Encoder) WriteRow(row []byte) error {
	if len(row) != e.rowSize {
		return fmt.Errorf("row of %d bytes, expected %d", len(row), e.rowSize)
	}

	if e.rowsLeft == 0 {
		return errors.New("more rows than the image height")
	}

	e.rowsLeft--

	if _, err := e.zw.Write(noFilter); err != nil {
		return err
	}

	_, err := e.zw.Write(row)

	return err
}

// Close ends the image data, then writes IEND. Every row must have been written.
func (e *Encoder) Close() error {
	if e.rowsLeft != 0 {
		return fmt.Errorf("%d rows were not written", e.rowsLeft)
	}

	if err := e.zw.Close(); err != nil {
		return err
	}

	e.zw.Reset(io.Discard)
	zlibWriters.Put(e.zw)

	if err := e.idat.flush(); err != nil {
		return err
	}

	_, err := e.idat.w.Write(appendChunk(nil, "IEND"))

	return err
}

// chunkWriter writes data as IDAT chunks of at most idatSize bytes, each in a single write.
type chunkWriter struct {
	w   io.Writer
	buf []byte // the chunk being built: its length and type are filled in when it is written
}

func (c *chunkWriter) Write(p []byte) (int, error) {
	n := len(p)

	for len(p) > 0 {
		k := min(len(p), 8+idatSize-len(c.buf))
		c.buf = append(c.buf, p[:k]...)
		p = p[k:]

		if len(c.buf) == 8+idatSize {
			if err := c.flush(); err != nil {
				return n - len(p), err
			}
		}
	}

	return n, nil
}

func (c *chunkWriter) flush() error {
	if len(c.buf) == 8 {
		return nil
	}

	binary.BigEndian.PutUint32(c.buf, uint32(len(c.buf)-8))
	copy(c.buf[4:], "IDAT")
	c.buf = binary.BigEndian.AppendUint32(c.buf, crc32.ChecksumIEEE(c.buf[4:]))

	_, err := c.w.Write(c.buf)
	c.buf = c.buf[:8]

	return err
}
