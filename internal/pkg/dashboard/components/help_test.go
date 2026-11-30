// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package components_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/internal/pkg/dashboard/components"
)

func TestRenderHelp(t *testing.T) {
	sections := []components.HelpSection{
		{
			Title: "General",
			Bindings: []components.KeyBinding{
				{Keys: "?", Description: "show or hide this help"},
				{Keys: "q, <C-c>", Description: "quit"},
			},
		},
		{Title: "Empty"},
		{
			Title: "Containers",
			Bindings: []components.KeyBinding{
				{Keys: "[red]", Description: "escaped"},
			},
		},
	}

	// Keys are aligned across all sections, empty sections are skipped and tags are escaped.
	assert.Equal(
		t,
		"[::b]General[::-]\n"+
			"  [yellow]?[-]         show or hide this help\n"+
			"  [yellow]q, <C-c>[-]  quit\n"+
			"\n"+
			"[::b]Containers[::-]\n"+
			"  [yellow][red[][-]     escaped",
		components.RenderHelp(sections),
	)

	help := components.NewHelp()
	help.SetSections(sections)

	// The widest line plus the border and the padding on both sides; the lines plus the border.
	width, height := help.Size()
	assert.Equal(t, len("  q, <C-c>  show or hide this help")+4, width)
	assert.Equal(t, 6+2, height)
}
