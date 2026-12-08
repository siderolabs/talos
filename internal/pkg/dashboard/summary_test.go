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

	"github.com/siderolabs/talos/internal/pkg/dashboard/components"
)

func TestSummarySpaceTogglesFollow(t *testing.T) {
	app := tview.NewApplication()
	defer app.Stop()

	widget := NewSummaryGrid(app)
	widget.onScreenSelect(true)
	widget.OnNodeSelect("node1")

	space := func() {
		widget.InputHandler()(tcell.NewEventKey(tcell.KeyRune, ' ', tcell.ModNone), func(tview.Primitive) {})
	}

	follow, visible := widget.logFollowState()
	assert.True(t, follow)
	assert.True(t, visible)

	space()

	follow, _ = widget.logFollowState()
	assert.False(t, follow)

	space()

	follow, _ = widget.logFollowState()
	assert.True(t, follow)

	assert.Contains(t, widget.keyBindings(), components.KeyBinding{Keys: "<Space>", Description: "toggle log following"})
}
