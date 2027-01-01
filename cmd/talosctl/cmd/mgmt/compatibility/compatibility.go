// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package compatibility

import "github.com/spf13/cobra"

// Cmd represents the compatibility command.
var Cmd = &cobra.Command{
	Use:   "compatibility",
	Short: "Check offline version compatibility against Talos' support matrix",
}
