// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package pngscale

import "io"

var (
	AppendChunk = appendChunk
	Decode      = decode
)

// Encode writes rows as a PNG image with header h.
func Encode(w io.Writer, h Header, rows [][]byte) error {
	e, err := newEncoder(w, h)
	if err != nil {
		return err
	}

	for _, row := range rows {
		if err = e.writeRow(row); err != nil {
			return err
		}
	}

	return e.close()
}
