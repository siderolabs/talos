// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package k8s

import (
	"cmp"
	"context"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/hashicorp/go-multierror"
	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/siderolabs/gen/maps"
	"github.com/siderolabs/gen/optional"
	"github.com/siderolabs/gen/xslices"
	"github.com/siderolabs/go-kubernetes/kubernetes/compatibility"
	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	kubeletconfig "k8s.io/kubelet/config/v1beta1"

	v1alpha1runtime "github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/pkg/cgroup"
	"github.com/siderolabs/talos/pkg/argsbuilder"
	configcfg "github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/kubelet"
	"github.com/siderolabs/talos/pkg/machinery/labels"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

var kubeletSELinuxMounts = []specs.Mount{
	{Type: "bind", Destination: "/sys/fs/selinux", Source: "/sys/fs/selinux", Options: []string{"bind", "rw"}},
	{Type: "bind", Destination: "/usr/share/containers/selinux", Source: "/usr/share/containers/selinux", Options: []string{"bind", "ro"}},
}

// cpuReservationFlags are the kubelet flags the CPU partition policy of the boot overrides while it bounds kubepods.
var cpuReservationFlags = []string{"cpu-manager-policy", "reserved-cpus", "system-reserved-cgroup", "kube-reserved-cgroup"}

// KubeletSpecController renders manifests based on templates and config/secrets.
type KubeletSpecController struct {
	V1Alpha1Mode v1alpha1runtime.Mode

	// cpuPartitionWarning is the last CPU partition warning logged: reconciles repeat it until reboot.
	cpuPartitionWarning string
}

// Name implements controller.Controller interface.
func (ctrl *KubeletSpecController) Name() string {
	return "k8s.KubeletSpecController"
}

// Inputs implements controller.Controller interface.
//
//nolint:dupl
func (ctrl *KubeletSpecController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: k8s.NamespaceName,
			Type:      k8s.KubeletConfigType,
			ID:        optional.Some(k8s.KubeletID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: k8s.NamespaceName,
			Type:      k8s.NodenameType,
			ID:        optional.Some(k8s.NodenameID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: k8s.NamespaceName,
			Type:      k8s.NodeIPType,
			ID:        optional.Some(k8s.KubeletID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: runtimeres.NamespaceName,
			Type:      runtimeres.SecurityStateType,
			ID:        optional.Some(runtimeres.SecurityStateID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: runtimeres.NamespaceName,
			Type:      runtimeres.WorkloadMemorySpecType,
			ID:        optional.Some(runtimeres.WorkloadMemorySpecID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: runtimeres.NamespaceName,
			Type:      runtimeres.CPUPartitionStatusType,
			ID:        optional.Some(runtimeres.CPUPartitionStatusID),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *KubeletSpecController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: k8s.KubeletSpecType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo,cyclop
func (ctrl *KubeletSpecController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		cfg, err := safe.ReaderGetByID[*k8s.KubeletConfig](ctx, r, k8s.KubeletID)
		if err != nil {
			if state.IsNotFoundError(err) {
				continue
			}

			return fmt.Errorf("error getting config: %w", err)
		}

		cfgSpec := cfg.TypedSpec()

		kubeletVersion := compatibility.VersionFromImageRef(cfgSpec.Image)

		memory, ready, err := ctrl.kubeletMemory(ctx, r, cfgSpec)
		if err != nil {
			return err
		}

		if !ready {
			continue
		}

		nodename, err := safe.ReaderGetByID[*k8s.Nodename](ctx, r, k8s.NodenameID)
		if err != nil {
			if state.IsNotFoundError(err) {
				continue
			}

			return fmt.Errorf("error getting nodename: %w", err)
		}

		expectedNodename := nodename.TypedSpec().Nodename

		args := argsbuilder.Args{
			"config":            argsbuilder.Value{"/etc/kubernetes/kubelet.yaml"},
			"cert-dir":          argsbuilder.Value{constants.KubeletPKIDir},
			"hostname-override": argsbuilder.Value{expectedNodename},
		}

		if !cfgSpec.SkipNodeRegistration {
			args["bootstrap-kubeconfig"] = argsbuilder.Value{constants.KubeletBootstrapKubeconfig}
			args["kubeconfig"] = argsbuilder.Value{constants.KubeletKubeconfig}
		}

		if cfgSpec.CloudProviderExternal {
			// we still need to specify `--cloud-provider=external` for the kubelet
			// to get the node properly tainted so that it gets picked up by the external CCM
			args["cloud-provider"] = argsbuilder.Value{CloudProviderExternal}
		}

		if !kubeletVersion.SupportsKubeletConfigContainerRuntimeEndpoint() {
			args["container-runtime-endpoint"] = argsbuilder.Value{constants.CRIContainerdAddress}
		}

		extraArgs := make(argsbuilder.Args, len(cfgSpec.ExtraArgs))
		for k, v := range cfgSpec.ExtraArgs {
			extraArgs[k] = v.Values
		}

		// if the user supplied a hostname override, we do not manage it anymore
		if extraArgs.Contains("hostname-override") {
			expectedNodename = ""
		}

		// if the user supplied node-ip via extra args, no need to pick automatically
		if !extraArgs.Contains("node-ip") {
			nodeIP, nodeErr := safe.ReaderGetByID[*k8s.NodeIP](ctx, r, k8s.KubeletID)
			if nodeErr != nil {
				if state.IsNotFoundError(nodeErr) {
					continue
				}

				return fmt.Errorf("error getting node IPs: %w", nodeErr)
			}

			nodeIPsString := xslices.Map(nodeIP.TypedSpec().Addresses, netip.Addr.String)
			args["node-ip"] = argsbuilder.Value{strings.Join(nodeIPsString, ",")} // NOTE: flag has string type, cannot be multiple
		}

		if err = args.Merge(extraArgs, argsbuilder.WithMergePolicies(
			argsbuilder.MergePolicies{
				"bootstrap-kubeconfig":       argsbuilder.MergeDenied,
				"kubeconfig":                 argsbuilder.MergeDenied,
				"container-runtime":          argsbuilder.MergeDenied,
				"container-runtime-endpoint": argsbuilder.MergeDenied,
				"config":                     argsbuilder.MergeDenied,
				"cert-dir":                   argsbuilder.MergeDenied,
			},
		)); err != nil {
			return fmt.Errorf("error merging arguments: %w", err)
		}

		// these flags are present from v1.24
		if cfgSpec.CredentialProviderConfig != nil {
			args["image-credential-provider-bin-dir"] = argsbuilder.Value{constants.KubeletCredentialProviderBinDir}
			args["image-credential-provider-config"] = argsbuilder.Value{constants.KubeletCredentialProviderConfig}
		}

		cpuPartition, failure, err := runtimeres.ReadyCPUPartitionStatus(ctx, r)
		if err != nil {
			return err
		}

		if cpuPartition == nil {
			if failure != "" {
				ctrl.warnCPUPartition(logger, "waiting for the CPU partition policy of the boot", failure)
			}

			continue
		}

		reservedCPUs := cpuPartition.KubeletReservedCPUs

		if reservedCPUs != "" {
			// Machine configuration validation follows the policy as written, which takes effect at the
			// next boot: until then the policy of this boot overrides the settings which conflict with it.
			reservationArgs := maps.Map(cfgSpec.ExtraArgs, func(flag string, v k8s.ArgValues) (string, []string) { return flag, v.Values })

			if err = kubelet.ValidateCPUReservationConfiguration(cfgSpec.ExtraConfig, reservationArgs); err != nil {
				ctrl.warnCPUPartition(logger, "kubelet configuration conflicts with the CPU partition policy of the boot, overriding it until reboot", err.Error())
			}

			for flag, values := range args {
				name := strings.ReplaceAll(flag, "_", "-")

				switch {
				case name == "enforce-node-allocatable":
					// The flag overrides the configuration file, and enforcing a reservation needs its cgroup.
					if values = withoutReservationEnforcement(values); len(values) == 0 {
						delete(args, flag)
					} else {
						args[flag] = values
					}
				case slices.Contains(cpuReservationFlags, name):
					delete(args, flag)
				}
			}
		}

		kubeletConfig, err := NewKubeletConfiguration(cfgSpec, kubeletVersion, memory)
		if err != nil {
			return fmt.Errorf("error creating kubelet configuration: %w", err)
		}

		// Under the static policy the kubelet leaves the kubepods cpuset alone: under none it writes
		// every online CPU into it on each start.
		if reservedCPUs != "" {
			kubeletConfig.CPUManagerPolicy = kubelet.CPUManagerPolicyStatic
			kubeletConfig.ReservedSystemCPUs = reservedCPUs
			// The kubelet refuses reservedSystemCPUs with a reserved cgroup, and enforcing a reservation needs its cgroup.
			kubeletConfig.SystemReservedCgroup, kubeletConfig.KubeReservedCgroup = "", ""
			kubeletConfig.EnforceNodeAllocatable = slices.DeleteFunc(kubeletConfig.EnforceNodeAllocatable, isReservationEnforcement)
		}

		// If our platform is container, we cannot rely on the ability to change kernel parameters.
		// Therefore, we need to NOT attempt to enforce the kernel parameter checking done by the kubelet
		// when the `ProtectKernelDefaults` setting is enabled.
		if ctrl.V1Alpha1Mode == v1alpha1runtime.ModeContainer {
			kubeletConfig.ProtectKernelDefaults = false
		}

		extraMounts := cfgSpec.ExtraMounts

		if selinuxMounts, err := ctrl.selinuxMounts(ctx, r); err != nil {
			return err
		} else if selinuxMounts {
			extraMounts = append(slices.Clone(extraMounts), kubeletSELinuxMounts...)
		}

		unstructuredConfig, err := runtime.DefaultUnstructuredConverter.ToUnstructured(kubeletConfig)
		if err != nil {
			return fmt.Errorf("error converting to unstructured: %w", err)
		}

		if err = safe.WriterModify(
			ctx,
			r,
			k8s.NewKubeletSpec(k8s.NamespaceName, k8s.KubeletID),
			func(r *k8s.KubeletSpec) error {
				kubeletSpec := r.TypedSpec()

				kubeletSpec.Image = cfgSpec.Image
				kubeletSpec.ExtraMounts = extraMounts
				kubeletSpec.Args = args.Args()
				kubeletSpec.Config = unstructuredConfig
				kubeletSpec.ExpectedNodename = expectedNodename
				kubeletSpec.CredentialProviderConfig = cfgSpec.CredentialProviderConfig
				kubeletSpec.CredentialProviderFiles = cfgSpec.CredentialProviderFiles

				return nil
			},
		); err != nil {
			return fmt.Errorf("error modifying KubeletSpec resource: %w", err)
		}

		r.ResetRestartBackoff()
	}
}

// selinuxMounts reports whether the CRI labels pods with MCS categories, in which case the kubelet needs selinuxfs and the contexts file.
func (ctrl *KubeletSpecController) selinuxMounts(ctx context.Context, r controller.Reader) (bool, error) {
	securityState, err := safe.ReaderGetByID[*runtimeres.SecurityState](ctx, r, runtimeres.SecurityStateID)
	if err != nil {
		if state.IsNotFoundError(err) {
			return false, nil
		}

		return false, fmt.Errorf("error getting security state: %w", err)
	}

	return securityState.TypedSpec().SELinuxCategories, nil
}

// kubeletMemory resolves the kubelet memory policy; ready is false while a kubepods limit waits for the host memory.
//
// The configuration values come with KubeletConfig, so a configuration change renders once; WorkloadMemorySpec only
// contributes the settled host memory. In container mode the kubelet does not own the host cgroups, so the limit is
// not applied.
func (ctrl *KubeletSpecController) kubeletMemory(ctx context.Context, r controller.Reader, cfgSpec *k8s.KubeletConfigSpec) (KubeletMemory, bool, error) {
	memory := KubeletMemory{Reserved: cfgSpec.MemoryReserved, PageSize: os.Getpagesize()}

	kubepods := configcfg.MemoryLimit{Bytes: cfgSpec.KubepodsMemoryLimit, Percent: cfgSpec.KubepodsMemoryPercent}

	if kubepods.IsZero() || ctrl.V1Alpha1Mode.InContainer() {
		return memory, true, nil
	}

	workloadMemory, err := safe.ReaderGetByID[*runtimeres.WorkloadMemorySpec](ctx, r, runtimeres.WorkloadMemorySpecID)
	if err != nil {
		if state.IsNotFoundError(err) {
			return memory, false, nil
		}

		return memory, false, fmt.Errorf("error getting workload memory spec: %w", err)
	}

	memory.Capacity = workloadMemory.TypedSpec().MemoryCapacity
	memory.KubepodsLimit = kubepods.Resolve(memory.Capacity, memory.Reserved)

	return memory, true, nil
}

func prepareExtraConfig(extraConfig map[string]any) (*kubeletconfig.KubeletConfiguration, error) {
	// check for fields that can't be overridden via extraConfig
	var multiErr *multierror.Error

	for _, field := range kubelet.ProtectedConfigurationFields {
		if _, exists := extraConfig[field]; exists {
			multiErr = multierror.Append(multiErr, fmt.Errorf("field %q can't be overridden", field))
		}
	}

	if err := multiErr.ErrorOrNil(); err != nil {
		return nil, err
	}

	var config kubeletconfig.KubeletConfiguration

	// unmarshal extra config into the config structure
	// as unmarshalling zeroes the missing fields, we can't do that after setting the defaults
	if err := runtime.DefaultUnstructuredConverter.FromUnstructuredWithValidation(extraConfig, &config, true); err != nil {
		return nil, fmt.Errorf("error unmarshalling extra kubelet configuration: %w", err)
	}

	return &config, nil
}

// NewKubeletConfiguration builds kubelet configuration with defaults and overrides from extraConfig.
//
// With a kubepods limit the conflicting raw settings are rejected before the Talos defaults are applied.
//
//nolint:gocyclo,cyclop
func NewKubeletConfiguration(
	cfgSpec *k8s.KubeletConfigSpec, kubeletVersion compatibility.Version, memory KubeletMemory,
) (*kubeletconfig.KubeletConfiguration, error) {
	if memory.KubepodsLimit > 0 {
		extraArgs := maps.Map(cfgSpec.ExtraArgs, func(flag string, v k8s.ArgValues) (string, []string) { return flag, v.Values })

		if err := kubelet.ValidateMemoryLimitConfiguration(cfgSpec.ExtraConfig, extraArgs); err != nil {
			return nil, err
		}
	}

	config, err := prepareExtraConfig(cfgSpec.ExtraConfig)
	if err != nil {
		return nil, err
	}

	// required fields (always set)
	config.TypeMeta = metav1.TypeMeta{
		APIVersion: kubeletconfig.SchemeGroupVersion.String(),
		Kind:       "KubeletConfiguration",
	}

	if cfgSpec.DisableManifestsDirectory {
		config.StaticPodPath = ""
	} else {
		config.StaticPodPath = constants.ManifestsDirectory
	}

	config.StaticPodURL = cfgSpec.StaticPodListURL
	config.Port = constants.KubeletPort
	config.Authentication = kubeletconfig.KubeletAuthentication{
		X509: kubeletconfig.KubeletX509Authentication{
			ClientCAFile: constants.KubernetesCACert,
		},
		Webhook: kubeletconfig.KubeletWebhookAuthentication{
			Enabled: new(true),
		},
		Anonymous: kubeletconfig.KubeletAnonymousAuthentication{
			Enabled: new(false),
		},
	}
	config.Authorization = kubeletconfig.KubeletAuthorization{
		Mode: kubeletconfig.KubeletAuthorizationModeWebhook,
	}
	config.CgroupRoot = cgroup.Root()
	config.SystemCgroups = cgroup.Path(constants.CgroupSystem)
	config.KubeletCgroups = cgroup.Path(constants.CgroupKubelet)
	config.RotateCertificates = true
	config.ProtectKernelDefaults = true

	if kubeletVersion.SupportsKubeletConfigContainerRuntimeEndpoint() {
		config.ContainerRuntimeEndpoint = "unix://" + constants.CRIContainerdAddress
	}

	if cfgSpec.DefaultRuntimeSeccompEnabled {
		config.SeccompDefault = new(true)
	}

	if cfgSpec.EnableFSQuotaMonitoring {
		if _, overridden := config.FeatureGates["LocalStorageCapacityIsolationFSQuotaMonitoring"]; !overridden {
			if config.FeatureGates == nil {
				config.FeatureGates = map[string]bool{}
			}

			config.FeatureGates["LocalStorageCapacityIsolationFSQuotaMonitoring"] = true
		}
	}

	if cfgSpec.SkipNodeRegistration {
		config.Authentication.Webhook.Enabled = new(false)
		config.Authorization.Mode = kubeletconfig.KubeletAuthorizationModeAlwaysAllow
	} else if cfgSpec.ExtraArgs["register-with-taints"].Values == nil { // / don't clash with taints provided via extraArgs, it is deprecated on kubelet side
		// register with taint to prevent scheduling on control plane nodes race with NodeApplyController applying the initial taint
		// NodeApplyController will take ownership of the taint after the first successful apply
		for key, taint := range cfgSpec.RegisterWithTaints {
			value, effect := labels.ParseTaint(taint)

			if slices.IndexFunc(config.RegisterWithTaints, func(t corev1.Taint) bool {
				return t.Key == key
			}) == -1 { // don't add the taint if it's already in the config
				config.RegisterWithTaints = append(
					config.RegisterWithTaints,
					corev1.Taint{
						Key:    key,
						Effect: corev1.TaintEffect(effect),
						Value:  value,
					},
				)
			}
		}

		// sort the taints to establish stable order
		slices.SortFunc(config.RegisterWithTaints, func(a, b corev1.Taint) int {
			return cmp.Compare(a.Key, b.Key)
		})
	}

	// fields which can be overridden
	if config.Address == "" {
		config.Address = "0.0.0.0"
	}

	if config.OOMScoreAdj == nil {
		config.OOMScoreAdj = new(int32(constants.KubeletOOMScoreAdj))
	}

	if config.ClusterDomain == "" {
		config.ClusterDomain = cfgSpec.ClusterDomain
	}

	if len(config.ClusterDNS) == 0 {
		config.ClusterDNS = cfgSpec.ClusterDNS
	}

	if config.SerializeImagePulls == nil {
		config.SerializeImagePulls = new(false)
	}

	if config.FailSwapOn == nil {
		config.FailSwapOn = new(false)
	}

	// kubelet requires low < high, so only default both if neither is overridden
	if config.ImageGCHighThresholdPercent == nil && config.ImageGCLowThresholdPercent == nil {
		config.ImageGCHighThresholdPercent = new(int32(constants.KubeletImageGCHighThresholdPercent))
		config.ImageGCLowThresholdPercent = new(int32(constants.KubeletImageGCLowThresholdPercent))
	}

	if len(config.SystemReserved) == 0 {
		config.SystemReserved = map[string]string{
			"cpu":               constants.KubeletSystemReservedCPU,
			"pid":               constants.KubeletSystemReservedPid,
			"ephemeral-storage": constants.KubeletSystemReservedEphemeralStorage,
		}
	}

	// systemReserved.memory set in extraConfig is only accepted without a kubepods limit; it then overrides reserved.memory.
	switch _, userMemory := config.SystemReserved["memory"]; {
	case memory.KubepodsLimit > 0:
		reservation, err := kubepodsMemoryReservation(config, memory)
		if err != nil {
			return nil, err
		}

		config.SystemReserved["memory"] = strconv.FormatUint(reservation, 10)
	case !userMemory:
		config.SystemReserved["memory"] = strconv.FormatUint(memory.Reserved, 10)
	}

	if config.Logging.Format == "" {
		config.Logging.Format = "json"
	}

	extraConfig := cfgSpec.ExtraConfig

	if _, overridden := extraConfig["shutdownGracePeriod"]; !overridden && config.ShutdownGracePeriod.Duration == 0 {
		config.ShutdownGracePeriod = metav1.Duration{Duration: constants.KubeletShutdownGracePeriod}
	}

	if _, overridden := extraConfig["shutdownGracePeriodCriticalPods"]; !overridden && config.ShutdownGracePeriodCriticalPods.Duration == 0 {
		config.ShutdownGracePeriodCriticalPods = metav1.Duration{Duration: constants.KubeletShutdownGracePeriodCriticalPods}
	}

	// the setting has no effect since Kubernetes 1.38, but it still applies to the older kubelets Talos supports
	if config.StreamingConnectionIdleTimeout.Duration == 0 { //nolint:staticcheck
		config.StreamingConnectionIdleTimeout = metav1.Duration{Duration: 5 * time.Minute} //nolint:staticcheck
	}

	if config.TLSMinVersion == "" {
		config.TLSMinVersion = "VersionTLS13"
	}

	config.ResolverConfig = new(constants.PodResolvConfPath)

	return config, nil
}

// warnCPUPartition logs a CPU partition warning once: it holds until reboot.
func (ctrl *KubeletSpecController) warnCPUPartition(logger *zap.Logger, msg, warning string) {
	if warning == ctrl.cpuPartitionWarning {
		return
	}

	ctrl.cpuPartitionWarning = warning

	logger.Warn(msg, zap.String("error", warning))
}

func isReservationEnforcement(enforced string) bool {
	switch strings.TrimSpace(enforced) {
	case "system-reserved", "system-reserved-compressible", "kube-reserved", "kube-reserved-compressible":
		return true
	default:
		return false
	}
}

// withoutReservationEnforcement drops the reserved cgroup enforcement from enforce-node-allocatable values.
func withoutReservationEnforcement(values argsbuilder.Value) argsbuilder.Value {
	var kept argsbuilder.Value

	for _, value := range values {
		if enforced := slices.DeleteFunc(strings.Split(value, ","), isReservationEnforcement); len(enforced) > 0 {
			kept = append(kept, strings.Join(enforced, ","))
		}
	}

	return kept
}
