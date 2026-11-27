// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"time"

	"github.com/spf13/cobra"

	"github.com/siderolabs/talos/internal/pkg/dashboard"
)

var dashboardCmdFlags struct {
	interval time.Duration
}

// dashboardCmd represents the monitor command.
var dashboardCmd = &cobra.Command{
	Use:   "dashboard",
	Short: "Cluster dashboard with node overview, containers, logs and real-time metrics",
	Long: `Provide a text-based UI to navigate node overview, containers, logs and real-time metrics.

Keyboard shortcuts:

 - ? - show the keyboard shortcuts of the current screen, <Esc> closes the popup
 - <F1>, <F2>, ... - switch the screen
 - h, <Left> - switch one node to the left
 - l, <Right> - switch one node to the right
 - <C-z> - pause updates
`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()

		clientFactory, err := NewClientFactory(ctx, nil)
		if err != nil {
			return err
		}

		defer clientFactory.Close() //nolint:errcheck

		c, err := clientFactory.BuildRandomEndpointClient(ctx)
		if err != nil {
			return err
		}

		return dashboard.Run(
			ctx, c,
			dashboard.WithInterval(dashboardCmdFlags.interval),
			dashboard.WithScreens(dashboard.ScreenSummary, dashboard.ScreenMonitor, dashboard.ScreenContainers, dashboard.ScreenVMs, dashboard.ScreenResourceExplorer),
			dashboard.WithAllowExitKeys(true),
			dashboard.WithNodes(clientFactory.Nodes()...),
		)
	},
}

func init() {
	dashboardCmd.Flags().DurationVarP(&dashboardCmdFlags.interval, "update-interval", "d", 3*time.Second, "interval between updates")
	addCommand(dashboardCmd)
}
