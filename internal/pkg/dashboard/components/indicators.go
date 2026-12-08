// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package components

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const (
	// helpHint is not a tview color tag, so it renders literally.
	helpHint      = "[?: Help]"
	helpHintWidth = 9

	// pausedIndicator renders as [PAUSED]: the [[ is an escaped [.
	pausedIndicator = "[[yellow]PAUSED[-]]"

	followOnIndicator  = "[follow: on]"
	followOffIndicator = "[[yellow]follow: off[-]]"
)

// Indicators is the right end of the top bar, showing the PAUSED state, the log follow state and
// the help hint.
// It has a fixed width apart from the Header, so a narrow terminal cuts the header text instead.
type Indicators struct {
	tview.TextView

	// HelpClick is called when the help hint is clicked.
	HelpClick func()

	paused bool

	// followText is the follow indicator, empty when hidden.
	followText string
}

// NewIndicators initializes Indicators.
func NewIndicators() *Indicators {
	widget := &Indicators{
		TextView: *tview.NewTextView(),
	}

	widget.SetDynamicColors(true).
		SetTextAlign(tview.AlignRight)

	// Consume every mouse event: the TextView would take the focus on MouseLeftDown.
	widget.SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		if action == tview.MouseLeftClick && widget.HelpClick != nil {
			// The text is right-aligned and the help hint is its last part.
			mx, my := event.Position()
			x, y, width, _ := widget.GetInnerRect()

			if my == y && mx >= x+width-helpHintWidth && mx < x+width {
				widget.HelpClick()
			}
		}

		return tview.MouseConsumed, nil
	})

	widget.render()

	return widget
}

// SetPaused refreshes the indicators with the new paused state.
func (widget *Indicators) SetPaused(paused bool) {
	widget.paused = paused

	widget.render()
}

// SetFollow refreshes the indicators with the new log follow state, shown only if visible.
// It reports whether anything changed.
func (widget *Indicators) SetFollow(follow, visible bool) bool {
	var text string

	switch {
	case !visible:
	case follow:
		text = followOnIndicator
	default:
		text = followOffIndicator
	}

	if widget.followText == text {
		return false
	}

	widget.followText = text

	widget.render()

	return true
}

// Width returns the number of columns the indicators need, including a leading space separating
// them from the header text.
func (widget *Indicators) Width() int {
	return tview.TaggedStringWidth(widget.GetText(false)) + 1
}

func (widget *Indicators) render() {
	text := helpHint

	if widget.followText != "" {
		text = widget.followText + " " + text
	}

	if widget.paused {
		text = pausedIndicator + " " + text
	}

	widget.SetText(text)
}
