// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package components

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/rivo/tview"
)

// KeyBinding describes a single built-in keyboard shortcut.
type KeyBinding struct {
	Keys        string
	Description string
}

// HelpSection is a titled group of key bindings.
type HelpSection struct {
	Title    string
	Bindings []KeyBinding
}

// Help is a scrollable popup listing the key bindings of the dashboard.
type Help struct {
	*tview.TextView

	width, height int
}

// NewHelp initializes Help.
func NewHelp() *Help {
	widget := &Help{
		TextView: tview.NewTextView(),
	}

	widget.SetDynamicColors(true).
		SetScrollable(true).
		SetWrap(false).
		SetBorder(true).
		SetBorderPadding(0, 0, 1, 1).
		SetTitle(" Keyboard shortcuts (?/Esc: close) ")

	return widget
}

// SetSections replaces the content of the popup and scrolls it back to the top.
func (widget *Help) SetSections(sections []HelpSection) {
	text := RenderHelp(sections)

	widget.width, widget.height = 0, 0

	for line := range strings.SplitSeq(text, "\n") {
		widget.width = max(widget.width, tview.TaggedStringWidth(line))
		widget.height++
	}

	widget.SetText(text)
	widget.ScrollToBeginning()
}

// Size returns the width and height the popup needs to show its sections without scrolling,
// border and horizontal padding included.
func (widget *Help) Size() (width, height int) {
	return widget.width + 4, widget.height + 2
}

// RenderHelp renders the sections as tview-tagged text, with the keys of every section
// aligned in one column.
func RenderHelp(sections []HelpSection) string {
	keysWidth := 0

	for _, section := range sections {
		for _, binding := range section.Bindings {
			keysWidth = max(keysWidth, utf8.RuneCountInString(binding.Keys))
		}
	}

	var sb strings.Builder

	for _, section := range sections {
		if len(section.Bindings) == 0 {
			continue
		}

		if sb.Len() > 0 {
			sb.WriteString("\n")
		}

		fmt.Fprintf(&sb, "[::b]%s[::-]\n", tview.Escape(section.Title))

		for _, binding := range section.Bindings {
			pad := strings.Repeat(" ", keysWidth-utf8.RuneCountInString(binding.Keys))

			fmt.Fprintf(&sb, "  [yellow]%s[-]%s  %s\n", tview.Escape(binding.Keys), pad, tview.Escape(binding.Description))
		}
	}

	return strings.TrimSuffix(sb.String(), "\n")
}
