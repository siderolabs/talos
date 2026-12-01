// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package pngstream

import (
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"sync"
)

// zlibReaders holds zlib readers for reuse, as each holds a 32 KiB window.
var zlibReaders sync.Pool

// Decode reads the chunks following the header h from r up to IEND, and passes each row of the image to row,
// unfiltered. The row is only valid until row returns.
//
// Errors reading r are returned as they are, except for its premature end, which is ErrMalformed.
func Decode(r io.Reader, h Header, row func([]byte) error) error {
	if err := h.Check(); err != nil {
		return err
	}

	chunks := &chunkReader{r: r, crc: crc32.NewIEEE()}

	zr, err := newZlibReader(chunks)
	if err != nil {
		return dataError(err)
	}

	defer zlibReaders.Put(zr)

	bpp := h.Channels()

	// Each row starts with its filter type. The row before the first one is all zeros.
	cur, prev := make([]byte, 1+h.Width*bpp), make([]byte, 1+h.Width*bpp)

	for range h.Height {
		if _, err = io.ReadFull(zr, cur); err != nil {
			return dataError(err)
		}

		if err = unfilter(cur[0], cur[1:], prev[1:], bpp); err != nil {
			return err
		}

		if err = row(cur[1:]); err != nil {
			return err
		}

		cur, prev = prev, cur
	}

	// Verify the zlib checksum, then the remaining chunks up to IEND.
	if _, err = io.Copy(io.Discard, zr); err != nil {
		return dataError(err)
	}

	if _, err = io.Copy(io.Discard, chunks); err != nil {
		return dataError(err)
	}

	return nil
}

func newZlibReader(r io.Reader) (io.ReadCloser, error) {
	zr, ok := zlibReaders.Get().(io.ReadCloser)
	if !ok {
		return zlib.NewReader(r)
	}

	return zr, zr.(zlib.Resetter).Reset(r, nil)
}

// chunkState is where a chunkReader is in the sequence of chunks.
type chunkState uint8

const (
	beforeData chunkState = iota
	inData
	afterData
	ended
)

var (
	chunkIDAT = [4]byte{'I', 'D', 'A', 'T'}
	chunkIEND = [4]byte{'I', 'E', 'N', 'D'}
	chunkPLTE = [4]byte{'P', 'L', 'T', 'E'}
)

// chunkReader reads the image data of the IDAT chunks, then io.EOF at IEND.
// It verifies the checksum of every chunk, and skips ancillary ones.
type chunkReader struct {
	r         io.Reader
	crc       hash.Hash32 // of the current chunk
	remaining uint32      // data left in the current IDAT chunk
	state     chunkState
}

func (c *chunkReader) Read(p []byte) (int, error) {
	for c.remaining == 0 {
		if c.state == ended {
			return 0, io.EOF
		}

		if err := c.next(); err != nil {
			return 0, noEOF(err)
		}
	}

	n, err := c.r.Read(p[:min(len(p), int(c.remaining))])
	if _, crcErr := c.crc.Write(p[:n]); crcErr != nil {
		return n, crcErr
	}

	c.remaining -= uint32(n)

	switch {
	case err == io.EOF && n == 0:
		return 0, io.ErrUnexpectedEOF
	case err == io.EOF:
		err = nil
	}

	if err == nil && c.remaining == 0 {
		err = noEOF(c.verify())
	}

	return n, err
}

// next reads the next chunk, up to its data if it is an IDAT chunk, or whole otherwise.
func (c *chunkReader) next() error {
	var buf [8]byte

	if _, err := io.ReadFull(c.r, buf[:]); err != nil {
		return err
	}

	length, kind := binary.BigEndian.Uint32(buf[:4]), [4]byte(buf[4:])
	if length > 1<<31-1 {
		return fmt.Errorf("%w: chunk %q is too long", ErrMalformed, kind[:])
	}

	c.crc.Reset()

	if _, err := c.crc.Write(kind[:]); err != nil {
		return err
	}

	if isData, err := c.enter(kind, length); isData || err != nil {
		return err
	}

	if _, err := io.CopyN(c.crc, c.r, int64(length)); err != nil {
		return err
	}

	return c.verify()
}

// enter updates the state for a chunk of the given kind and length, and reports whether its data is image data.
func (c *chunkReader) enter(kind [4]byte, length uint32) (bool, error) {
	switch kind {
	case chunkIDAT:
		if c.state == afterData {
			return false, fmt.Errorf("%w: IDAT chunks are not consecutive", ErrMalformed)
		}

		c.state = inData
		c.remaining = length

		return length != 0, nil
	case chunkIEND:
		if c.state == beforeData {
			return false, fmt.Errorf("%w: no IDAT chunk", ErrMalformed)
		}

		c.state = ended
	default:
		if c.state == inData {
			c.state = afterData
		}

		// Critical chunks, named in upper case, change decoding; PLTE only suggests colors for RGB.
		if kind[0]&0x20 == 0 && kind != chunkPLTE {
			return false, fmt.Errorf("%w: critical chunk %q", ErrUnsupported, kind[:])
		}
	}

	return false, nil
}

// verify reads the checksum which ends the current chunk, and compares it.
func (c *chunkReader) verify() error {
	var buf [4]byte

	if _, err := io.ReadFull(c.r, buf[:]); err != nil {
		return err
	}

	if binary.BigEndian.Uint32(buf[:]) != c.crc.Sum32() {
		return fmt.Errorf("%w: chunk checksum mismatch", ErrMalformed)
	}

	return nil
}

// noEOF reports io.EOF as io.ErrUnexpectedEOF: the image ends only at IEND.
func noEOF(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}

	return err
}

// unfilter reverses the filter of type ft on cur, given the unfiltered previous row prev and bpp bytes per pixel.
func unfilter(ft byte, cur, prev []byte, bpp int) error {
	switch ft {
	case 0:
	case 1:
		for i := bpp; i < len(cur); i++ {
			cur[i] += cur[i-bpp]
		}
	case 2:
		for i := range cur {
			cur[i] += prev[i]
		}
	case 3:
		unfilterAverage(cur, prev, bpp)
	case 4:
		unfilterPaeth(cur, prev, bpp)
	default:
		return fmt.Errorf("%w: filter type %d", ErrMalformed, ft)
	}

	return nil
}

func unfilterAverage(cur, prev []byte, bpp int) {
	for i := range bpp {
		cur[i] += prev[i] / 2
	}

	for i := bpp; i < len(cur); i++ {
		cur[i] += uint8((int(cur[i-bpp]) + int(prev[i])) / 2)
	}
}

func unfilterPaeth(cur, prev []byte, bpp int) {
	for i := range bpp {
		cur[i] += prev[i]
	}

	for i := bpp; i < len(cur); i++ {
		cur[i] += paeth(cur[i-bpp], prev[i], prev[i-bpp])
	}
}

// paeth returns whichever of the left (a), upper (b) and upper-left (c) neighbors is closest to a+b-c.
func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := abs(p-int(a)), abs(p-int(b)), abs(p-int(c))

	switch {
	case pa <= pb && pa <= pc:
		return a
	case pb <= pc:
		return b
	default:
		return c
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}

	return x
}
