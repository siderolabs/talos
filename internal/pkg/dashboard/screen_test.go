// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//nolint:testpackage
package dashboard

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestDiffScreen(t *testing.T) (*diffScreen, tcell.SimulationScreen) {
	t.Helper()

	inner := tcell.NewSimulationScreen("")
	screen := newDiffScreen(inner)

	require.NoError(t, screen.Init())
	t.Cleanup(screen.Fini)

	inner.SetSize(10, 2)

	return screen, inner
}

func drawFrame(screen *diffScreen, s string) {
	screen.Clear()
	screen.PutStr(0, 0, s)
	screen.Show()
}

func TestDiffScreenRemovesArtifacts(t *testing.T) {
	screen, inner := newTestDiffScreen(t)

	drawFrame(screen, "ab")
	drawFrame(screen, "a")

	str, _, _ := inner.Get(0, 0)
	assert.Equal(t, "a", str)

	str, _, _ = inner.Get(1, 0)
	assert.Equal(t, " ", str)
}

func TestDiffScreenRemovesWideCharArtifacts(t *testing.T) {
	screen, inner := newTestDiffScreen(t)

	drawFrame(screen, "a\u4e16b")

	str, _, _ := inner.Get(3, 0)
	assert.Equal(t, "b", str)

	drawFrame(screen, "a\u4e16")

	str, _, _ = inner.Get(1, 0)
	assert.Equal(t, "\u4e16", str)

	str, _, _ = inner.Get(3, 0)
	assert.Equal(t, " ", str)
}

func TestDiffScreenKeepsUnchangedCellsClean(t *testing.T) {
	screen, inner := newTestDiffScreen(t)

	cells := inner.(interface{ GetCells() *tcell.CellBuffer }).GetCells() //nolint:forcetypeassert

	drawFrame(screen, "a\u4e16b")

	// like tview: clear, fill the background, then draw the same text again
	screen.Clear()
	screen.Fill(' ', tcell.StyleDefault)
	screen.PutStr(0, 0, "a\u4e16b")
	screen.SetContent(0, 1, 'c', nil, tcell.StyleDefault)

	str, _, width := screen.Get(1, 0)
	assert.Equal(t, "\u4e16", str)
	assert.Equal(t, 2, width)

	screen.commit()

	w, h := screen.Size()

	for y := range h {
		for x := range w {
			assert.Equal(t, x == 0 && y == 1, cells.Dirty(x, y), "cell (%d, %d)", x, y)
		}
	}
}
