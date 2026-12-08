// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package components

import (
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// LogViewer represents the logs widget.
type LogViewer struct {
	tview.Grid

	app *tview.Application

	logs tview.TextView

	line *HorizontalLine

	entries []logEntry

	filterInput  *tview.InputField
	filterActive bool
	filterText   string

	follow bool
	frozen bool
}

// logEntry holds a single raw log line, kept so the view can be re-filtered.
type logEntry struct {
	text    string
	isError bool
}

// NewLogViewer initializes LogViewer.
func NewLogViewer(app *tview.Application) *LogViewer {
	widget := &LogViewer{
		Grid:   *tview.NewGrid(),
		app:    app,
		logs:   *tview.NewTextView(),
		line:   NewHorizontalLine("Logs"),
		follow: true,
	}

	widget.logs.ScrollToEnd().
		SetDynamicColors(true).
		SetMaxLines(maxLogLines).
		SetText(noData).
		SetBorderPadding(0, 0, 1, 1).
		SetInputCapture(widget.Shortcuts().Capture)

	widget.filterInput = tview.NewInputField()
	widget.filterInput.SetLabel("filter: ")
	widget.filterInput.SetLabelColor(tcell.ColorYellow)
	widget.filterInput.SetFieldBackgroundColor(tcell.ColorDefault)
	widget.filterInput.SetChangedFunc(func(text string) {
		widget.filterText = text
		widget.renderLogs()
	})
	widget.filterInput.SetDoneFunc(func(key tcell.Key) {
		widget.deactivateSearch(key == tcell.KeyEscape)
	})

	widget.SetRows(1, 0).SetColumns(0)

	widget.AddItem(widget.line, 0, 0, 1, 1, 0, 0, false)
	widget.AddItem(&widget.logs, 1, 0, 1, 1, 0, 0, true)

	return widget
}

// Shortcuts lists the keys of the log view. The scrolling keys other than <C-d>/<C-u> are
// handled by the underlying tview.TextView and only documented here.
func (widget *LogViewer) Shortcuts() Shortcuts {
	scrollHalfPage := func(direction int) func() {
		return func() {
			_, _, _, pageSize := widget.logs.GetInnerRect()
			lineOffset, columnOffset := widget.logs.GetScrollOffset()

			widget.logs.ScrollTo(lineOffset+direction*(pageSize/2), columnOffset)
		}
	}

	return Shortcuts{
		{Keys: []Key{RuneKey('j'), CodeKey(tcell.KeyDown)}, Description: "scroll the logs down"},
		{Keys: []Key{RuneKey('k'), CodeKey(tcell.KeyUp)}, Description: "scroll the logs up"},
		{Keys: []Key{CodeKey(tcell.KeyCtrlD)}, Description: "scroll the logs half a page down", Run: scrollHalfPage(1)},
		{Keys: []Key{CodeKey(tcell.KeyCtrlU)}, Description: "scroll the logs half a page up", Run: scrollHalfPage(-1)},
		{Keys: []Key{CodeKey(tcell.KeyCtrlF)}, Description: "scroll the logs one page down"},
		{Keys: []Key{CodeKey(tcell.KeyCtrlB)}, Description: "scroll the logs one page up"},
		{Keys: []Key{RuneKey('/')}, Description: "filter the logs", Run: widget.activateSearch},
	}
}

// ContainsFocus reports whether the application focus is on the log view or its filter input.
// Unlike HasFocus, it does not depend on the last draw having laid the items out.
func (widget *LogViewer) ContainsFocus() bool {
	focused := widget.app.GetFocus()

	return focused == &widget.logs || focused == widget.filterInput
}

// SetLabel sets the label rendered on the widget's horizontal line.
func (widget *LogViewer) SetLabel(label string) {
	widget.line.SetLabel(label)
}

// Reset drops all buffered log lines, for when the widget is pointed at a different log stream.
func (widget *LogViewer) Reset() {
	widget.entries = nil

	widget.logs.Clear()
	widget.logs.SetText(noData)
	widget.SetFollow(true)
}

// Follow reports whether the view scrolls to the newest line as it arrives.
func (widget *LogViewer) Follow() bool {
	return widget.follow
}

// SetFollow sets whether the view scrolls to the newest line as it arrives.
//
// Turning follow off freezes the view where it is, which is what makes a scrollback readable while
// a chatty container keeps writing.
func (widget *LogViewer) SetFollow(follow bool) {
	widget.follow = follow

	if follow {
		widget.logs.ScrollToEnd()

		return
	}

	// ScrollTo clears the "track end" flag that ScrollToEnd sets; scrolling to where the view
	// already is pins it there without moving it.
	widget.logs.ScrollTo(widget.logs.GetScrollOffset())
}

// SetFrozen stops the view from changing while frozen; lines are still buffered and shown on unfreeze.
func (widget *LogViewer) SetFrozen(frozen bool) {
	if widget.frozen == frozen {
		return
	}

	widget.frozen = frozen

	if !frozen {
		widget.renderLogs()
	}
}

// ScrollToBeginning jumps to the oldest line, which stops following: a view that tracks the end
// would jump straight back down on the next line.
func (widget *LogViewer) ScrollToBeginning() {
	widget.SetFollow(false)
	widget.logs.ScrollToBeginning()
}

// ScrollToEnd jumps to the newest line and resumes following.
func (widget *LogViewer) ScrollToEnd() {
	widget.SetFollow(true)
}

// activateSearch shows the search input below the log view.
func (widget *LogViewer) activateSearch() {
	if widget.filterActive {
		widget.app.SetFocus(widget.filterInput)

		return
	}

	widget.filterActive = true
	widget.filterInput.SetText(widget.filterText)
	widget.SetRows(1, 0, 1)
	widget.AddItem(widget.filterInput, 2, 0, 1, 1, 0, 0, true)
	widget.app.SetFocus(widget.filterInput)
}

// deactivateSearch hides the search input. If clearText is true, the filter is also cleared.
func (widget *LogViewer) deactivateSearch(clearText bool) {
	if !widget.filterActive {
		if clearText && widget.filterText != "" {
			widget.filterText = ""
			widget.filterInput.SetText("")
			widget.renderLogs()
		}

		return
	}

	hadFilter := widget.filterText != ""

	if clearText {
		widget.filterText = ""
		widget.filterInput.SetText("")
	}

	widget.filterActive = false
	widget.RemoveItem(widget.filterInput)
	widget.SetRows(1, 0)
	widget.app.SetFocus(&widget.logs)

	if clearText && hadFilter {
		widget.renderLogs()
	}
}

// WriteLog writes the log line to the widget.
func (widget *LogViewer) WriteLog(logLine, logError string) {
	entry := logEntry{text: logLine, isError: logError != ""}
	if entry.isError {
		entry.text = logError
	}

	// drop the noData placeholder before the first line is appended
	if len(widget.entries) == 0 && !widget.frozen {
		widget.logs.Clear()
	}

	widget.entries = append(widget.entries, entry)
	if len(widget.entries) > maxLogLines {
		widget.entries = widget.entries[len(widget.entries)-maxLogLines:]
	}

	// any write makes the TextView move its rows, which breaks terminal text selection
	if widget.frozen {
		return
	}

	if formatted, ok := formatLogEntry(entry, widget.filterText); ok {
		widget.logs.Write([]byte(formatted)) //nolint:errcheck
	}
}

// renderLogs rebuilds the log view from the buffered entries, applying the current filter.
func (widget *LogViewer) renderLogs() {
	widget.logs.Clear()

	for _, entry := range widget.entries {
		if formatted, ok := formatLogEntry(entry, widget.filterText); ok {
			widget.logs.Write([]byte(formatted)) //nolint:errcheck
		}
	}

	if widget.follow {
		widget.logs.ScrollToEnd()
	}
}

// lowerWithOffsets lowercases text and returns, for each byte index of the result,
// the byte index in text it originated from. The returned slice has one extra
// trailing entry equal to len(text), so the end of a match is always addressable.
func lowerWithOffsets(text string) (string, []int) {
	var sb strings.Builder

	sb.Grow(len(text))

	offsets := make([]int, 0, len(text)+1)

	for i, r := range text {
		before := sb.Len()

		sb.WriteRune(unicode.ToLower(r))

		for range sb.Len() - before {
			offsets = append(offsets, i)
		}
	}

	return sb.String(), append(offsets, len(text))
}

// formatLogEntry renders a single log entry as tview markup, highlighting filter
// matches. The second return value is false when filter is non-empty and the
// entry doesn't match, meaning the line should not be displayed.
func formatLogEntry(entry logEntry, filter string) (string, bool) {
	if filter == "" {
		if entry.isError {
			return "[red]" + tview.Escape(entry.text) + "[-]\n", true
		}

		return tview.Escape(entry.text) + "\n", true
	}

	lowText, offsets := lowerWithOffsets(entry.text)
	lowFilter := strings.ToLower(filter)

	if !strings.Contains(lowText, lowFilter) {
		return "", false
	}

	baseColor := ""
	if entry.isError {
		baseColor = "[red]"
	}

	var sb strings.Builder

	sb.WriteString(baseColor)

	// search in the lowercased text, but always slice the original text through
	// offsets: lowercasing may change byte lengths, so a lowercased index is never
	// a valid index into entry.text.
	searchStart := 0

	for {
		rel := strings.Index(lowText[searchStart:], lowFilter)
		if rel < 0 {
			sb.WriteString(tview.Escape(entry.text[offsets[searchStart]:]))

			break
		}

		matchLow := searchStart + rel
		matchStart, matchEnd := offsets[matchLow], offsets[matchLow+len(lowFilter)]

		sb.WriteString(tview.Escape(entry.text[offsets[searchStart]:matchStart]))
		sb.WriteString("[yellow]")
		sb.WriteString(tview.Escape(entry.text[matchStart:matchEnd]))
		sb.WriteString("[-]")
		sb.WriteString(baseColor)

		searchStart = matchLow + len(lowFilter)
	}

	if baseColor != "" {
		sb.WriteString("[-]")
	}

	sb.WriteString("\n")

	return sb.String(), true
}
