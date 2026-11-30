// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//nolint:testpackage
package dashboard

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/stretchr/testify/assert"
)

// TestHelpKeysNeverReachTheScreenBehind checks that while the help popup is open, keys go to the
// popup even when a background refresh moved the focus to the screen behind it.
func TestHelpKeysNeverReachTheScreenBehind(t *testing.T) {
	var behindKeys []rune

	behind := tview.NewTextView()
	behind.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		behindKeys = append(behindKeys, event.Rune())

		return event
	})

	d := &Dashboard{
		app:         tview.NewApplication(),
		helpOverlay: newHelpOverlay(),
	}

	d.pages = tview.NewPages().
		AddPage(pageMain, behind, true, true).
		AddPage(pageHelp, d.helpOverlay, true, false)

	d.app.SetRoot(d.pages, true)
	d.app.SetFocus(behind)

	d.showHelp()
	assert.True(t, d.helpVisible())

	// A screen refreshing in the background grabs the focus.
	d.app.SetFocus(behind)

	key := func(r rune) *tcell.EventKey {
		return tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone)
	}

	assert.Nil(t, d.handleHelpKey(key('j')))
	assert.Nil(t, d.handleHelpKey(key('/')))
	assert.Empty(t, behindKeys)

	row, _ := d.helpOverlay.help.GetScrollOffset()
	assert.Equal(t, 1, row, "j scrolls the popup")

	assert.Nil(t, d.handleHelpKey(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone)))
	assert.False(t, d.helpVisible())
	assert.Same(t, tview.Primitive(behind), d.app.GetFocus())
}
