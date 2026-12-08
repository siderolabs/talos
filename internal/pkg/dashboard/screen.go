// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package dashboard

import (
	"github.com/gdamore/tcell/v2"
)

// diffScreen draws each frame (from Clear to Show) into its own buffer and copies only the final
// cell contents to the real screen on Show.
//
// tview clears the screen and fills primitive backgrounds with spaces before drawing text, and
// tcell treats every cell that changes during a frame as dirty, so every non-blank cell would be
// resent to the terminal on every draw, which breaks text selection.
type diffScreen struct {
	tcell.Screen

	initErr error

	// frame is zero-sized until the first Clear, so earlier writes are dropped.
	frame tcell.CellBuffer
}

func newDiffScreen(inner tcell.Screen) *diffScreen {
	return &diffScreen{Screen: inner}
}

// Init records the error, as tview's SetScreen discards it.
func (s *diffScreen) Init() error {
	s.initErr = s.Screen.Init()

	return s.initErr
}

// Clear starts a new frame.
func (s *diffScreen) Clear() {
	s.frame.Resize(s.Size())
	s.frame.Fill(' ', tcell.StyleDefault)
}

func (s *diffScreen) Fill(r rune, style tcell.Style) {
	s.frame.Fill(r, style)
}

func (s *diffScreen) Put(x, y int, str string, style tcell.Style) (string, int) {
	return s.frame.Put(x, y, str, style)
}

func (s *diffScreen) PutStrStyled(x, y int, str string, style tcell.Style) {
	w, h := s.frame.Size()

	for str != "" && x < w && y < h {
		var width int

		str, width = s.Put(x, y, str, style)
		if width == 0 {
			break
		}

		x += width
	}
}

func (s *diffScreen) PutStr(x, y int, str string) {
	s.PutStrStyled(x, y, str, tcell.StyleDefault)
}

func (s *diffScreen) SetCell(x, y int, style tcell.Style, ch ...rune) {
	if len(ch) == 0 {
		ch = []rune{' '}
	}

	s.Put(x, y, string(ch), style)
}

func (s *diffScreen) SetContent(x, y int, primary rune, combining []rune, style tcell.Style) {
	s.Put(x, y, string(append([]rune{primary}, combining...)), style)
}

func (s *diffScreen) Get(x, y int) (string, tcell.Style, int) {
	return s.frame.Get(x, y)
}

func (s *diffScreen) GetContent(x, y int) (rune, []rune, tcell.Style, int) {
	return s.frame.GetContent(x, y) //nolint:staticcheck // tview still reads cells with GetContent
}

// Show copies the frame to the real screen and shows it.
func (s *diffScreen) Show() {
	s.commit()
	s.Screen.Show()
}

func (s *diffScreen) commit() {
	fw, fh := s.frame.Size()
	sw, sh := s.Size()
	w, h := min(fw, sw), min(fh, sh)

	for y := range h {
		for x := 0; x < w; {
			str, style, width := s.frame.Get(x, y)
			s.Screen.Put(x, y, str, style)

			x += width
		}
	}
}
