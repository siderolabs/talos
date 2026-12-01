// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package scale_test

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/graphics/scale"
)

func TestFit(t *testing.T) {
	for _, tt := range []struct {
		name                               string
		width, height, maxWidth, maxHeight int
		expectedWidth, expectedHeight      int
	}{
		{"unbounded", 1280, 800, 0, 0, 1280, 800},
		{"already fits", 1280, 800, 1920, 1080, 1280, 800},
		{"exact fit", 1280, 800, 1280, 800, 1280, 800},
		{"never enlarged", 640, 480, 6400, 4800, 640, 480},
		{"width bound", 1280, 800, 640, 0, 640, 400},
		{"height bound", 1280, 800, 0, 400, 640, 400},
		{"width binds tighter", 1280, 800, 320, 400, 320, 200},
		{"height binds tighter", 1280, 800, 1000, 200, 320, 200},
		{"portrait", 800, 1280, 400, 400, 250, 400},
		{"rounds half up", 1024, 768, 100, 0, 100, 75},
		{"rounds to nearest", 1000, 333, 100, 0, 100, 33},
		{"rounds fraction up", 1000, 335, 100, 0, 100, 34},
		{"other axis already fits", 1280, 800, 640, 4000, 640, 400},
		{"thin strip clamps to 1", 10000, 10, 100, 0, 100, 1},
		{"tall strip clamps to 1", 10, 10000, 0, 100, 1, 100},
		{"huge header", 1<<31 - 1, 1<<31 - 1, 1<<31 - 1, 100, 100, 100},
	} {
		t.Run(tt.name, func(t *testing.T) {
			width, height := scale.Fit(tt.width, tt.height, tt.maxWidth, tt.maxHeight)
			require.Equal(t, tt.expectedWidth, width, "width")
			require.Equal(t, tt.expectedHeight, height, "height")
		})
	}
}

// testRows returns an image of random samples, height rows of width pixels of channels bytes.
func testRows(width, height, channels int) [][]byte {
	rng := rand.New(rand.NewPCG(uint64(width), uint64(height)))
	rows := make([][]byte, height)

	for y := range rows {
		rows[y] = make([]byte, width*channels)

		for i := range rows[y] {
			rows[y][i] = uint8(rng.Uint32())
		}
	}

	return rows
}

// scaleRows scales rows to width × height with a Scaler, returning the output rows.
func scaleRows(t *testing.T, rows [][]byte, width, height, channels int) [][]byte {
	t.Helper()

	var out [][]byte

	s, err := scale.New(len(rows[0])/channels, len(rows), width, height, channels, func(row []byte) error {
		out = append(out, bytes.Clone(row))

		return nil
	})
	require.NoError(t, err)

	for _, row := range rows {
		require.NoError(t, s.AddRow(row))
	}

	return out
}

// areaAverage is a reference for Scaler: each output pixel is the mean of the input area it covers.
func areaAverage(rows [][]byte, width, height, channels int) [][]float64 {
	sx, sy := float64(len(rows[0])/channels)/float64(width), float64(len(rows))/float64(height)
	out := make([][]float64, height)

	for y := range height {
		out[y] = make([]float64, width*channels)

		for x := range width {
			for iy := int(float64(y) * sy); float64(iy) < float64(y+1)*sy; iy++ {
				wy := min(float64(iy+1), float64(y+1)*sy) - max(float64(iy), float64(y)*sy)

				for ix := int(float64(x) * sx); float64(ix) < float64(x+1)*sx; ix++ {
					wx := min(float64(ix+1), float64(x+1)*sx) - max(float64(ix), float64(x)*sx)

					for k := range channels {
						out[y][x*channels+k] += float64(rows[iy][ix*channels+k]) * wx * wy / (sx * sy)
					}
				}
			}
		}
	}

	return out
}

func TestScaler(t *testing.T) {
	for _, tt := range []struct {
		name                          string
		inWidth, inHeight, outW, outH int
		channels                      int
	}{
		{"half", 320, 200, 160, 100, 3},
		{"slight", 320, 200, 300, 188, 3},
		{"large ratio", 320, 200, 50, 31, 3},
		{"odd ratio", 321, 199, 124, 77, 3},
		{"to a pixel", 320, 200, 1, 1, 3},
		{"one axis", 320, 200, 320, 199, 3},
		{"other axis", 320, 200, 319, 200, 3},
		{"unchanged", 32, 20, 32, 20, 3},
		{"thin strip", 1000, 3, 100, 1, 3},
		{"gray", 320, 200, 100, 63, 1},
		{"RGBA", 64, 48, 20, 15, 4},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rows := testRows(tt.inWidth, tt.inHeight, tt.channels)
			out := scaleRows(t, rows, tt.outW, tt.outH, tt.channels)
			expected := areaAverage(rows, tt.outW, tt.outH, tt.channels)

			require.Len(t, out, tt.outH)

			for y := range out {
				require.Len(t, out[y], tt.outW*tt.channels)

				for i, v := range out[y] {
					require.InDelta(t, expected[y][i], float64(v), 0.5+1e-9, "row %d, sample %d", y, i)
				}
			}
		})
	}
}

// TestScalerFlat checks that the averaging weights add up exactly: a flat image stays flat.
func TestScalerFlat(t *testing.T) {
	row := bytes.Repeat([]byte{0x12, 0xab, 0xff}, 997)
	rows := make([][]byte, 613)

	for y := range rows {
		rows[y] = row
	}

	for _, out := range scaleRows(t, rows, 101, 62, 3) {
		require.Equal(t, bytes.Repeat([]byte{0x12, 0xab, 0xff}, 101), out)
	}
}

func TestNewInvalid(t *testing.T) {
	for _, tt := range []struct {
		name                          string
		inWidth, inHeight, outW, outH int
		channels                      int
	}{
		{"wider", 10, 10, 11, 10, 3},
		{"taller", 10, 10, 10, 11, 3},
		{"zero width", 10, 10, 0, 10, 3},
		{"zero height", 10, 10, 10, 0, 3},
		{"no channels", 10, 10, 5, 5, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := scale.New(tt.inWidth, tt.inHeight, tt.outW, tt.outH, tt.channels, nil)
			require.Error(t, err)
		})
	}
}

func TestAddRowInvalid(t *testing.T) {
	s, err := scale.New(4, 2, 2, 1, 3, func([]byte) error { return nil })
	require.NoError(t, err)

	require.Error(t, s.AddRow(make([]byte, 11)), "short row")
	require.Error(t, s.AddRow(make([]byte, 13)), "long row")

	require.NoError(t, s.AddRow(make([]byte, 12)))
	require.NoError(t, s.AddRow(make([]byte, 12)))
	require.Error(t, s.AddRow(make([]byte, 12)), "more rows than the image height")
}

func TestAddRowEmitError(t *testing.T) {
	errEmit := errors.New("emit failed")

	s, err := scale.New(4, 2, 2, 1, 3, func([]byte) error { return errEmit })
	require.NoError(t, err)

	require.NoError(t, s.AddRow(make([]byte, 12)), "the first row completes no output row")
	require.ErrorIs(t, s.AddRow(make([]byte, 12)), errEmit)
}
