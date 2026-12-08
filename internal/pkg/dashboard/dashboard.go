// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package dashboard implements a text-based UI dashboard.
package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	_ "github.com/gdamore/tcell/v2/terminfo/l/linux" // linux terminal is used when running on the machine, but not included with tcell_minimal
	"github.com/rivo/tview"
	"github.com/siderolabs/gen/xslices"
	"golang.org/x/sync/errgroup"

	"github.com/siderolabs/talos/internal/pkg/dashboard/apidata"
	"github.com/siderolabs/talos/internal/pkg/dashboard/components"
	"github.com/siderolabs/talos/internal/pkg/dashboard/logdata"
	"github.com/siderolabs/talos/internal/pkg/dashboard/resourcedata"
	"github.com/siderolabs/talos/pkg/machinery/client"
)

func init() {
	// Inherit the color scheme from the terminal: leave the foreground and background
	// at the terminal defaults, so that the dashboard is readable on both dark and
	// light themes without any detection or configuration.
	//
	// Accent colors elsewhere in the dashboard are ANSI-16 names (red, green, yellow,
	// gray, ...) on purpose: tcell renders those as palette indices, so the terminal
	// remaps them to the theme the user picked. Absolute (RGB) colors bypass the
	// palette and must not be used.
	tview.Styles.PrimitiveBackgroundColor = tcell.ColorDefault
	tview.Styles.PrimaryTextColor = tcell.ColorDefault
	tview.Styles.BorderColor = tcell.ColorDefault
	tview.Styles.TitleColor = tcell.ColorDefault
	tview.Styles.GraphicsColor = tcell.ColorDefault
}

// ownsNavigationKeys reports whether the focused primitive uses the arrow, h, l and q keys itself:
// a text input, or a button of a dialog, which moves between its buttons with the arrows.
func ownsNavigationKeys(focus tview.Primitive) bool {
	switch focus.(type) {
	case *tview.InputField, *tview.Button:
		return true
	default:
		return false
	}
}

// Screen is a dashboard screen.
type Screen string

const (
	pageMain = "main"

	// ScreenSummary is the summary screen.
	ScreenSummary Screen = "Summary"

	// ScreenMonitor is the monitor (metrics) screen.
	ScreenMonitor Screen = "Monitor"

	// ScreenNetworkConfig is the network configuration screen.
	ScreenNetworkConfig Screen = "Network Config"

	// ScreenConfigURL is the config URL screen.
	ScreenConfigURL Screen = "Config URL"

	// ScreenResourceExplorer is the resource explorer screen.
	ScreenResourceExplorer Screen = "Resources"

	// ScreenContainers is the containers screen.
	ScreenContainers Screen = "Containers"

	// ScreenVMs is the virtual machines screen.
	ScreenVMs Screen = "VMs"
)

// APIDataListener is a listener which is notified when API-sourced data is updated.
type APIDataListener interface {
	OnAPIDataChange(node string, data *apidata.Data)
}

// ResourceDataListener is a listener which is notified when a resource is updated.
type ResourceDataListener interface {
	OnResourceDataChange(data resourcedata.Data)
}

// LogDataListener is a listener which is notified when a log line is received.
type LogDataListener interface {
	OnLogDataChange(node, logLine, logError string)
}

// NodeSelectListener is a listener which is notified when a node is selected.
type NodeSelectListener interface {
	OnNodeSelect(node string)
}

// TickerListener is a listener which is notified on every tick.
type TickerListener interface {
	OnTick()
}

type screenConfig struct {
	screenKey           string
	screen              Screen
	keyCode             tcell.Key
	primitive           screenSelectListener
	allowNodeNavigation bool
}

// screenSelectListener is a listener which is notified when a screen is selected.
type screenSelectListener interface {
	tview.Primitive

	onScreenSelect(active bool)
}

// logFreezer is a screen whose log panes can be frozen while the dashboard is paused.
type logFreezer interface {
	setLogsFrozen(frozen bool)
}

// logFollower is a screen which can show a log pane that follows new lines or not.
type logFollower interface {
	logFollowState() (follow, visible bool)
}

// Dashboard implements the summary dashboard.
type Dashboard struct {
	cli      *client.Client
	interval time.Duration

	apiDataSource      *apidata.Source
	resourceDataSource *resourcedata.Source
	logDataSource      *logdata.Source

	apiDataListeners      []APIDataListener
	resourceDataListeners []ResourceDataListener
	logDataListeners      []LogDataListener
	nodeSelectListeners   []NodeSelectListener
	tickerListeners       []TickerListener

	app *tview.Application

	mainGrid *tview.Grid

	pages *tview.Pages

	shortcuts     components.Shortcuts
	helpOverlay   *helpOverlay
	helpPrevFocus tview.Primitive
	allowExitKeys bool

	selectedScreenConfig *screenConfig
	screenConfigs        []screenConfig
	footer               *components.Footer
	topBar               *tview.Flex
	indicators           *components.Indicators

	data *apidata.Data

	selectedNodeIndex int
	selectedNode      string
	paused            bool
	nodeSet           map[string]struct{}
	nodes             []string
}

// buildDashboard initializes the summary dashboard.
//
//nolint:gocyclo,cyclop
func buildDashboard(ctx context.Context, cli *client.Client, opts ...Option) (*Dashboard, error) {
	options := defaultOptions()

	for _, opt := range opts {
		opt(options)
	}

	nodes := getSortedNodeAliases(options.nodes)

	dashboard := &Dashboard{
		cli:           cli,
		interval:      options.interval,
		app:           tview.NewApplication(),
		nodeSet:       make(map[string]struct{}),
		nodes:         nodes,
		allowExitKeys: options.allowExitKeys,
		helpOverlay:   newHelpOverlay(),
	}

	dashboard.mainGrid = tview.NewGrid().
		SetRows(1, 0, 1).
		SetColumns(0)

	dashboard.pages = tview.NewPages().
		AddPage(pageMain, dashboard.mainGrid, true, true).
		AddPage(pageHelp, dashboard.helpOverlay, true, false)

	dashboard.app.SetRoot(dashboard.pages, true).SetFocus(dashboard.pages)

	header := components.NewHeader()

	dashboard.indicators = components.NewIndicators()
	dashboard.indicators.HelpClick = dashboard.showHelp

	dashboard.topBar = tview.NewFlex().
		AddItem(header, 0, 1, false).
		AddItem(dashboard.indicators, dashboard.indicators.Width(), 0, false)

	dashboard.mainGrid.AddItem(dashboard.topBar, 0, 0, 1, 1, 0, 0, false)

	if err := dashboard.initScreenConfigs(ctx, options.screens); err != nil {
		return nil, err
	}

	screenKeyToName := xslices.ToMap(dashboard.screenConfigs, func(t screenConfig) (string, string) {
		return t.screenKey, string(t.screen)
	})

	dashboard.footer = components.NewFooter(screenKeyToName, nodes)

	dashboard.footer.NodeClick = func(node string) {
		allowNodeNavigation := dashboard.selectedScreenConfig != nil && dashboard.selectedScreenConfig.allowNodeNavigation
		if !allowNodeNavigation {
			return
		}

		for i, n := range dashboard.nodes {
			if n == node {
				dashboard.selectNodeByIndex(i)

				break
			}
		}
	}

	dashboard.footer.ScreenClick = func(screenName string) {
		dashboard.selectScreen(Screen(screenName))
	}

	dashboard.initShortcuts()

	dashboard.app.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if dashboard.helpVisible() {
			return dashboard.handleHelpKey(event)
		}

		return dashboard.shortcuts.Capture(event)
	})

	dashboard.mainGrid.AddItem(dashboard.footer, 2, 0, 1, 1, 0, 0, false)

	// The follow state changes in many places (keys, clicks, node and screen switches) and the
	// app's captures run before the screens handle the event, so check it before each draw.
	dashboard.app.SetBeforeDrawFunc(func(tcell.Screen) bool {
		dashboard.refreshFollowIndicator()

		return false
	})

	dashboard.apiDataListeners = []APIDataListener{
		header,
	}

	dashboard.resourceDataListeners = []ResourceDataListener{
		header,
	}

	dashboard.logDataListeners = []LogDataListener{}

	dashboard.nodeSelectListeners = []NodeSelectListener{
		header,
		dashboard.footer,
	}

	dashboard.tickerListeners = []TickerListener{
		header,
	}

	for _, config := range dashboard.screenConfigs {
		screenPrimitive := config.primitive

		apiDataListener, ok := screenPrimitive.(APIDataListener)
		if ok {
			dashboard.apiDataListeners = append(dashboard.apiDataListeners, apiDataListener)
		}

		resourceDataListener, ok := screenPrimitive.(ResourceDataListener)
		if ok {
			dashboard.resourceDataListeners = append(dashboard.resourceDataListeners, resourceDataListener)
		}

		logDataListener, ok := screenPrimitive.(LogDataListener)
		if ok {
			dashboard.logDataListeners = append(dashboard.logDataListeners, logDataListener)
		}

		nodeSelectListener, ok := screenPrimitive.(NodeSelectListener)
		if ok {
			dashboard.nodeSelectListeners = append(dashboard.nodeSelectListeners, nodeSelectListener)
		}
	}

	dashboard.apiDataSource = &apidata.Source{
		Client:   cli,
		Interval: options.interval,
		Nodes:    nodes,
	}

	dashboard.resourceDataSource = &resourcedata.Source{
		COSI:  cli.State(),
		Nodes: nodes,
	}

	dashboard.logDataSource = logdata.NewSource(cli, nodes)

	// SetScreen initializes the terminal right away, so it goes last to not leave it set up on error.
	inner, err := tcell.NewScreen()
	if err != nil {
		return nil, err
	}

	screen := newDiffScreen(inner)

	if dashboard.app.SetScreen(screen); screen.initErr != nil {
		return nil, screen.initErr
	}

	// tview's Run skips mouse setup for a preset screen, so enable it after SetScreen.
	dashboard.app.EnableMouse(true)

	return dashboard, nil
}

// initShortcuts declares the global shortcuts. Apart from the screen switches and <C-z>, they are
// disabled while a text input or a dialog button has the focus.
func (d *Dashboard) initShortcuts() {
	notInInput := func() bool {
		return !ownsNavigationKeys(d.app.GetFocus())
	}

	nodeNavigation := func() bool {
		return notInInput() && d.selectedScreenConfig != nil && d.selectedScreenConfig.allowNodeNavigation
	}

	d.shortcuts = make(components.Shortcuts, 0, len(d.screenConfigs)+5)

	for _, config := range d.screenConfigs {
		d.shortcuts = append(d.shortcuts, components.Shortcut{
			Keys:        []components.Key{components.CodeKey(config.keyCode)},
			Description: fmt.Sprintf("show the %s screen", config.screen),
			Run:         func() { d.selectScreen(config.screen) },
		})
	}

	d.shortcuts = append(
		d.shortcuts,
		components.Shortcut{
			Keys:        []components.Key{components.RuneKey('?')},
			Description: "show or hide this help",
			When:        notInInput,
			Run:         d.showHelp,
		},
		components.Shortcut{
			Keys:        []components.Key{components.RuneKey('h'), components.CodeKey(tcell.KeyLeft)},
			Description: "switch one node to the left",
			When:        nodeNavigation,
			Run:         func() { d.selectNodeByIndex(d.selectedNodeIndex - 1) },
		},
		components.Shortcut{
			Keys:        []components.Key{components.RuneKey('l'), components.CodeKey(tcell.KeyRight)},
			Description: "switch one node to the right",
			When:        nodeNavigation,
			Run:         func() { d.selectNodeByIndex(d.selectedNodeIndex + 1) },
		},
		components.Shortcut{
			Keys:        []components.Key{components.CodeKey(tcell.KeyCtrlZ)},
			Description: "pause or resume updates",
			Run: func() {
				d.paused = !d.paused
				d.indicators.SetPaused(d.paused)
				d.topBar.ResizeItem(d.indicators, d.indicators.Width(), 0)

				for _, config := range d.screenConfigs {
					if freezer, ok := config.primitive.(logFreezer); ok {
						freezer.setLogsFrozen(d.paused)
					}
				}
			},
		},
		components.Shortcut{
			Keys:        []components.Key{components.RuneKey('q'), components.CodeKey(tcell.KeyCtrlC)},
			Description: "quit",
			When:        func() bool { return d.allowExitKeys && notInInput() },
			Run:         d.app.Stop,
		},
	)
}

// newScreenPrimitive builds the primitive implementing the given screen, or nil when the screen is
// unknown.
func (d *Dashboard) newScreenPrimitive(ctx context.Context, screen Screen) screenSelectListener { //nolint:ireturn
	switch screen {
	case ScreenSummary:
		return NewSummaryGrid(d.app)
	case ScreenMonitor:
		return NewMonitorGrid(d.app)
	case ScreenNetworkConfig:
		return NewNetworkConfigGrid(ctx, d)
	case ScreenConfigURL:
		return NewConfigURLGrid(ctx, d)
	case ScreenResourceExplorer:
		return NewResourceExplorerGrid(ctx, d)
	case ScreenContainers:
		return NewContainersGrid(ctx, d)
	case ScreenVMs:
		return NewVMsGrid(ctx, d)
	default:
		return nil
	}
}

func (d *Dashboard) initScreenConfigs(ctx context.Context, screens []Screen) error {
	d.screenConfigs = make([]screenConfig, 0, len(screens))

	for i, screen := range screens {
		primitive := d.newScreenPrimitive(ctx, screen)
		if primitive == nil {
			return fmt.Errorf("unknown screen %s", screen)
		}

		config := screenConfig{
			screenKey:           fmt.Sprintf("F%d", i+1),
			screen:              screen,
			keyCode:             tcell.KeyF1 + tcell.Key(i),
			primitive:           primitive,
			allowNodeNavigation: true,
		}

		if screen == ScreenNetworkConfig || screen == ScreenConfigURL {
			config.allowNodeNavigation = false
		}

		d.screenConfigs = append(d.screenConfigs, config)
	}

	return nil
}

// Run starts the dashboard.
func Run(ctx context.Context, cli *client.Client, opts ...Option) (runErr error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	dashboard, err := buildDashboard(ctx, cli, opts...)
	if err != nil {
		return err
	}

	// handle panic & stop dashboard gracefully on exit; the terminal is already set up
	defer func() {
		if r := recover(); r != nil {
			runErr = fmt.Errorf("dashboard panic: %v", r)
		}

		dashboard.app.Stop()
	}()

	dashboard.selectNodeByIndex(0)

	dashboard.selectScreen(ScreenSummary)

	eg, ctx := errgroup.WithContext(ctx)

	stopFunc := dashboard.startDataHandler(ctx)
	defer stopFunc() //nolint:errcheck

	eg.Go(func() error {
		defer cancel()

		return dashboard.app.Run()
	})

	// stop dashboard when the context is canceled
	eg.Go(func() error {
		<-ctx.Done()

		dashboard.app.Stop()

		return nil
	})

	return eg.Wait()
}

// startDataHandler starts the data and log update handler and returns a function to stop it.
//
//nolint:gocyclo
func (d *Dashboard) startDataHandler(ctx context.Context) func() error {
	var eg errgroup.Group

	ctx, cancel := context.WithCancel(ctx)

	stopFunc := func() error {
		cancel()

		err := eg.Wait()
		if errors.Is(err, context.Canceled) {
			return nil
		}

		return err
	}

	eg.Go(func() error {
		// start API data source
		dataCh := d.apiDataSource.Run(ctx)
		defer d.apiDataSource.Stop()

		// start resources data source
		d.resourceDataSource.Run(ctx)
		defer d.resourceDataSource.Stop() //nolint:errcheck

		// start logs data source
		d.logDataSource.Start(ctx)
		defer d.logDataSource.Stop() //nolint:errcheck

		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case nodeLog := <-d.logDataSource.LogCh:
				// Drain any additional log lines that are immediately available,
				// so a burst of logs produces one closure instead of one per line.
				logs := []logdata.Data{nodeLog}

			drainLogs:
				for {
					select {
					case nl := <-d.logDataSource.LogCh:
						logs = append(logs, nl)
					default:
						break drainLogs
					}
				}

				d.app.QueueUpdate(func() {
					for _, l := range logs {
						d.processLog(l.Node, l.Log, l.Error)
					}
				})
			case d.data = <-dataCh:
				d.app.QueueUpdate(func() {
					if !d.paused {
						d.processAPIData()
					}
				})
			case nodeResource := <-d.resourceDataSource.NodeResourceCh:
				d.app.QueueUpdate(func() {
					d.processNodeResource(nodeResource)
				})
			case <-ticker.C:
				// Only the ticker triggers a full redraw, capping redraws at 2 fps.
				d.app.QueueUpdateDraw(func() {
					if !d.paused {
						d.processTick()
					}
				})
			}
		}
	})

	return stopFunc
}

func (d *Dashboard) selectNodeByIndex(index int) {
	if len(d.nodes) == 0 {
		return
	}

	if index < 0 {
		index = 0
	} else if index >= len(d.nodes) {
		index = len(d.nodes) - 1
	}

	d.selectedNode = d.nodes[index]
	d.selectedNodeIndex = index

	d.processAPIData()

	for _, listener := range d.nodeSelectListeners {
		listener.OnNodeSelect(d.selectedNode)
	}
}

// processAPIData re-renders the components with new API-sourced data.
func (d *Dashboard) processAPIData() {
	if d.data == nil {
		return
	}

	for _, component := range d.apiDataListeners {
		component.OnAPIDataChange(d.selectedNode, d.data)
	}
}

// processNodeResource re-renders the components with new resource data.
func (d *Dashboard) processNodeResource(nodeResource resourcedata.Data) {
	for _, component := range d.resourceDataListeners {
		component.OnResourceDataChange(nodeResource)
	}
}

// processLog re-renders the log components with new log data.
func (d *Dashboard) processLog(node, logLine, logError string) {
	for _, component := range d.logDataListeners {
		component.OnLogDataChange(node, logLine, logError)
	}
}

// processTick re-renders the components with ticker.
func (d *Dashboard) processTick() {
	for _, component := range d.tickerListeners {
		component.OnTick()
	}
}

func (d *Dashboard) selectScreen(screen Screen) {
	for _, info := range d.screenConfigs {
		if info.screen == screen {
			d.selectedScreenConfig = &info

			d.mainGrid.AddItem(info.primitive, 1, 0, 1, 1, 0, 0, false)

			info.primitive.onScreenSelect(true)

			continue
		}

		d.mainGrid.RemoveItem(info.primitive)
		info.primitive.onScreenSelect(false)
	}

	d.footer.SelectScreen(string(screen))
}

// refreshFollowIndicator shows the follow state of the selected screen's log pane, if visible.
func (d *Dashboard) refreshFollowIndicator() {
	var follow, visible bool

	if d.selectedScreenConfig != nil {
		if follower, ok := d.selectedScreenConfig.primitive.(logFollower); ok {
			follow, visible = follower.logFollowState()
		}
	}

	if d.indicators.SetFollow(follow, visible) {
		d.topBar.ResizeItem(d.indicators, d.indicators.Width(), 0)
	}
}

// getSortedNodeAliases returns the unique node aliases sorted by their IP address.
func getSortedNodeAliases(nodeAliases []string) []string {
	// if the aliases are IP addresses, compare them as IPs
	// otherwise, compare them as strings
	// all IPs come before non-IPs
	slices.SortFunc(nodeAliases, func(a, b string) int {
		addrA, aErr := netip.ParseAddr(a)

		addrB, bErr := netip.ParseAddr(b)
		if aErr != nil && bErr != nil {
			return strings.Compare(a, b)
		}

		if aErr != nil {
			return 1
		}

		if bErr != nil {
			return -1
		}

		return addrA.Compare(addrB)
	})

	return nodeAliases
}
