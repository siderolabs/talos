// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package dashboard

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/siderolabs/talos/internal/pkg/dashboard/apidata"
	"github.com/siderolabs/talos/internal/pkg/dashboard/components"
	"github.com/siderolabs/talos/internal/pkg/dashboard/resourcedata"
)

// SummaryGrid represents the summary grid with the basic node information and the logs.
type SummaryGrid struct {
	tview.Grid

	app *tview.Application

	apiDataListeners    []APIDataListener
	resourceListeners   []ResourceDataListener
	nodeSelectListeners []NodeSelectListener

	active     bool
	node       string
	logViewers map[string]*components.LogViewer
	logsFrozen bool

	talosInfo         *components.TalosInfo
	kubernetesInfo    *components.KubernetesInfo
	networkInfo       *components.NetworkInfo
	kubernetesVisible bool

	diagnostics        *components.Diagnostics
	diagnosticsVisible bool

	shortcuts components.Shortcuts
}

const summaryTopFixedRows = 7

// NewSummaryGrid initializes SummaryGrid.
func NewSummaryGrid(app *tview.Application) *SummaryGrid {
	widget := &SummaryGrid{
		app:        app,
		Grid:       *tview.NewGrid(),
		logViewers: make(map[string]*components.LogViewer),
	}

	widget.talosInfo = components.NewTalosInfo()
	widget.kubernetesInfo = components.NewKubernetesInfo()
	widget.networkInfo = components.NewNetworkInfo()
	widget.diagnostics = components.NewDiagnostics()

	// the Kubernetes column is hidden until the Kubernetes version is detected
	widget.refreshLayout()

	widget.shortcuts = components.Shortcuts{
		components.FollowShortcut(func() *components.LogViewer { return widget.logViewer(widget.node) }, nil, nil),
	}

	widget.SetInputCapture(widget.handleKey)

	widget.apiDataListeners = []APIDataListener{
		widget.kubernetesInfo,
	}

	widget.resourceListeners = []ResourceDataListener{
		widget.talosInfo,
		widget.kubernetesInfo,
		widget.networkInfo,
		widget.diagnostics,
	}

	widget.nodeSelectListeners = []NodeSelectListener{
		widget.talosInfo,
		widget.kubernetesInfo,
		widget.networkInfo,
		widget.diagnostics,
	}

	return widget
}

// OnNodeSelect implements the NodeSelectListener interface.
func (widget *SummaryGrid) OnNodeSelect(node string) {
	widget.node = node

	widget.updateLogViewer(true)

	for _, nodeSelectListener := range widget.nodeSelectListeners {
		nodeSelectListener.OnNodeSelect(node)
	}

	widget.updateKubernetesVisibility()
	widget.updateDiagnostics()
}

// OnAPIDataChange implements the APIDataListener interface.
func (widget *SummaryGrid) OnAPIDataChange(node string, data *apidata.Data) {
	for _, dataWidget := range widget.apiDataListeners {
		dataWidget.OnAPIDataChange(node, data)
	}

	widget.updateKubernetesVisibility()
}

// OnResourceDataChange implements the ResourceDataListener interface.
func (widget *SummaryGrid) OnResourceDataChange(nodeResource resourcedata.Data) {
	for _, resourceListener := range widget.resourceListeners {
		resourceListener.OnResourceDataChange(nodeResource)
	}

	widget.updateKubernetesVisibility()
	widget.updateDiagnostics()
}

// OnLogDataChange implements the LogDataListener interface.
func (widget *SummaryGrid) OnLogDataChange(node, logLine, logError string) {
	widget.logViewer(node).WriteLog(logLine, logError)
}

// updateKubernetesVisibility shows or hides the Kubernetes column based on whether
// Kubernetes is configured on the selected node.
func (widget *SummaryGrid) updateKubernetesVisibility() {
	if widget.kubernetesInfo.Configured() == widget.kubernetesVisible {
		return
	}

	widget.kubernetesVisible = !widget.kubernetesVisible

	widget.refreshLayout()
}

// refreshLayout re-builds the grid layout, as the number of columns depends on
// the Kubernetes column visibility.
func (widget *SummaryGrid) refreshLayout() {
	widget.Clear()

	widget.diagnosticsVisible = false
	widget.SetRows(summaryTopFixedRows, 0)

	if widget.kubernetesVisible {
		widget.SetColumns(-3, -2, -3)

		widget.AddItem(widget.talosInfo, 0, 0, 1, 1, 0, 0, false)
		widget.AddItem(widget.kubernetesInfo, 0, 1, 1, 1, 0, 0, false)
		widget.AddItem(widget.networkInfo, 0, 2, 1, 1, 0, 0, false)
	} else {
		widget.SetColumns(-1, -1)

		widget.AddItem(widget.talosInfo, 0, 0, 1, 1, 0, 0, false)
		widget.AddItem(widget.networkInfo, 0, 1, 1, 1, 0, 0, false)
	}

	widget.updateLogViewer(false)
	widget.updateDiagnostics()
}

// columns returns the number of grid columns in the current layout.
func (widget *SummaryGrid) columns() int {
	if widget.kubernetesVisible {
		return 3
	}

	return 2
}

func (widget *SummaryGrid) updateDiagnostics() {
	height := widget.diagnostics.GetCurrentHeight()

	switch {
	case height == 0 && widget.diagnosticsVisible:
		widget.RemoveItem(widget.diagnostics)
		widget.SetRows(summaryTopFixedRows, 0)
		widget.diagnosticsVisible = false
	case height > 0 && !widget.diagnosticsVisible:
		widget.SetRows(summaryTopFixedRows, 0, height)
		widget.AddItem(widget.diagnostics, 2, 0, 1, widget.columns(), 0, 0, false)
		widget.diagnosticsVisible = true
	case height > 0:
		widget.SetRows(summaryTopFixedRows, 0, height)
	}
}

// updateLogViewer shows the log viewer of the selected node. It focuses it only when asked to,
// so background refreshes don't steal the focus.
func (widget *SummaryGrid) updateLogViewer(focus bool) {
	if !widget.active {
		return
	}

	widget.logViewer(widget.node)

	for currNode, logViewer := range widget.logViewers {
		if currNode == widget.node {
			widget.AddItem(logViewer, 1, 0, 1, widget.columns(), 0, 0, false)

			if focus {
				widget.app.SetFocus(logViewer)
			}

			return
		}

		widget.RemoveItem(logViewer)
	}
}

func (widget *SummaryGrid) logViewer(node string) *components.LogViewer {
	logViewer, ok := widget.logViewers[node]
	if !ok {
		logViewer = components.NewLogViewer(widget.app)
		logViewer.SetFrozen(widget.logsFrozen)

		widget.logViewers[node] = logViewer
	}

	return logViewer
}

// setLogsFrozen implements the logFreezer interface.
func (widget *SummaryGrid) setLogsFrozen(frozen bool) {
	widget.logsFrozen = frozen

	for _, logViewer := range widget.logViewers {
		logViewer.SetFrozen(frozen)
	}
}

// handleKey runs the screen shortcuts, except while the log filter input has the focus.
func (widget *SummaryGrid) handleKey(event *tcell.EventKey) *tcell.EventKey {
	if _, isInput := widget.app.GetFocus().(*tview.InputField); isInput {
		return event
	}

	return widget.shortcuts.Capture(event)
}

// keyBindings implements keyBindingsProvider.
func (widget *SummaryGrid) keyBindings() []components.KeyBinding {
	return append(widget.shortcuts.Bindings(), widget.logViewer(widget.node).Shortcuts().Bindings()...)
}

// logFollowState implements the logFollower interface.
func (widget *SummaryGrid) logFollowState() (follow, visible bool) {
	return widget.logViewer(widget.node).Follow(), true
}

// OnScreenSelect implements the screenSelectListener interface.
func (widget *SummaryGrid) onScreenSelect(active bool) {
	widget.active = active

	widget.updateLogViewer(true)
}
