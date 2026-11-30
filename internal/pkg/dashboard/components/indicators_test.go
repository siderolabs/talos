// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package components_test

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/internal/pkg/dashboard/components"
)

func TestIndicators(t *testing.T) {
	widget := components.NewIndicators()

	assert.Equal(t, "[?: Help]", widget.GetText(true))
	assert.Equal(t, len(" [?: Help]"), widget.Width())

	widget.SetPaused(true)

	assert.Equal(t, "[PAUSED] [?: Help]", widget.GetText(true))
	assert.Equal(t, len(" [PAUSED] [?: Help]"), widget.Width())

	widget.SetPaused(false)

	assert.Equal(t, "[?: Help]", widget.GetText(true))
}

func TestIndicatorsHelpClick(t *testing.T) {
	widget := components.NewIndicators()
	widget.SetPaused(true)
	widget.SetRect(100, 0, widget.Width(), 1)

	clicks := 0
	widget.HelpClick = func() { clicks++ }

	click := func(x int) {
		widget.MouseHandler()(tview.MouseLeftClick, tcell.NewEventMouse(x, 0, tcell.Button1, tcell.ModNone), func(tview.Primitive) {})
	}

	// [PAUSED] is not clickable.
	click(102)
	assert.Equal(t, 0, clicks)

	// The last 9 columns are the help hint.
	click(100 + widget.Width() - 9)
	click(100 + widget.Width() - 1)
	assert.Equal(t, 2, clicks)
}
