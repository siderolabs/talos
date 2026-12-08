// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package talos

import (
	"context"
	"fmt"
	"time"

	"github.com/siderolabs/crypto/x509"
	"github.com/spf13/cobra"

	"github.com/siderolabs/talos/cmd/talosctl/pkg/talos/helpers"
	"github.com/siderolabs/talos/cmd/talosctl/pkg/talos/safeout"
	"github.com/siderolabs/talos/pkg/cluster"
	"github.com/siderolabs/talos/pkg/machinery/client"
	clientconfig "github.com/siderolabs/talos/pkg/machinery/client/config"
	"github.com/siderolabs/talos/pkg/machinery/config"
	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
	"github.com/siderolabs/talos/pkg/machinery/config/generate/secrets"
	"github.com/siderolabs/talos/pkg/rotate/pki/etcd"
	"github.com/siderolabs/talos/pkg/rotate/pki/kubernetes"
	"github.com/siderolabs/talos/pkg/rotate/pki/talos"
)

var rotateCACmdFlags struct {
	clusterState     clusterNodes
	forceEndpoint    string
	output           string
	withExamples     bool
	withDocs         bool
	dryRun           bool
	rotateTalos      bool
	rotateKubernetes bool
	withPQC          bool
	// talosPQC is set from withPQC only if the flag was specified.
	talosPQC   *bool
	rotateEtcd bool
}

const rotateCAWithPQCFlagName = "with-pqc"

// rotateCACmd represents the rotate-ca command.
var rotateCACmd = &cobra.Command{
	Use:   "rotate-ca",
	Short: "Rotate cluster CAs (Talos API, Kubernetes API and etcd).",
	Long: `The command can rotate Talos and Kubernetes root CAs (for the API), and the etcd CA.
By default Talos and Kubernetes CAs are rotated, but you can choose which CAs to rotate.
The command starts by generating new CAs, and gracefully applying it to the cluster.
The new Talos CA keeps the key type of the current one (e.g. a post-quantum ML-DSA CA stays ML-DSA),
except for an Ed25519 Talos CA, which is replaced with an ECDSA P-384 one.
Use --with-pqc to rotate the Talos CA to a post-quantum ML-DSA one (requires Talos 1.15+ on every node),
or --with-pqc=false to rotate a post-quantum Talos CA back to an ECDSA P-384 one.

For Kubernetes, the command only rotates the API server issuing CA, and other Kubernetes
PKI can be rotated by applying machine config changes to the controlplane nodes.

The etcd CA rotation should be enabled explicitly with the '--etcd' flag, and it requires
the etcd CA to be configured with the EtcdCAConfig machine configuration document.
While the etcd CA is rotated, etcd and kube-apiserver are restarted twice on each
control plane node (one node at a time).`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		err := rotateCACmdFlags.clusterState.InitNodeInfos()
		if err != nil {
			return err
		}

		if cmd.Flags().Changed(rotateCAWithPQCFlagName) {
			rotateCACmdFlags.talosPQC = &rotateCACmdFlags.withPQC
		}

		ctx := cmd.Context()

		clientFactory, err := NewClientFactory(ctx, &rotateCACmdFlags)
		if err != nil {
			return err
		}

		defer clientFactory.Close() //nolint:errcheck

		ctx, c, _, err := clientFactory.BuildClientEnforceSingleNode(ctx, "rotate-ca")
		if err != nil {
			return err
		}

		return rotateCA(ctx, c)
	},
}

//nolint:gocyclo
func rotateCA(ctx context.Context, c *client.Client) error {
	commentsFlags := encoder.CommentsDisabled
	if rotateCACmdFlags.withDocs {
		commentsFlags |= encoder.CommentsDocs
	}

	if rotateCACmdFlags.withExamples {
		commentsFlags |= encoder.CommentsExamples
	}

	encoderOpt := encoder.WithComments(commentsFlags)

	clusterInfo, err := buildClusterInfo(ctx, c, rotateCACmdFlags.clusterState)
	if err != nil {
		return err
	}

	if rotateCACmdFlags.rotateTalos {
		var newTalosconfig *clientconfig.Config

		newTalosconfig, err = rotateTalosCA(ctx, c, encoderOpt, clusterInfo)
		if err != nil {
			return fmt.Errorf("error rotating Talos CA: %w", err)
		}

		if !rotateCACmdFlags.dryRun { // in dry-run mode we skip this step
			// re-create client with new Talos PKI
			c, err = client.New(ctx, client.WithConfig(newTalosconfig))
			if err != nil {
				return fmt.Errorf("failed to create new client with rotated Talos CA: %w", err)
			}
		}
	}

	if rotateCACmdFlags.rotateKubernetes {
		if err = rotateKubernetesCA(ctx, c, encoderOpt, clusterInfo); err != nil {
			return fmt.Errorf("error rotating Kubernetes CA: %w", err)
		}
	}

	if rotateCACmdFlags.rotateEtcd {
		if err = rotateEtcdCA(ctx, c, encoderOpt, clusterInfo); err != nil {
			return fmt.Errorf("error rotating etcd CA: %w", err)
		}
	}

	return nil
}

func rotateTalosCA(ctx context.Context, oldClient *client.Client, encoderOpt encoder.Option, clusterInfo cluster.Info) (*clientconfig.Config, error) {
	oldTalosconfig, err := clientconfig.Open(GlobalArgs.Talosconfig)
	if err != nil {
		return nil, fmt.Errorf("failed to open config file %q: %w", GlobalArgs.Talosconfig, err)
	}

	configContext := oldTalosconfig.Context

	if GlobalArgs.CmdContext != "" {
		configContext = GlobalArgs.CmdContext
	}

	options := talos.Options{
		DryRun: rotateCACmdFlags.dryRun,

		CurrentClient: oldClient,
		ClusterInfo:   clusterInfo,

		ContextName: configContext,
		Endpoints:   oldClient.GetEndpoints(),

		// NewTalosCA is not set, so the new CA is generated with the same key type as the current one (Ed25519 is replaced with ECDSA P-384), unless --with-pqc is specified
		PQC: rotateCACmdFlags.talosPQC,

		EncoderOption: encoderOpt,

		Printf: func(format string, args ...any) { safeout.Printf(format, args...) },
	}

	newTalosconfig, err := talos.Rotate(ctx, options)
	if err != nil {
		return nil, err
	}

	if rotateCACmdFlags.dryRun {
		safeout.Println("> Dry-run mode enabled, no changes were made to the cluster, re-run with `--dry-run=false` to apply the changes.")

		return nil, nil
	}

	safeout.Printf("> Writing new talosconfig to %q\n", rotateCACmdFlags.output)

	return newTalosconfig, newTalosconfig.Save(rotateCACmdFlags.output)
}

func rotateKubernetesCA(ctx context.Context, c *client.Client, encoderOpt encoder.Option, clusterInfo cluster.Info) error {
	newCA, err := secrets.NewKubernetesCA(time.Now(), config.TalosVersionCurrent)
	if err != nil {
		return fmt.Errorf("error generating new Kubernetes CA: %w", err)
	}

	options := kubernetes.Options{
		DryRun: rotateCACmdFlags.dryRun,

		TalosClient: c,
		ClusterInfo: clusterInfo,

		KubernetesEndpoint: rotateCACmdFlags.forceEndpoint,

		NewKubernetesCA: x509.NewCertificateAndKeyFromCertificateAuthority(newCA),

		EncoderOption: encoderOpt,

		Printf: func(format string, args ...any) { safeout.Printf(format, args...) },
	}

	if err = kubernetes.Rotate(ctx, options); err != nil {
		return err
	}

	if rotateCACmdFlags.dryRun {
		safeout.Println("> Dry-run mode enabled, no changes were made to the cluster, re-run with `--dry-run=false` to apply the changes.")

		return nil
	}

	safeout.Printf("> Kubernetes CA rotation done, new 'kubeconfig' can be fetched with `talosctl kubeconfig`.\n")

	return nil
}

func rotateEtcdCA(ctx context.Context, c *client.Client, encoderOpt encoder.Option, clusterInfo cluster.Info) error {
	newCA, err := secrets.NewEtcdCA(time.Now(), config.TalosVersionCurrent)
	if err != nil {
		return fmt.Errorf("error generating new etcd CA: %w", err)
	}

	options := etcd.Options{
		DryRun: rotateCACmdFlags.dryRun,

		TalosClient: c,
		ClusterInfo: clusterInfo,

		KubernetesEndpoint: rotateCACmdFlags.forceEndpoint,

		NewEtcdCA: x509.NewCertificateAndKeyFromCertificateAuthority(newCA),

		EncoderOption: encoderOpt,

		Printf: func(format string, args ...any) { safeout.Printf(format, args...) },
	}

	if err = etcd.Rotate(ctx, options); err != nil {
		return err
	}

	if rotateCACmdFlags.dryRun {
		safeout.Println("> Dry-run mode enabled, no changes were made to the cluster, re-run with `--dry-run=false` to apply the changes.")

		return nil
	}

	safeout.Printf("> etcd CA rotation done.\n")

	return nil
}

func init() {
	addCommand(rotateCACmd)
	rotateCACmd.Flags().StringVar(&rotateCACmdFlags.clusterState.InitNode, "init-node", "", "specify IPs of init node")
	rotateCACmd.Flags().StringSliceVar(&rotateCACmdFlags.clusterState.ControlPlaneNodes, "control-plane-nodes", nil, "specify IPs of control plane nodes")
	rotateCACmd.Flags().StringSliceVar(&rotateCACmdFlags.clusterState.WorkerNodes, "worker-nodes", nil, "specify IPs of worker nodes")
	helpers.KubernetesEndpointVar(rotateCACmd.Flags(), &rotateCACmdFlags.forceEndpoint, "k8s-endpoint", "", "use endpoint instead of kubeconfig default")
	rotateCACmd.Flags().BoolVarP(&rotateCACmdFlags.withExamples, "with-examples", "", true, "patch all machine configs with the commented examples")
	rotateCACmd.Flags().BoolVarP(&rotateCACmdFlags.withDocs, "with-docs", "", true, "patch all machine configs adding the documentation for each field")
	rotateCACmd.Flags().StringVarP(&rotateCACmdFlags.output, "output", "o", "talosconfig", "path to the output new `talosconfig`")
	rotateCACmd.Flags().BoolVarP(&rotateCACmdFlags.dryRun, "dry-run", "", true, "dry-run mode (no changes to the cluster)")
	rotateCACmd.Flags().BoolVarP(&rotateCACmdFlags.rotateTalos, "talos", "", true, "rotate Talos API CA")
	rotateCACmd.Flags().BoolVarP(&rotateCACmdFlags.rotateKubernetes, "kubernetes", "", true, "rotate Kubernetes API CA")
	rotateCACmd.Flags().BoolVar(&rotateCACmdFlags.withPQC, rotateCAWithPQCFlagName, false,
		"rotate the Talos API CA to a post-quantum (ML-DSA) one, or with --with-pqc=false rotate a post-quantum CA back to ECDSA P-384 (by default the key type is kept, Ed25519 is replaced with P-384)")
	rotateCACmd.Flags().BoolVarP(&rotateCACmdFlags.rotateEtcd, "etcd", "", false, "rotate etcd CA")
}
