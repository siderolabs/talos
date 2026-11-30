// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/client"
)

var hypervisorScreenshotCmdFlags struct {
	output    string
	force     bool
	maxWidth  uint32
	maxHeight uint32
}

// hypervisorScreenshotCmd represents the hypervisor screenshot command.
var hypervisorScreenshotCmd = &cobra.Command{
	Use:   "screenshot <vm-name>",
	Short: "Capture the display of a virtual machine",
	Long: `Captures the current display of a running virtual machine with VNC enabled and writes it as a PNG image.

The image is at the guest's native resolution, unless --max-width or --max-height is set:
then it is scaled down on the node to fit, keeping its aspect ratio. It is never enlarged.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		output := hypervisorScreenshotCmdFlags.output
		if output == "" {
			output = args[0] + ".png"
		}

		// Fail before capturing; writeScreenshot checks again without racing.
		if !hypervisorScreenshotCmdFlags.force {
			if _, err := os.Stat(output); err == nil {
				return screenshotExistsError(output)
			}
		}

		return withHypervisorNode(cmd.Context(), "talosctl hypervisor screenshot", func(ctx context.Context, c *client.Client) error {
			stream, err := c.HypervisorService().Screenshot(ctx, &machine.VirtualMachineScreenshotRequest{
				Name:      args[0],
				MaxWidth:  hypervisorScreenshotCmdFlags.maxWidth,
				MaxHeight: hypervisorScreenshotCmdFlags.maxHeight,
			})
			if err != nil {
				return err
			}

			r, err := client.ReadStream(stream)
			if err != nil {
				return err
			}

			defer r.Close() //nolint:errcheck

			size, err := writeScreenshot(output, r, hypervisorScreenshotCmdFlags.force)
			if err != nil {
				return err
			}

			fmt.Fprintf(cmd.ErrOrStderr(), "wrote %s (%d bytes)\n", output, size)

			return nil
		})
	},
}

func screenshotExistsError(path string) error {
	return fmt.Errorf("file %q already exists, use --force to overwrite", path)
}

// writeScreenshot copies the image from r into a temporary file next to path, then
// moves it to path once r is drained, so a failed capture leaves no partial file behind.
// It refuses to replace an existing file unless force is set.
func writeScreenshot(path string, r io.Reader, force bool) (int64, error) {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return 0, fmt.Errorf("write screenshot: %w", err)
	}

	tmp := f.Name()

	defer os.Remove(tmp) //nolint:errcheck // Gone after a successful rename.
	defer f.Close()      //nolint:errcheck

	size, err := io.Copy(f, r)
	if err != nil {
		return 0, fmt.Errorf("receive screenshot: %w", err)
	}

	if err = f.Close(); err != nil {
		return 0, fmt.Errorf("write screenshot: %w", err)
	}

	if force {
		err = os.Rename(tmp, path)
	} else {
		// Unlike a rename, a link fails rather than replace a file created meanwhile.
		err = os.Link(tmp, path)
	}

	if errors.Is(err, fs.ErrExist) {
		return 0, screenshotExistsError(path)
	}

	if err != nil {
		return 0, fmt.Errorf("write screenshot: %w", err)
	}

	return size, nil
}

func init() {
	hypervisorScreenshotCmd.Flags().StringVarP(&hypervisorScreenshotCmdFlags.output, "output", "o", "",
		"output file path (defaults to <vm-name>.png)")
	hypervisorScreenshotCmd.Flags().BoolVarP(&hypervisorScreenshotCmdFlags.force, "force", "f", false,
		"overwrite the output file if it already exists")
	hypervisorScreenshotCmd.Flags().Uint32Var(&hypervisorScreenshotCmdFlags.maxWidth, "max-width", 0,
		"scale the image down to at most this width in pixels, keeping its aspect ratio (0 for no bound)")
	hypervisorScreenshotCmd.Flags().Uint32Var(&hypervisorScreenshotCmdFlags.maxHeight, "max-height", 0,
		"scale the image down to at most this height in pixels, keeping its aspect ratio (0 for no bound)")

	hypervisorCmd.AddCommand(hypervisorScreenshotCmd)
}
