// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"
	"fmt"
	"time"

	"github.com/siderolabs/go-kubernetes/kubernetes/ssa"
	"github.com/siderolabs/go-kubernetes/kubernetes/upgrade"
	"github.com/spf13/cobra"

	"github.com/siderolabs/talos/cmd/talosctl/pkg/talos/helpers"
	"github.com/siderolabs/talos/pkg/cluster"
	k8s "github.com/siderolabs/talos/pkg/cluster/kubernetes"
	"github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

// upgradeK8sCmd represents the upgrade-k8s command.
var upgradeK8sCmd = &cobra.Command{
	Use:   "upgrade-k8s",
	Short: "Upgrade Kubernetes control plane in the Talos cluster.",
	Long: `Upgrade Kubernetes control plane components between specified versions.

For repository flags such as --apiserver-image, Talos adds the
target version tag and keeps an existing digest if the repository and
tag match.

Use an image reference flag to specify an exact image with a tag matching --to,
for example --apiserver-image-ref registry.example.com/kube-apiserver:v1.35.0@sha256:<digest>.
Omit the digest from the reference to remove an existing pin.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()

		// An explicit reference replaces the default repository for this component.
		opts := upgradeOptions

		for _, image := range upgradeImageFlags(&opts) {
			if cmd.Flags().Changed(image.name + "-ref") {
				*image.repository = ""
			}
		}

		clientFactory, err := NewClientFactory(ctx, &upgradeK8sCmdFlags)
		if err != nil {
			return err
		}

		defer clientFactory.Close() //nolint:errcheck

		if err := helpers.ClientVersionCheck(ctx, clientFactory); err != nil {
			return err
		}

		ctx, c, _, err := clientFactory.BuildClientEnforceSingleNode(ctx, "upgrade-k8s")
		if err != nil {
			return err
		}

		return upgradeKubernetes(ctx, c, opts)
	},
}

var upgradeOptions k8s.UpgradeOptions

type upgradeImageFlag struct {
	name            string
	repository, ref *string
	defaultRepo     string
}

func upgradeImageFlags(opts *k8s.UpgradeOptions) []upgradeImageFlag {
	return []upgradeImageFlag{
		{"kubelet-image", &opts.KubeletImage, &opts.KubeletImageRef, constants.KubeletImage},
		{"apiserver-image", &opts.APIServerImage, &opts.APIServerImageRef, constants.KubernetesAPIServerImage},
		{"controller-manager-image", &opts.ControllerManagerImage, &opts.ControllerManagerImageRef, constants.KubernetesControllerManagerImage},
		{"scheduler-image", &opts.SchedulerImage, &opts.SchedulerImageRef, constants.KubernetesSchedulerImage},
		{"proxy-image", &opts.ProxyImage, &opts.ProxyImageRef, constants.KubeProxyImage},
	}
}

var upgradeK8sCmdFlags struct {
	FromVersion string
	ToVersion   string

	withExamples    bool
	withDocs        bool
	inventoryPolicy string
}

func init() {
	upgradeK8sCmd.Flags().StringVar(&upgradeK8sCmdFlags.FromVersion, "from", "", "the Kubernetes control plane version to upgrade from")
	upgradeK8sCmd.Flags().StringVar(&upgradeK8sCmdFlags.ToVersion, "to", constants.DefaultKubernetesVersion, "the Kubernetes control plane version to upgrade to")
	upgradeK8sCmd.Flags().StringVar(&upgradeOptions.ControlPlaneEndpoint, "endpoint", "", "the cluster control plane endpoint")
	upgradeK8sCmd.Flags().BoolVarP(&upgradeK8sCmdFlags.withExamples, "with-examples", "", true, "patch all machine configs with the commented examples")
	upgradeK8sCmd.Flags().BoolVarP(&upgradeK8sCmdFlags.withDocs, "with-docs", "", true, "patch all machine configs adding the documentation for each field")
	upgradeK8sCmd.Flags().BoolVar(&upgradeOptions.PrePullImages, "pre-pull-images", true, "pre-pull images before upgrade")
	upgradeK8sCmd.Flags().BoolVar(&upgradeOptions.UpgradeKubelet, "upgrade-kubelet", true, "upgrade kubelet service")
	upgradeK8sCmd.Flags().BoolVar(&upgradeOptions.DryRun, "dry-run", false, "skip the actual upgrade and show the upgrade plan instead")

	for _, image := range upgradeImageFlags(&upgradeOptions) {
		help := "exact image reference tagged with the target version, optionally with a digest"
		if image.name == "kubelet-image" {
			help += " (applies to all nodes, overriding per-node -fat and -slim variants)"
		}

		upgradeK8sCmd.Flags().StringVar(image.repository, image.name, image.defaultRepo, "image repository without a tag or digest")
		upgradeK8sCmd.Flags().StringVar(image.ref, image.name+"-ref", "", help)
		upgradeK8sCmd.MarkFlagsMutuallyExclusive(image.name, image.name+"-ref")
	}

	// manifest sync related options
	upgradeK8sCmd.Flags().BoolVar(&upgradeOptions.ForceManifests, "manifests-force", false, "whether to recreate objects that contain immutable field changes")
	upgradeK8sCmd.Flags().BoolVar(&upgradeOptions.NoPrune, "manifests-no-prune", false, "whether pruning of previously applied objects should happen after apply")
	upgradeK8sCmd.Flags().StringVar(&upgradeK8sCmdFlags.inventoryPolicy, "manifests-inventory-policy", "AdoptIfNoInventory",
		"kubernetes SSA inventory policy (one of 'MustMatch', 'AdoptIfNoInventory' or 'AdoptAll')")
	upgradeK8sCmd.Flags().DurationVar(&upgradeOptions.ReconcileTimeout, "manifests-reconcile-timeout", 5*time.Minute,
		"how long to wait for resources to be fully reconciled (set to zero to disable waiting)")

	addCommand(upgradeK8sCmd)
}

func upgradeKubernetes(ctx context.Context, c *client.Client, upgradeOptions k8s.UpgradeOptions) error {
	clientProvider := &cluster.ConfigClientProvider{
		DefaultClient: c,
	}
	defer clientProvider.Close() //nolint:errcheck

	state := struct {
		cluster.ClientProvider
		cluster.K8sProvider
	}{
		ClientProvider: clientProvider,
		K8sProvider: &cluster.KubernetesClient{
			ClientProvider: clientProvider,
			ForceEndpoint:  upgradeOptions.ControlPlaneEndpoint,
		},
	}

	var err error

	if upgradeK8sCmdFlags.FromVersion == "" {
		upgradeK8sCmdFlags.FromVersion, err = k8s.DetectLowestVersion(ctx, &state, upgradeOptions)
		if err != nil {
			return fmt.Errorf("error detecting the lowest Kubernetes version %w", err)
		}

		upgradeOptions.Log("automatically detected the lowest Kubernetes version %s", upgradeK8sCmdFlags.FromVersion)
	}

	upgradeOptions.Path, err = upgrade.NewPath(upgradeK8sCmdFlags.FromVersion, upgradeK8sCmdFlags.ToVersion)
	if err != nil {
		return fmt.Errorf("error creating upgrade path %w", err)
	}

	commentsFlags := encoder.CommentsDisabled
	if upgradeK8sCmdFlags.withDocs {
		commentsFlags |= encoder.CommentsDocs
	}

	if upgradeK8sCmdFlags.withExamples {
		commentsFlags |= encoder.CommentsExamples
	}

	policy, err := ssa.ParseInventoryPolicy(upgradeK8sCmdFlags.inventoryPolicy)
	if err != nil {
		return err
	}

	upgradeOptions.InventoryPolicy = policy
	upgradeOptions.EncoderOpt = encoder.WithComments(commentsFlags)

	if upgradeOptions.ReconcileTimeout == 0 {
		upgradeOptions.SkipManifestWait = true
	}

	return k8s.Upgrade(ctx, &state, upgradeOptions)
}
