// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package compatibility

import (
	"fmt"

	"github.com/siderolabs/go-kubernetes/kubernetes/upgrade"
	"github.com/spf13/cobra"

	"github.com/siderolabs/talos/pkg/cli"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/compatibility"
)

var kubernetesCmdFlags struct {
	talosVersion          string
	kubernetesVersion     string
	fromKubernetesVersion string
}

var kubernetesCmd = &cobra.Command{
	Use:   "kubernetes",
	Short: "Check if a Kubernetes version is supported with a given Talos version",
	Long: `Checks offline whether a Kubernetes version is supported with the specified Talos version.

Also fails when the Talos version is outside the compatibility matrix embedded in this talosctl binary.
Optionally checks the Kubernetes upgrade path when --from-kubernetes-version is set.`,
	Example: `talosctl compatibility kubernetes --talos-version v1.14.0 --kubernetes-version v1.36.0
talosctl compatibility kubernetes --talos-version v1.14.0 --kubernetes-version v1.36.0 --from-kubernetes-version v1.35.0`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		msg, err := checkKubernetesCompatibility(
			kubernetesCmdFlags.talosVersion,
			kubernetesCmdFlags.kubernetesVersion,
			kubernetesCmdFlags.fromKubernetesVersion,
		)
		if err != nil {
			return err
		}

		cmd.Println(msg)

		return nil
	},
}

func checkKubernetesCompatibility(talosVersion, k8sVersion, fromK8sVersion string) (string, error) {
	talosV, err := compatibility.ParseTalosVersion(&machine.VersionInfo{Tag: talosVersion})
	if err != nil {
		return "", fmt.Errorf("failed to parse Talos version %q: %w", talosVersion, err)
	}

	k8sV, err := compatibility.ParseKubernetesVersion(k8sVersion)
	if err != nil {
		return "", fmt.Errorf("failed to parse Kubernetes version %q: %w", k8sVersion, err)
	}

	if err := k8sV.SupportedWith(talosV); err != nil {
		return "", err
	}

	if fromK8sVersion != "" {
		fromK8sV, err := compatibility.ParseKubernetesVersion(fromK8sVersion)
		if err != nil {
			return "", fmt.Errorf("failed to parse source Kubernetes version %q: %w", fromK8sVersion, err)
		}

		path, err := upgrade.NewPath(fromK8sV.String(), k8sV.String())
		if err != nil {
			return "", fmt.Errorf("invalid upgrade path from %q to %q: %w", fromK8sV.String(), k8sV.String(), err)
		}

		if !path.IsSupported() {
			return "", fmt.Errorf("unsupported upgrade path %s (from %q to %q)", path.String(), fromK8sV.String(), k8sV.String())
		}

		return fmt.Sprintf("Talos %s is compatible with Kubernetes %s (upgrade path %s)", talosV.String(), k8sV.String(), path.String()), nil
	}

	return fmt.Sprintf("Talos %s is compatible with Kubernetes %s", talosV.String(), k8sV.String()), nil
}

func init() {
	kubernetesCmd.Flags().StringVar(&kubernetesCmdFlags.talosVersion, "talos-version", "", "Talos version to check compatibility against")
	kubernetesCmd.Flags().StringVar(&kubernetesCmdFlags.kubernetesVersion, "kubernetes-version", "", "target Kubernetes version to check")
	kubernetesCmd.Flags().StringVar(&kubernetesCmdFlags.fromKubernetesVersion, "from-kubernetes-version", "", "optional current Kubernetes version to validate the upgrade path")
	cli.Should(kubernetesCmd.MarkFlagRequired("talos-version"))
	cli.Should(kubernetesCmd.MarkFlagRequired("kubernetes-version"))
	Cmd.AddCommand(kubernetesCmd)
}
