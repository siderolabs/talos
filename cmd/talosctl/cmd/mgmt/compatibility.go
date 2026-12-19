// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package mgmt

import (
	"fmt"

	"github.com/blang/semver/v4"
	"github.com/siderolabs/go-kubernetes/kubernetes/upgrade"
	"github.com/spf13/cobra"

	"github.com/siderolabs/talos/pkg/cli"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/compatibility"
	"github.com/siderolabs/talos/pkg/machinery/version"
)

func newCompatibilityCmd(clientVersion string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "compatibility",
		Short: "Check version compatibility offline",
	}

	var talosVersion, kubernetesVersion, fromVersion string

	kubernetesCmd := &cobra.Command{
		Use:   "kubernetes",
		Short: "Check whether a Talos version supports a Kubernetes version",
		Long: `Check Kubernetes compatibility offline using the data built into talosctl.
The requested Talos version must be at most the talosctl version.
Use --from-kubernetes-version to also check an upgrade path.`,
		Example: "  talosctl compatibility kubernetes --talos-version v1.14.8 --kubernetes-version v1.37.4 --from-kubernetes-version v1.36.0",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			requested, err := semver.ParseTolerant(talosVersion)
			if err != nil {
				return fmt.Errorf("invalid Talos version %q: %w", talosVersion, err)
			}

			built, err := semver.ParseTolerant(version.Trim(clientVersion))
			if err != nil {
				return fmt.Errorf("invalid talosctl version %q: %w", clientVersion, err)
			}

			if requested.GT(built) {
				return fmt.Errorf("Talos version %s is newer than talosctl version %s", talosVersion, clientVersion)
			}

			talos, err := compatibility.ParseTalosVersion(&machine.VersionInfo{Tag: talosVersion})
			if err != nil {
				return err
			}

			kubernetes, err := compatibility.ParseKubernetesVersion(kubernetesVersion)
			if err != nil {
				return fmt.Errorf("invalid Kubernetes version %q: %w", kubernetesVersion, err)
			}

			if err = kubernetes.SupportedWith(talos); err != nil {
				return err
			}

			if cmd.Flags().Changed("from-kubernetes-version") {
				path, err := upgrade.NewPath(fromVersion, kubernetesVersion)
				if err != nil {
					return fmt.Errorf("error creating upgrade path %w", err)
				}

				if !path.IsSupported() {
					return fmt.Errorf("unsupported upgrade path %s (from %q to %q)", path, path.FromVersion(), path.ToVersion())
				}
			}

			return nil
		},
	}

	kubernetesCmd.Flags().StringVar(&talosVersion, "talos-version", "", "Talos version to check")
	kubernetesCmd.Flags().StringVar(&kubernetesVersion, "kubernetes-version", "", "target Kubernetes version to check")
	kubernetesCmd.Flags().StringVar(&fromVersion, "from-kubernetes-version", "", "current Kubernetes version to check the upgrade path from")
	cli.Should(kubernetesCmd.MarkFlagRequired("talos-version"))
	cli.Should(kubernetesCmd.MarkFlagRequired("kubernetes-version"))

	cmd.AddCommand(kubernetesCmd)

	return cmd
}

func init() {
	addCommand(newCompatibilityCmd(version.Tag))
}
