// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//go:build integration_cli

package cli

import (
	"os"
	"path/filepath"

	"github.com/google/uuid"

	"github.com/siderolabs/talos/internal/integration/base"
)

// HypervisorScreenshotSuite verifies the talosctl hypervisor screenshot command.
//
// Capturing and scaling a real image is covered by the API suite, as it needs a running guest.
type HypervisorScreenshotSuite struct {
	base.CLISuite
}

// SuiteName ...
func (suite *HypervisorScreenshotSuite) SuiteName() string {
	return "cli.HypervisorScreenshotSuite"
}

// TestScaleFlagsUnknownVM asserts that a bounded request for an unknown virtual machine fails, leaving no file.
func (suite *HypervisorScreenshotSuite) TestScaleFlagsUnknownVM() {
	node := suite.RandomDiscoveredNodeInternalIP()
	output := filepath.Join(suite.T().TempDir(), "screenshot.png")

	suite.RunCLI(
		[]string{
			"hypervisor", "screenshot", "--nodes", node, "--max-width", "320", "--max-height", "200",
			"--output", output, "no-such-vm-" + uuid.NewString(),
		},
		base.ShouldFail(),
		base.StderrNotEmpty(),
		base.StdoutEmpty(),
	)

	_, err := os.Stat(output)
	suite.Require().ErrorIs(err, os.ErrNotExist, "a failed screenshot must not leave a file")
}

// TestScaleFlagsRejectNegative asserts that the bounds are unsigned.
func (suite *HypervisorScreenshotSuite) TestScaleFlagsRejectNegative() {
	for _, flag := range []string{"--max-width", "--max-height"} {
		suite.RunCLI(
			[]string{"hypervisor", "screenshot", flag, "-1", "vm"},
			base.ShouldFail(),
			base.StderrNotEmpty(),
			base.StdoutEmpty(),
		)
	}
}

func init() {
	allSuites = append(allSuites, new(HypervisorScreenshotSuite))
}
