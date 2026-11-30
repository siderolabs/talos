// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package pngscale

import (
	"compress/zlib"
	"encoding/binary"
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

// encoder writes a PNG image row by row, starting with its header.
type encoder struct {
	idat *chunkWriter
	zw   *zlib.Writer
}

// newEncoder writes the header h, and returns an encoder for its rows.
func newEncoder(w io.Writer, h Header) (*encoder, error) {
	if _, err := w.Write(appendHeader(nil, h)); err != nil {
		return nil, err
	}

	e := &encoder{
		idat: &chunkWriter{w: w, buf: make([]byte, 8, 8+idatSize+4)},
		zw:   zlibWriters.Get().(*zlib.Writer), //nolint:forcetypeassert // The pool holds only those.
	}

	e.zw.Reset(e.idat)

	return e, nil
}

// writeRow writes the next row.
func (e *encoder) writeRow(row []byte) error {
	if _, err := e.zw.Write(noFilter); err != nil {
		return err
	}

	_, err := e.zw.Write(row)

	return err
}

// close ends the image data, then writes IEND.
func (e *encoder) close() error {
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

// appendChunk appends a chunk of the given kind and data to b.
func appendChunk(b []byte, kind string, data ...byte) []byte {
	b = binary.BigEndian.AppendUint32(b, uint32(len(data)))
	start := len(b)
	b = append(b, kind...)
	b = append(b, data...)

	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[start:]))
}
