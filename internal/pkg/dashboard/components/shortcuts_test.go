// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package components_test

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/internal/pkg/dashboard/components"
)

func TestKeyString(t *testing.T) {
	for _, test := range []struct {
		key      components.Key
		expected string
	}{
		{components.RuneKey('q'), "q"},
		{components.RuneKey('?'), "?"},
		{components.RuneKey(' '), "<Space>"},
		{components.CodeKey(tcell.KeyEscape), "<Esc>"},
		{components.CodeKey(tcell.KeyEnter), "<Enter>"},
		{components.CodeKey(tcell.KeyTab), "<Tab>"},
		{components.CodeKey(tcell.KeyLeft), "<Left>"},
		{components.CodeKey(tcell.KeyF1), "<F1>"},
		{components.CodeKey(tcell.KeyCtrlZ), "<C-z>"},
	} {
		assert.Equal(t, test.expected, test.key.String())
	}
}

func TestShortcuts(t *testing.T) {
	var (
		level int
		ran   []string
	)

	shortcuts := components.Shortcuts{
		{
			Keys:        []components.Key{components.RuneKey('j'), components.CodeKey(tcell.KeyDown)},
			Description: "documented only",
		},
		{
			Keys:        []components.Key{components.CodeKey(tcell.KeyEscape)},
			Description: "level 0",
			When:        func() bool { return level == 0 },
			Run:         func() { ran = append(ran, "esc0") },
		},
		{
			Keys:        []components.Key{components.CodeKey(tcell.KeyEscape)},
			Description: "level 1",
			When:        func() bool { return level == 1 },
			Run:         func() { ran = append(ran, "esc1") },
		},
	}

	esc := tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone)
	j := tcell.NewEventKey(tcell.KeyRune, 'j', tcell.ModNone)

	// Keys without Run are passed through to the focused primitive.
	assert.Same(t, j, shortcuts.Capture(j))

	// The enabled shortcut handles the key.
	assert.Nil(t, shortcuts.Capture(esc))

	level = 1

	assert.True(t, shortcuts.Handle(esc))
	assert.Equal(t, []string{"esc0", "esc1"}, ran)

	// The help lists only the enabled shortcuts, documented-only ones included.
	assert.Equal(t, []components.KeyBinding{
		{Keys: "j, <Down>", Description: "documented only"},
		{Keys: "<Esc>", Description: "level 1"},
	}, shortcuts.Bindings())

	level = 2

	assert.False(t, shortcuts.Handle(esc))
}
