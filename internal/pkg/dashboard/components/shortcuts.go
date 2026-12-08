// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package components

import (
	"strings"

	"github.com/gdamore/tcell/v2"
)

// Key is a single key, either a printable rune or a special key such as <Esc> or <C-z>.
type Key struct {
	code tcell.Key
	r    rune
}

// RuneKey returns the key typing the given rune.
func RuneKey(r rune) Key {
	return Key{code: tcell.KeyRune, r: r}
}

// CodeKey returns the given special key.
func CodeKey(code tcell.Key) Key {
	return Key{code: code}
}

// Matches reports whether the event is a press of the key.
func (k Key) Matches(event *tcell.EventKey) bool {
	if k.code == tcell.KeyRune {
		return event.Key() == tcell.KeyRune && event.Rune() == k.r
	}

	return event.Key() == k.code
}

// MatchesAny reports whether the event is a press of any of the keys.
func MatchesAny(event *tcell.EventKey, keys ...Key) bool {
	for _, key := range keys {
		if key.Matches(event) {
			return true
		}
	}

	return false
}

// String renders the key the way the help popup shows it: runes as is, special keys in
// angle brackets, e.g. <Esc>, <Space> or <C-z>.
func (k Key) String() string {
	if k.code == tcell.KeyRune {
		if k.r == ' ' {
			return "<Space>"
		}

		return string(k.r)
	}

	name, ok := tcell.KeyNames[k.code]
	if !ok {
		return "<?>"
	}

	if ctrl, ok := strings.CutPrefix(name, "Ctrl-"); ok {
		return "<C-" + strings.ToLower(ctrl) + ">"
	}

	return "<" + name + ">"
}

// Shortcut is a keyboard shortcut, driving both the key handling and the help popup entry.
type Shortcut struct {
	// When reports whether the shortcut applies in the current state; nil means always.
	When func() bool

	// Run handles the key. A nil Run marks a key handled by the focused tview primitive itself
	// (e.g. j/k scrolling a table): it is listed in the help, but the event is passed through.
	Run func()

	Description string
	Keys        []Key
}

func (s Shortcut) enabled() bool {
	return s.When == nil || s.When()
}

// Shortcuts is an ordered list of shortcuts.
type Shortcuts []Shortcut

// Handle runs the first enabled shortcut matching the event and reports whether it did.
func (s Shortcuts) Handle(event *tcell.EventKey) bool {
	for _, shortcut := range s {
		if shortcut.Run == nil || !shortcut.enabled() || !MatchesAny(event, shortcut.Keys...) {
			continue
		}

		shortcut.Run()

		return true
	}

	return false
}

// Capture adapts Handle to a tview input capture function.
func (s Shortcuts) Capture(event *tcell.EventKey) *tcell.EventKey {
	if s.Handle(event) {
		return nil
	}

	return event
}

// Bindings lists the enabled shortcuts for the help popup.
func (s Shortcuts) Bindings() []KeyBinding {
	bindings := make([]KeyBinding, 0, len(s))

	for _, shortcut := range s {
		if !shortcut.enabled() {
			continue
		}

		keys := make([]string, 0, len(shortcut.Keys))

		for _, key := range shortcut.Keys {
			keys = append(keys, key.String())
		}

		bindings = append(bindings, KeyBinding{Keys: strings.Join(keys, ", "), Description: shortcut.Description})
	}

	return bindings
}
