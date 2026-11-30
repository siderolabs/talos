// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package pngscale

// scaler shrinks an image row by row by area averaging: each output pixel is the mean of the input area it
// covers, so nothing aliases at any ratio.
//
// Along each axis, input pixel i spans [i·out, (i+1)·out) and output pixel x spans [x·in, (x+1)·in), in units
// of 1/(in·out) of the image. As out <= in, an input pixel overlaps at most two output pixels.
type scaler struct {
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

func newScaler(h Header, width, height int, emit func([]byte) error) *scaler {
	channels := h.channels()

	s := &scaler{
		channels: channels,
		outRows:  int64(height),
		inRows:   int64(h.Height),
		area:     uint64(h.Width) * uint64(h.Height),
		cols:     make([]span, h.Width),
		row:      make([]uint64, width*channels),
		sum:      make([]uint64, width*channels),
		out:      make([]byte, width*channels),
		emit:     emit,
	}

	for i := range s.cols {
		x, w0, w1 := split(int64(i)*int64(width), int64(width), int64(h.Width))
		s.cols[i] = span{x: int(x), w0: w0, w1: w1}
	}

	return s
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

// addRow adds the next input row, emitting the output row it completes, if any.
func (s *scaler) addRow(in []byte) error {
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

func (s *scaler) accumulate(weight uint64) {
	if weight == 0 {
		return
	}

	for k, v := range s.row {
		s.sum[k] += v * weight
	}
}

// flush emits the output row, the mean of its sum over the area of an output pixel, and resets the sum.
func (s *scaler) flush() error {
	for k, v := range s.sum {
		s.out[k] = byte((v + s.area/2) / s.area)
	}

	clear(s.sum)

	return s.emit(s.out)
}
