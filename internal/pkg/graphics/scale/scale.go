// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package scale shrinks images of 8-bit samples row by row, by area averaging.
package scale

import (
	"errors"
	"fmt"
)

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

// Scaler shrinks an image row by row by area averaging: each output pixel is the mean of the input area it
// covers, so nothing aliases at any ratio. It holds a few output rows and the weights of an input row, never
// the whole image.
//
// Along each axis, input pixel i spans [i·out, (i+1)·out) and output pixel x spans [x·in, (x+1)·in), in units
// of 1/(in·out) of the image. As out <= in, an input pixel overlaps at most two output pixels.
type Scaler struct {
	channels int
	outRows  int64  // output height, the length of an input row's span
	inRows   int64  // input height, the length of an output row's span
	area     uint64 // of an output pixel
	cols     []span
	row      []uint64 // the input row being added, shrunk horizontally
	sum      []uint64 // the output row being built
	out      []byte
	start    int64 // where the span of the next input row starts
	emit     func([]byte) error
}

// span is the part of the output covered by an input pixel: weight w0 of output pixel x, and w1 of x+1.
type span struct {
	x      int
	w0, w1 uint64
}

// New returns a Scaler shrinking an inWidth × inHeight image to outWidth × outHeight, with channels bytes per
// pixel. It passes each output row to emit, which must not keep it once it returns.
//
// The output must not be larger than the input along either axis, nor empty.
func New(inWidth, inHeight, outWidth, outHeight, channels int, emit func([]byte) error) (*Scaler, error) {
	if outWidth <= 0 || outHeight <= 0 || channels <= 0 || outWidth > inWidth || outHeight > inHeight {
		return nil, fmt.Errorf("cannot scale %d×%d to %d×%d with %d channels", inWidth, inHeight, outWidth, outHeight, channels)
	}

	s := &Scaler{
		channels: channels,
		outRows:  int64(outHeight),
		inRows:   int64(inHeight),
		area:     uint64(inWidth) * uint64(inHeight),
		cols:     make([]span, inWidth),
		row:      make([]uint64, outWidth*channels),
		sum:      make([]uint64, outWidth*channels),
		out:      make([]byte, outWidth*channels),
		emit:     emit,
	}

	for i := range s.cols {
		x, w0, w1 := split(int64(i)*int64(outWidth), int64(outWidth), int64(inWidth))
		s.cols[i] = span{x: int(x), w0: w0, w1: w1}
	}

	return s, nil
}

// split divides the span [start, start+length) between the output pixels of size size it overlaps:
// the first one, x, and the next one. length is at most size.
func split(start, length, size int64) (x int64, w0, w1 uint64) {
	x = start / size

	end, boundary := start+length, (x+1)*size
	if end <= boundary {
		return x, uint64(length), 0
	}

	return x, uint64(boundary - start), uint64(end - boundary)
}

// AddRow adds the next input row, of inWidth pixels, emitting the output row it completes, if any.
// The last input row completes the last output row.
func (s *Scaler) AddRow(in []byte) error {
	if len(in) != len(s.cols)*s.channels {
		return fmt.Errorf("row of %d bytes, expected %d", len(in), len(s.cols)*s.channels)
	}

	if s.start == s.outRows*s.inRows {
		return errors.New("more rows than the image height")
	}

	clear(s.row)

	for i, c := range s.cols {
		pixel, x := in[i*s.channels:(i+1)*s.channels], c.x*s.channels

		for k, v := range pixel {
			s.row[x+k] += uint64(v) * c.w0
		}

		if c.w1 != 0 {
			for k, v := range pixel {
				s.row[x+s.channels+k] += uint64(v) * c.w1
			}
		}
	}

	// The output row this input row starts in ends at boundary.
	end, boundary := s.start+s.outRows, (s.start/s.inRows+1)*s.inRows

	s.accumulate(uint64(min(end, boundary) - s.start))

	if end >= boundary {
		if err := s.flush(); err != nil {
			return err
		}

		s.accumulate(uint64(end - boundary))
	}

	s.start = end

	return nil
}

func (s *Scaler) accumulate(weight uint64) {
	if weight == 0 {
		return
	}

	for k, v := range s.row {
		s.sum[k] += v * weight
	}
}

// flush emits the output row, the mean of its sum over the area of an output pixel, and resets the sum.
func (s *Scaler) flush() error {
	for k, v := range s.sum {
		s.out[k] = byte((v + s.area/2) / s.area)
	}

	clear(s.sum)

	return s.emit(s.out)
}
