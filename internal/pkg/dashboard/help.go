// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package dashboard

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/siderolabs/talos/internal/pkg/dashboard/components"
)

const pageHelp = "help"

// keyBindingsProvider is implemented by the screens which have their own shortcuts.
// It is queried each time the help popup opens, so it may return only the current state's keys.
type keyBindingsProvider interface {
	keyBindings() []components.KeyBinding
}

// helpOverlay draws the help popup centered over the dashboard. It covers the whole screen to
// swallow mouse events, e.g. footer clicks switching the screen behind the popup.
type helpOverlay struct {
	*tview.Box

	help *components.Help
}

func newHelpOverlay() *helpOverlay {
	return &helpOverlay{
		Box:  tview.NewBox().SetBackgroundColor(tcell.ColorDefault),
		help: components.NewHelp(),
	}
}

func (overlay *helpOverlay) setSections(sections []components.HelpSection) {
	overlay.help.SetSections(sections)
}

// Draw implements tview.Primitive. It deliberately does not draw the box itself, leaving the
// dashboard visible around the popup.
func (overlay *helpOverlay) Draw(screen tcell.Screen) {
	x, y, width, height := overlay.GetRect()

	popupWidth, popupHeight := overlay.help.Size()
	popupWidth = min(popupWidth, width)
	popupHeight = min(popupHeight, height)

	overlay.help.SetRect(x+(width-popupWidth)/2, y+(height-popupHeight)/2, popupWidth, popupHeight)
	overlay.help.Draw(screen)
}

// Focus implements tview.Primitive.
func (overlay *helpOverlay) Focus(delegate func(p tview.Primitive)) {
	delegate(overlay.help)
}

// HasFocus implements tview.Primitive.
func (overlay *helpOverlay) HasFocus() bool {
	return overlay.help.HasFocus()
}

// InputHandler implements tview.Primitive.
func (overlay *helpOverlay) InputHandler() func(event *tcell.EventKey, setFocus func(p tview.Primitive)) {
	return overlay.help.InputHandler()
}

// MouseHandler implements tview.Primitive.
func (overlay *helpOverlay) MouseHandler() func(action tview.MouseAction, event *tcell.EventMouse, setFocus func(p tview.Primitive)) (bool, tview.Primitive) {
	return func(action tview.MouseAction, event *tcell.EventMouse, setFocus func(p tview.Primitive)) (bool, tview.Primitive) {
		if !overlay.InRect(event.Position()) {
			return false, nil
		}

		// Let the popup scroll on the mouse wheel, consume everything else.
		if consumed, capture := overlay.help.MouseHandler()(action, event, setFocus); consumed {
			return true, capture
		}

		return true, nil
	}
}

// helpVisible reports whether the help popup is shown.
func (d *Dashboard) helpVisible() bool {
	name, _ := d.pages.GetFrontPage()

	return name == pageHelp
}

// showHelp opens the help popup for the currently selected screen.
func (d *Dashboard) showHelp() {
	if d.helpVisible() {
		return
	}

	d.helpOverlay.setSections(d.helpSections())
	d.helpPrevFocus = d.app.GetFocus()

	d.pages.ShowPage(pageHelp)
	d.app.SetFocus(d.helpOverlay)
}

// hideHelp closes the help popup, giving the focus back to whatever had it before.
func (d *Dashboard) hideHelp() {
	if !d.helpVisible() {
		return
	}

	d.pages.HidePage(pageHelp)

	if d.helpPrevFocus != nil {
		d.app.SetFocus(d.helpPrevFocus)
		d.helpPrevFocus = nil
	}
}

// handleHelpKey handles a key while the help popup is open. The popup is modal: no key reaches
// the screen behind it.
func (d *Dashboard) handleHelpKey(event *tcell.EventKey) *tcell.EventKey {
	switch {
	case event.Key() == tcell.KeyEscape, event.Rune() == '?', event.Rune() == 'q':
		d.hideHelp()

		return nil
	case event.Key() == tcell.KeyCtrlC && d.allowExitKeys:
		d.app.Stop()

		return nil
	}

	for _, config := range d.screenConfigs {
		if config.keyCode == event.Key() {
			d.hideHelp()
			d.selectScreen(config.screen)

			return nil
		}
	}

	// Everything else scrolls the popup. Call it directly, not via the focus: a background
	// refresh may have moved the focus to the screen behind.
	if handler := d.helpOverlay.InputHandler(); handler != nil {
		handler(event, func(p tview.Primitive) { d.app.SetFocus(p) })
	}

	return nil
}

// helpSections lists the global shortcuts followed by the ones of the selected screen.
func (d *Dashboard) helpSections() []components.HelpSection {
	global := components.HelpSection{Title: "General", Bindings: d.shortcuts.Bindings()}

	sections := []components.HelpSection{global}

	if d.selectedScreenConfig == nil {
		return sections
	}

	if provider, ok := d.selectedScreenConfig.primitive.(keyBindingsProvider); ok {
		sections = append(sections, components.HelpSection{
			Title:    string(d.selectedScreenConfig.screen),
			Bindings: provider.keyBindings(),
		})
	}

	return sections
}
