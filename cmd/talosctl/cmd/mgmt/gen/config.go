// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package gen

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hashicorp/go-multierror"
	"github.com/siderolabs/gen/xslices"
	sideronet "github.com/siderolabs/net"
	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v4"

	"github.com/siderolabs/talos/cmd/talosctl/pkg/mgmt/helpers"
	"github.com/siderolabs/talos/pkg/images"
	"github.com/siderolabs/talos/pkg/machinery/config"
	"github.com/siderolabs/talos/pkg/machinery/config/bundle"
	"github.com/siderolabs/talos/pkg/machinery/config/configpatcher"
	"github.com/siderolabs/talos/pkg/machinery/config/encoder"
	"github.com/siderolabs/talos/pkg/machinery/config/generate"
	"github.com/siderolabs/talos/pkg/machinery/config/generate/secrets"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/fileutils"
)

const (
	controlPlaneOutputType = "controlplane"
	workerOutputType       = "worker"
	talosconfigOutputType  = "talosconfig"

	stdoutOutput = "-"

	yamlExt = ".yaml"
)

var allOutputTypes = []string{
	controlPlaneOutputType,
	workerOutputType,
	talosconfigOutputType,
}

type configOutputPaths struct {
	controlPlane, worker, talosconfig string
}

var genConfigCmdFlags struct {
	additionalSANs    []string
	configVersion     string
	dnsDomain         string
	kubernetesVersion string
	talosVersion      string
	installDisk       string
	installImage      string

	// outputDir is a hidden flag kept for backwards compatibility
	outputDir string

	output                  string
	outputTypes             []string
	configPatch             []string
	configPatchControlPlane []string
	configPatchWorker       []string
	registryMirrors         []string
	withExamples            bool
	withDocs                bool
	withClusterDiscovery    bool
	withKubeSpan            bool
	withSecrets             string
	withPQC                 bool
	components              componentFlags

	// skipK8sEtcd is a deprecated flag kept for backwards compatibility, replaced by --with-kubernetes=false
	skipK8sEtcd bool
}

// NewConfigCmd builds the config generation subcommand with the given name.
func NewConfigCmd(name string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   fmt.Sprintf("%s <cluster name> [<cluster endpoint>]", name),
		Short: "Generates a set of configuration files for Talos cluster",
		Long: `By default, the generated configuration runs Kubernetes and etcd, and the cluster
endpoint is required: it is the URL for the Kubernetes API. If you decide to use
a control plane node, common in a single node control plane setup, use port 6443 as
this is the port that the API server binds to on every control plane node. For an HA
setup, usually involving a load balancer, use the IP and port of the load balancer.

With --with-kubernetes=false, the generated configuration runs Talos without Kubernetes
and etcd, e.g. for containers or virtual machines only. The cluster endpoint is not used.`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if genConfigCmdFlags.configVersion != "v1alpha1" {
				return fmt.Errorf("unknown config version: %q", genConfigCmdFlags.configVersion)
			}

			return writeConfig(cmd, args)
		},
	}

	addConfigFlags(cmd)

	return cmd
}

func fixControlPlaneEndpoint(u *url.URL) *url.URL {
	// handle the case when the hostname/IP is given without the port, it parses as URL Path
	if u.Scheme == "" && u.Host == "" && u.Path != "" {
		u.Host = u.Path
		u.Path = ""
	}

	u.Scheme = "https"

	if u.Port() == "" {
		u.Host = fmt.Sprintf("%s:%d", u.Host, constants.DefaultControlPlanePort)
	}

	return u
}

// GenerateConfigBundle generates the Talos config bundle
//
// GenerateConfigBundle is useful for integration with external tooling options.
func GenerateConfigBundle(genOptions []generate.Option,
	clusterName string,
	endpoint string,
	kubernetesVersion string,
	configPatch []string,
	configPatchControlPlane []string,
	configPatchWorker []string,
) (*bundle.Bundle, error) {
	configBundleOpts := []bundle.Option{
		bundle.WithInputOptions(
			&bundle.InputOptions{
				ClusterName: clusterName,
				Endpoint:    endpoint,
				KubeVersion: strings.TrimPrefix(kubernetesVersion, "v"),
				GenOptions:  genOptions,
			},
		),
	}

	addConfigPatch := func(configPatches []string, configOpt func([]configpatcher.Patch) bundle.Option) error {
		patches, err := configpatcher.LoadPatches(configPatches)
		if err != nil {
			return fmt.Errorf("error parsing config JSON patch: %w", err)
		}

		configBundleOpts = append(configBundleOpts, configOpt(patches))

		return nil
	}
	if err := addConfigPatch(configPatch, bundle.WithPatch); err != nil {
		return nil, err
	}

	if err := addConfigPatch(configPatchControlPlane, bundle.WithPatchControlPlane); err != nil {
		return nil, err
	}

	if err := addConfigPatch(configPatchWorker, bundle.WithPatchWorker); err != nil {
		return nil, err
	}

	configBundle, err := bundle.NewBundle(configBundleOpts...)
	if err != nil {
		return nil, fmt.Errorf("failed to generate config bundle: %w", err)
	}

	return configBundle, nil
}

//nolint:gocyclo,cyclop
func writeConfig(cmd *cobra.Command, args []string) error {
	var (
		versionContract *config.VersionContract
		err             error
	)

	if genConfigCmdFlags.talosVersion != "" {
		versionContract, err = config.ParseContractFromVersion(genConfigCmdFlags.talosVersion)
		if err != nil {
			return fmt.Errorf("invalid talos-version: %w", err)
		}
	}

	if genConfigCmdFlags.skipK8sEtcd {
		fmt.Fprintf(os.Stderr, "warning: --skip-k8s-etcd is deprecated, use --%s=false instead\n", withKubernetesFlagName)

		genConfigCmdFlags.components.withKubernetes = false
	}

	versionContract, err = genConfigCmdFlags.components.resolve(cmd.Flags(), versionContract)
	if err != nil {
		return err
	}

	clusterName, endpoint, err := clusterNameAndEndpoint(args)
	if err != nil {
		return err
	}

	if err = genConfigCmdFlags.components.kubernetesOnlyFlags(cmd.Flags(), "kubernetes-version", "dns-domain"); err != nil {
		return err
	}

	if err = validateFlags(); err != nil {
		return err
	}

	paths, err := outputPaths()
	if err != nil {
		return err
	}

	var genOptions []generate.Option //nolint:prealloc

	for _, registryMirror := range genConfigCmdFlags.registryMirrors {
		left, right, ok := strings.Cut(registryMirror, "=")
		if !ok {
			return fmt.Errorf("invalid registry mirror spec: %q", registryMirror)
		}

		genOptions = append(genOptions, generate.WithRegistryMirror(left, right))
	}

	genOptions = append(genOptions, generate.WithVersionContract(versionContract))

	// Add KubeSpan configuration based on version
	if genConfigCmdFlags.withKubeSpan {
		genOptions = append(
			genOptions,
			generate.WithKubeSpanEnabled(genConfigCmdFlags.withKubeSpan),
		)
	}

	if genConfigCmdFlags.withSecrets != "" {
		var secretsBundle *secrets.Bundle

		secretsBundle, err = secrets.LoadBundle(genConfigCmdFlags.withSecrets)
		if err != nil {
			return fmt.Errorf("failed to load secrets bundle: %w", err)
		}

		if err = checkSecretsBundleComponents(secretsBundle); err != nil {
			return err
		}

		if err = secretsBundle.Validate(versionContract); err != nil {
			return fmt.Errorf("failed to validate secrets bundle: %w", err)
		}

		genOptions = append(genOptions, generate.WithSecretsBundle(secretsBundle))
	}

	if genConfigCmdFlags.withPQC {
		genOptions = append(genOptions, generate.WithSecretsBundleOptions(secrets.WithPQC(secrets.PQCSupportedPKIs()...)))
	}

	genOptions = append(
		genOptions,
		generate.WithInstallDisk(genConfigCmdFlags.installDisk),
		generate.WithInstallImage(genConfigCmdFlags.installImage),
		generate.WithAdditionalSubjectAltNames(genConfigCmdFlags.additionalSANs),
		generate.WithDNSDomain(genConfigCmdFlags.dnsDomain),
		generate.WithClusterDiscovery(genConfigCmdFlags.withClusterDiscovery),
	)

	commentsFlags := encoder.CommentsDisabled
	if genConfigCmdFlags.withDocs {
		commentsFlags |= encoder.CommentsDocs
	}

	if genConfigCmdFlags.withExamples {
		commentsFlags |= encoder.CommentsExamples
	}

	configBundle, err := GenerateConfigBundle(
		genOptions,
		clusterName,
		endpoint,
		genConfigCmdFlags.kubernetesVersion,
		genConfigCmdFlags.configPatch,
		genConfigCmdFlags.configPatchControlPlane,
		genConfigCmdFlags.configPatchWorker,
	)
	if err != nil {
		return err
	}

	return writeConfigBundle(configBundle, paths, commentsFlags)
}

// clusterNameAndEndpoint checks the positional arguments: the cluster endpoint is required with Kubernetes, and unused without it.
func clusterNameAndEndpoint(args []string) (clusterName, endpoint string, err error) {
	clusterName = args[0]

	if !genConfigCmdFlags.components.withKubernetes {
		// the deprecated --skip-k8s-etcd flag required the endpoint, so it is accepted and ignored with it
		if len(args) > 1 && !genConfigCmdFlags.skipK8sEtcd {
			return "", "", fmt.Errorf("the cluster endpoint is the Kubernetes API endpoint, it can't be used with --%s=false", withKubernetesFlagName)
		}

		return clusterName, "", nil
	}

	if len(args) < 2 {
		return "", "", fmt.Errorf("the cluster endpoint is required to generate Kubernetes configuration, or pass --%s=false to run Talos without Kubernetes", withKubernetesFlagName)
	}

	endpoint = args[1]

	if err = validateClusterEndpoint(endpoint); err != nil {
		return "", "", err
	}

	return clusterName, endpoint, nil
}

// checkSecretsBundleComponents explains which flag to use when the secrets bundle lacks the PKI of an enabled component.
func checkSecretsBundleComponents(secretsBundle *secrets.Bundle) error {
	if secretsBundle.Certs == nil {
		// reported by the bundle validation
		return nil
	}

	if genConfigCmdFlags.components.withKubernetes && secretsBundle.Certs.K8s == nil {
		return fmt.Errorf("secrets bundle has no Kubernetes PKI: pass --%s=false, or generate the bundle with Kubernetes enabled", withKubernetesFlagName)
	}

	if genConfigCmdFlags.components.withEtcd && secretsBundle.Certs.Etcd == nil {
		return fmt.Errorf("secrets bundle has no etcd PKI: pass --%s=false, or generate the bundle with etcd enabled", withEtcdFlagName)
	}

	return nil
}

func validateFlags() error {
	if len(genConfigCmdFlags.outputTypes) == 0 {
		return errors.New("at least one output type must be specified")
	}

	if len(genConfigCmdFlags.outputTypes) > 1 && genConfigCmdFlags.output == stdoutOutput {
		return errors.New("can't use multiple output types with stdout")
	}

	if genConfigCmdFlags.outputDir != "" && genConfigCmdFlags.output != "" {
		return errors.New("can't use both output-dir and output")
	}

	if genConfigCmdFlags.outputDir != "" {
		genConfigCmdFlags.output = genConfigCmdFlags.outputDir
	}

	var err error

	for _, outputType := range genConfigCmdFlags.outputTypes {
		if !slices.ContainsFunc(allOutputTypes, func(t string) bool {
			return t == outputType
		}) {
			err = multierror.Append(err, fmt.Errorf("invalid output type: %q", outputType))
		}
	}

	return err
}

func writeConfigBundle(configBundle *bundle.Bundle, outputPaths configOutputPaths, commentsFlags encoder.CommentsFlags) error {
	outputTypesSet := xslices.ToSet(genConfigCmdFlags.outputTypes)

	if _, ok := outputTypesSet[controlPlaneOutputType]; ok {
		data, err := configBundle.Serialize(commentsFlags, machine.TypeControlPlane)
		if err != nil {
			return err
		}

		if err = writeToDestination(data, outputPaths.controlPlane); err != nil {
			return err
		}
	}

	if _, ok := outputTypesSet[workerOutputType]; ok {
		data, err := configBundle.Serialize(commentsFlags, machine.TypeWorker)
		if err != nil {
			return err
		}

		if err = writeToDestination(data, outputPaths.worker); err != nil {
			return err
		}
	}

	if _, ok := outputTypesSet[talosconfigOutputType]; ok {
		data, err := yaml.Marshal(configBundle.TalosConfig())
		if err != nil {
			return fmt.Errorf("failed to marshal config: %+v", err)
		}

		if err = writeToDestination(data, outputPaths.talosconfig); err != nil {
			return err
		}
	}

	return nil
}

func writeToDestination(data []byte, destination string) error {
	if destination == stdoutOutput {
		_, err := os.Stdout.Write(data)

		return err
	}

	if err := validateFileExists(destination); err != nil {
		return err
	}

	parentDir := filepath.Dir(destination)

	// Create dir path, ignoring "already exists" messages
	if err := os.MkdirAll(parentDir, fileutils.SecretDirMode); err != nil {
		return fmt.Errorf("failed to create output dir: %w", err)
	}

	err := fileutils.WriteSecret(destination, data)

	fmt.Fprintf(os.Stderr, "Created %s\n", destination)

	return err
}

func outputPaths() (configOutputPaths, error) {
	// output to stdout
	if genConfigCmdFlags.output == stdoutOutput {
		return configOutputPaths{controlPlane: stdoutOutput, worker: stdoutOutput, talosconfig: stdoutOutput}, nil
	}

	// output is not specified - use current working directory as the default
	if genConfigCmdFlags.output == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return configOutputPaths{}, err
		}

		controlPlane := filepath.Join(cwd, machine.TypeControlPlane.String()+yamlExt)
		worker := filepath.Join(cwd, machine.TypeWorker.String()+yamlExt)
		talosconfig := filepath.Join(cwd, "talosconfig")

		return configOutputPaths{controlPlane: controlPlane, worker: worker, talosconfig: talosconfig}, nil
	}

	// output is specified

	// if a single output type is specified, treat --output as a file path and not a directory
	// except when the deprecated flag of --output-dir is specified - it is always treated as a directory
	if len(genConfigCmdFlags.outputTypes) == 1 && genConfigCmdFlags.outputDir == "" { // specified output is a file
		return configOutputPaths{
			controlPlane: genConfigCmdFlags.output,
			worker:       genConfigCmdFlags.output,
			talosconfig:  genConfigCmdFlags.output,
		}, nil
	}

	// treat --output as a directory
	controlPlane := filepath.Join(genConfigCmdFlags.output, machine.TypeControlPlane.String()+yamlExt)
	worker := filepath.Join(genConfigCmdFlags.output, machine.TypeWorker.String()+yamlExt)
	talosconfig := filepath.Join(genConfigCmdFlags.output, "talosconfig")

	return configOutputPaths{controlPlane: controlPlane, worker: worker, talosconfig: talosconfig}, nil
}

func validateClusterEndpoint(endpoint string) error {
	// Validate url input to ensure it has https:// scheme before we attempt to gen
	u, err := url.Parse(endpoint)
	if err != nil {
		if !strings.Contains(endpoint, "/") {
			// not a URL, could be just host:port
			u = &url.URL{
				Host: endpoint,
			}
		} else {
			return fmt.Errorf("failed to parse the cluster endpoint URL: %w", err)
		}
	}

	if u.Scheme == "" {
		if u.Port() == "" {
			return fmt.Errorf("no scheme and port specified for the cluster endpoint URL\ntry: %q", fixControlPlaneEndpoint(u))
		}

		return fmt.Errorf("no scheme specified for the cluster endpoint URL\ntry: %q", fixControlPlaneEndpoint(u))
	}

	if u.Scheme != "https" {
		return fmt.Errorf("the control plane endpoint URL should have scheme https://\ntry: %q", fixControlPlaneEndpoint(u))
	}

	if err = sideronet.ValidateEndpointURI(endpoint); err != nil {
		return fmt.Errorf("error validating the cluster endpoint URL: %w", err)
	}

	return nil
}

func addConfigFlags(genConfigCmd *cobra.Command) {
	genConfigCmd.Flags().StringVar(&genConfigCmdFlags.installDisk, "install-disk", "/dev/sda", "the disk to install to")
	genConfigCmd.Flags().StringVar(&genConfigCmdFlags.installImage, "install-image", helpers.DefaultImage(images.InstallerImageRepository("metal")), "the image used to perform an installation")
	genConfigCmd.Flags().StringSliceVar(&genConfigCmdFlags.additionalSANs, "additional-sans", []string{}, "additional Subject-Alt-Names for the APIServer certificate")
	genConfigCmd.Flags().StringVar(&genConfigCmdFlags.dnsDomain, "dns-domain", "cluster.local", "the dns domain to use for cluster")
	genConfigCmd.Flags().StringVar(&genConfigCmdFlags.configVersion, "version", "v1alpha1", "the desired machine config version to generate")
	genConfigCmd.Flags().StringVar(&genConfigCmdFlags.talosVersion, "talos-version", "", "the desired Talos version to generate config for (backwards compatibility, e.g. v0.8)")
	genConfigCmd.Flags().StringVar(&genConfigCmdFlags.kubernetesVersion, "kubernetes-version", constants.DefaultKubernetesVersion, "desired kubernetes version to run")
	genConfigCmd.Flags().StringArrayVar(&genConfigCmdFlags.configPatch, "config-patch", nil, "patch generated machineconfigs (applied to all node types), use @file to read a patch from file")
	genConfigCmd.Flags().StringArrayVar(&genConfigCmdFlags.configPatchControlPlane, "config-patch-control-plane", nil, "patch generated machineconfigs (applied to 'init' and 'controlplane' types)")
	genConfigCmd.Flags().StringArrayVar(&genConfigCmdFlags.configPatchWorker, "config-patch-worker", nil, "patch generated machineconfigs (applied to 'worker' type)")
	genConfigCmd.Flags().StringSliceVar(&genConfigCmdFlags.registryMirrors, "registry-mirror", []string{}, "list of registry mirrors to use in format: <registry host>=<mirror URL>")
	genConfigCmd.Flags().BoolVarP(&genConfigCmdFlags.withExamples, "with-examples", "", true, "renders all machine configs with the commented examples")
	genConfigCmd.Flags().BoolVarP(&genConfigCmdFlags.withDocs, "with-docs", "", true, "renders all machine configs adding the documentation for each field")
	genConfigCmd.Flags().BoolVarP(&genConfigCmdFlags.withClusterDiscovery, "with-cluster-discovery", "", true, "enable cluster discovery feature")
	genConfigCmd.Flags().BoolVarP(&genConfigCmdFlags.withKubeSpan, "with-kubespan", "", false, "enable KubeSpan feature")
	genConfigCmd.Flags().StringVar(&genConfigCmdFlags.withSecrets, "with-secrets", "", "use a secrets file generated using 'gen secrets'")
	genConfigCmd.Flags().BoolVar(&genConfigCmdFlags.withPQC, withPQCFlagName, false, withPQCFlagUsage)
	genConfigCmd.MarkFlagsMutuallyExclusive("with-secrets", withPQCFlagName)

	genConfigCmd.Flags().StringSliceVarP(&genConfigCmdFlags.outputTypes, "output-types", "t", allOutputTypes, fmt.Sprintf("types of outputs to be generated. valid types are: %q", allOutputTypes))
	genConfigCmd.Flags().StringVarP(&genConfigCmdFlags.output, "output", "o", "",
		`destination to output generated files. when multiple output types are specified, it must be a directory. for a single output type, it must either be a file path, or "-" for stdout`)
	genConfigCmd.Flags().StringVar(&genConfigCmdFlags.outputDir, "output-dir", "", "destination to output generated files") // kept for backwards compatibility
	genConfigCmd.Flags().MarkHidden("output-dir")                                                                           //nolint:errcheck

	genConfigCmdFlags.components.addFlags(genConfigCmd.Flags(), "configuration")

	genConfigCmd.Flags().BoolVar(&genConfigCmdFlags.skipK8sEtcd, "skip-k8s-etcd", false, "skip generating etcd & Kubernetes configuration (experimental)")
	// not MarkDeprecated: cobra prints the deprecation notice to stdout, which breaks "--output -"
	genConfigCmd.Flags().MarkHidden("skip-k8s-etcd") //nolint:errcheck
	genConfigCmd.MarkFlagsMutuallyExclusive("skip-k8s-etcd", withKubernetesFlagName)
	genConfigCmd.MarkFlagsMutuallyExclusive("skip-k8s-etcd", withEtcdFlagName)
}

func init() {
	Cmd.AddCommand(NewConfigCmd("config"))
}
