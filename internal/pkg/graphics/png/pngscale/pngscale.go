// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package pngscale shrinks PNG images to fit a bounding box, keeping their aspect ratio.
//
// It streams the image through pngstream and scale, holding a few rows of it, never all of it.
package pngscale

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/siderolabs/talos/internal/pkg/graphics/png/pngstream"
	"github.com/siderolabs/talos/internal/pkg/graphics/scale"
)

var (
	// ErrMalformed reports data which is not a valid PNG image.
	ErrMalformed = pngstream.ErrMalformed

	// ErrUnsupported reports a PNG layout which Shrink does not decode, see pngstream.
	ErrUnsupported = pngstream.ErrUnsupported

	// ErrTooLarge reports an image wider than MaxWidth or taller than MaxHeight.
	ErrTooLarge = errors.New("PNG image is too large to scale")
)

// Bounds of an image which is decoded to be scaled: its rows are held in memory, and the work grows with its area.
const (
	MaxWidth  = 16384
	MaxHeight = 16384
)

// Shrink copies the PNG image read from r to w, scaled down to fit within maxWidth × maxHeight as
// scale.Fit does. An image which already fits is copied unchanged, without being decoded.
//
// The image is written while it is read, so on error w may have received part of it. Errors reading r are
// returned as they are, except for its premature end, which is ErrMalformed. On success, r is read to its end.
func Shrink(r io.Reader, w io.Writer, maxWidth, maxHeight int) error {
	h, err := pngstream.ReadHeader(r)
	if err != nil {
		return err
	}

	width, height := scale.Fit(h.Width, h.Height, maxWidth, maxHeight)
	if width == h.Width && height == h.Height {
		_, err = io.Copy(w, io.MultiReader(bytes.NewReader(pngstream.AppendHeader(nil, h)), r))

		return err
	}

	// Decode checks the header too, but only after NewEncoder has written to w.
	if err = checkScalable(h); err != nil {
		return err
	}

	enc, err := pngstream.NewEncoder(w, pngstream.Header{Width: width, Height: height, BitDepth: 8, ColorType: h.ColorType})
	if err != nil {
		return err
	}

	s, err := scale.New(h.Width, h.Height, width, height, h.Channels(), enc.WriteRow)
	if err != nil {
		return err
	}

	if err = pngstream.Decode(r, h, s.AddRow); err != nil {
		return err
	}

	if err = enc.Close(); err != nil {
		return err
	}

	// Anything after IEND is ignored, but read, so that the writer of r is not left blocked.
	_, err = io.Copy(io.Discard, r)

	return err
}

// checkScalable returns an error if an image with header h is not decoded, or too large to scale.
func checkScalable(h pngstream.Header) error {
	if err := h.Check(); err != nil {
		return err
	}

	if h.Width > MaxWidth || h.Height > MaxHeight {
		return fmt.Errorf("%w: %d×%d pixels", ErrTooLarge, h.Width, h.Height)
	}

	return nil
}
