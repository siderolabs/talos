// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package v1alpha2

import (
	"context"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	osruntime "github.com/cosi-project/runtime/pkg/controller/runtime"
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/xslices"
	"github.com/siderolabs/go-procfs/procfs"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/block"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/cluster"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/config"
	containerctrls "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/containers"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/cri"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/etcd"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/files"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/hardware"
	hypervisorctrls "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/hypervisor"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/k8s"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/kubeaccess"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/kubespan"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/network"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/perf"
	runtimecontrollers "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/runtime"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/secrets"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/security"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/siderolink"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/storage"
	timecontrollers "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/time"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/v1alpha1"
	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	runtimelogging "github.com/siderolabs/talos/internal/app/machined/pkg/runtime/logging"
	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime/v1alpha2/internal/extconfigroot"
	"github.com/siderolabs/talos/internal/app/machined/pkg/system"
	"github.com/siderolabs/talos/internal/pkg/ctrltrace"
	"github.com/siderolabs/talos/internal/pkg/libvirt"
	"github.com/siderolabs/talos/internal/pkg/lvm"
	"github.com/siderolabs/talos/internal/pkg/md"
	mountv3 "github.com/siderolabs/talos/internal/pkg/mount/v3"
	"github.com/siderolabs/talos/internal/pkg/selinux"
	"github.com/siderolabs/talos/internal/pkg/selinux/selabel"
	"github.com/siderolabs/talos/pkg/logging"
	talosconfig "github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	configresource "github.com/siderolabs/talos/pkg/machinery/resources/config"
	"github.com/siderolabs/talos/pkg/xfs"
	"github.com/siderolabs/talos/pkg/xfs/fsopen"
)

// Controller implements runtime.V1alpha2Controller.
type Controller struct {
	controllerRuntime *osruntime.Runtime

	loggingManager  runtime.LoggingManager
	consoleLogLevel zap.AtomicLevel
	logger          *zap.Logger

	v1alpha1Runtime runtime.Runtime
	reboot          func(ctx context.Context) error
}

// NewController creates Controller.
func NewController(v1alpha1Runtime runtime.Runtime, reboot func(ctx context.Context) error) (*Controller, error) {
	ctrl := &Controller{
		consoleLogLevel: zap.NewAtomicLevel(),
		loggingManager:  v1alpha1Runtime.Logging(),
		v1alpha1Runtime: v1alpha1Runtime,
		reboot:          reboot,
	}

	var err error

	ctrl.logger, err = ctrl.MakeLogger("controller-runtime")
	if err != nil {
		return nil, err
	}

	ctrl.controllerRuntime, err = osruntime.NewRuntime(v1alpha1Runtime.State().V1Alpha2().Resources(), ctrl.logger)

	return ctrl, err
}

// Run the controller runtime.
//
//nolint:gocyclo
func (ctrl *Controller) Run(ctx context.Context, drainer *runtime.Drainer) error {
	// adjust the log level based on machine configuration
	go ctrl.watchMachineConfig(ctx)

	dnsCacheLogger, err := ctrl.MakeLogger("dns-resolve-cache")
	if err != nil {
		return err
	}

	etcFSOpts := []fsopen.Option{
		fsopen.WithStringParameter("mode", "0755"),
		fsopen.WithStringParameter("size", "8M"),
	}

	// make the tmpfs selinux context match the /etc label
	if selinux.IsEnabled() {
		etcFSOpts = append(etcFSOpts, fsopen.WithStringParameter("context", selabel.Etc()))
	}

	networkEtcPoint, err := mountv3.NewManager(
		mountv3.WithDetached(),
		mountv3.WithFsopen(
			"tmpfs",
			fsopen.WithStringParameter("mode", "0755"),
			fsopen.WithStringParameter("size", "4M"),
		),
	).Mount()
	if err != nil {
		return fmt.Errorf("failed to open network etc root: %w", err)
	}

	networkEtcRoot := networkEtcPoint.Root()
	defer networkEtcRoot.Close() //nolint:errcheck

	networkBindMountTarget := constants.SystemResolvedPath

	// /etc is a writable overlay (upper = a managed tmpfs labeled via etcFSOpts, lower = the
	// static rootfs /etc) bind-mounted read-only at /etc. etcRoot is the detached writable overlay
	// mount that controllers write managed files through; the read-only bind keeps /etc read-only
	// at the path level.
	etcRoot, etcOverlayUnmount, err := setupEtcOverlay(
		etcRootPath,
		ctrl.v1alpha1Runtime.State().Platform().Mode().InContainer(),
		etcFSOpts,
		ctrl.logger,
	)
	if err != nil {
		return fmt.Errorf("failed to set up /etc overlay: %w", err)
	}

	defer etcOverlayUnmount() //nolint:errcheck

	if ctrl.v1alpha1Runtime.State().Platform().Mode() != runtime.ModeContainer {
		udevUnmount, err := setupUdevWritablePaths(constants.UdevDir, ctrl.logger)
		if err != nil {
			return fmt.Errorf("failed to set up udev writable paths: %w", err)
		}

		defer udevUnmount() //nolint:errcheck
	}

	var extensionServiceConfigRoot xfs.Root

	if ctrl.v1alpha1Runtime.State().Platform().Mode() != runtime.ModeContainer {
		var extensionServiceConfigUnmount func() error

		extensionServiceConfigRoot, extensionServiceConfigUnmount, err = extconfigroot.Setup(constants.ExtensionServiceUserConfigPath, ctrl.logger)
		if err != nil {
			return fmt.Errorf("failed to set up extension service config root: %w", err)
		}

		defer extensionServiceConfigUnmount() //nolint:errcheck
	}

	lvmProvisioner, err := lvm.New()
	if err != nil {
		return fmt.Errorf("failed to initialize LVM: %w", err)
	}

	mdProvisioner, err := md.New()
	if err != nil {
		return fmt.Errorf("failed to initialize MD: %w", err)
	}

	virtClient := libvirt.New()

	// native multipath is decided once for the lifetime of the machine: the disks which are going to
	// be paths of a multipath device must never be put to use, from the very first probe
	nativeMultipath := ctrl.v1alpha1Runtime.State().Platform().Mode() != runtime.ModeContainer &&
		block.NativeMultipathEnabled(procfs.ProcCmdline())

	for _, c := range []controller.Controller{
		&block.DevicesController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&block.DiscoveredVolumesStatusController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&block.DiscoveryController{
			NativeMultipath: nativeMultipath,
		},
		&block.DisksController{
			NativeMultipath: nativeMultipath,
		},
		&block.MountController{},
		&block.MultipathController{
			Enabled: nativeMultipath,
		},
		&block.MountRequestController{},
		&block.MountStatusController{},
		&block.SMARTStatusController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&block.SwapStatusController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&block.SymlinksController{},
		&block.SystemDiskController{},
		&block.UserDiskConfigController{},
		&block.VolumeConfigController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
			MetaProvider: ctrl.v1alpha1Runtime.State().Machine(),
		},
		&block.VolumeManagerController{},
		&block.VolumeTrimController{},
		&block.VolumeTrimScheduleController{},
		&block.ZswapConfigController{},
		&block.ZswapStatusController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&storage.LVMActivationController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
			LVM:          lvmProvisioner,
		},
		&storage.LVMLogicalVolumeReconcileController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
			LVM:          lvmProvisioner,
		},
		&storage.StoragePoolSpecController{},
		&storage.StoragePoolController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&storage.StoragePoolVolumeController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&storage.LVMLogicalVolumeSpecController{},
		&storage.LVMPhysicalVolumeSpecController{},
		&storage.LVMRefreshTriggerController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&storage.LVMScanController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
			LVM:          lvmProvisioner,
		},
		&storage.LVMVolumeGroupReconcileController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
			LVM:          lvmProvisioner,
		},
		&storage.LVMVolumeGroupSpecController{},
		&storage.MDArraySpecController{},
		&storage.MDMonitorController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
			MD:           mdProvisioner,
		},
		&storage.MDArrayReconcileController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
			State:        ctrl.v1alpha1Runtime.State().V1Alpha2().Resources(),
			MD:           mdProvisioner,
		},
		&storage.MDLastResortController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
			MD:           mdProvisioner,
		},
		&block.FSScrubScheduleController{},
		&block.FSScrubController{
			Runtime: ctrl.v1alpha1Runtime,
		},
		&cluster.AffiliateMergeController{},
		cluster.NewConfigController(),
		&cluster.DiscoveryServiceController{},
		&cluster.EndpointController{},
		cluster.NewInfoController(),
		&cluster.KubernetesPullController{},
		&cluster.KubernetesPushController{},
		&cluster.LocalAffiliateController{},
		&cluster.MemberController{},
		&cluster.NodeIdentityController{},
		&config.AcquireController{
			PlatformConfiguration: &platformConfigurator{
				platform: ctrl.v1alpha1Runtime.State().Platform(),
				state:    ctrl.v1alpha1Runtime.State().V1Alpha2().Resources(),
			},
			PlatformEvent: &platformEventer{
				platform: ctrl.v1alpha1Runtime.State().Platform(),
			},
			Mode:           ctrl.v1alpha1Runtime.State().Platform().Mode(),
			CmdlineGetter:  procfs.ProcCmdline,
			ConfigSetter:   ctrl.v1alpha1Runtime,
			EventPublisher: ctrl.v1alpha1Runtime.Events(),
			ValidationMode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
			ResourceState:  ctrl.v1alpha1Runtime.State().V1Alpha2().Resources(),
		},
		&config.MachineTypeController{},
		&config.PersistenceController{},
		&cri.ImageCacheConfigController{
			V1Alpha1ServiceManager: system.Services(ctrl.v1alpha1Runtime),
		},
		&cri.RuntimeSpecConfigController{},
		&containerctrls.ConfigController{},
		&containerctrls.ImageController{
			State: ctrl.v1alpha1Runtime.State().V1Alpha2().Resources(),
		},
		&containerctrls.MountController{},
		&containerctrls.InstanceController{},
		&containerctrls.RuntimeController{
			Runtime: ctrl.v1alpha1Runtime,
		},
		&containerctrls.HealthController{},
		&containerctrls.StatusController{},
		&hypervisorctrls.ContentLibraryController{},
		&hypervisorctrls.VirtualMachineSpecController{},
		&hypervisorctrls.VirtualMachineProfileSpecController{},
		&hypervisorctrls.CloudInitSpecController{},
		&hypervisorctrls.CloudInitISOController{},
		&hypervisorctrls.VirtualMachineDiskController{},
		&hypervisorctrls.VirtualMachineDomainSpecController{},
		&hypervisorctrls.VirtualMachineDomainStatusController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
			Open:         virtClient.DomainConnector().OpenPersistent,
			OpenBounded:  virtClient.DomainConnector().Open,
			Watch:        virtClient.DomainConnector().Watch,
		},
		&hypervisorctrls.VirtualMachineStatusController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&hypervisorctrls.VirtualMachineController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
			Open:         virtClient.DomainConnector().OpenLifecycle,
		},
		&cri.CustomizationConfigController{},
		cri.NewImageGCController("containerd", constants.SystemContainerdNamespace, nil),
		cri.NewImageGCController("cri", constants.SystemContainerdNamespace, cri.KubernetesRefsToRetain),
		cri.NewImageGCController("cri", constants.TalosContainersContainerdNamespace, cri.TalosContainersRefsToRetain),
		&cri.RegistriesConfigController{},
		&cri.ServiceController{
			V1Alpha1Services: system.Services(ctrl.v1alpha1Runtime),
		},
		&cri.SeccompProfileController{},
		&cri.SeccompProfileFileController{
			V1Alpha1Mode:             ctrl.v1alpha1Runtime.State().Platform().Mode(),
			SeccompProfilesDirectory: constants.SeccompProfilesDirectory,
		},
		&etcd.AdvertisedPeerController{},
		&etcd.BootstrapLoggerController{},
		&etcd.ClientSpecController{},
		etcd.NewConfigController(),
		&etcd.PKIController{},
		&etcd.SpecController{},
		&etcd.MemberController{},
		&etcd.MembershipController{},
		&etcd.MembershipSpecController{},
		&etcd.ServiceController{
			V1Alpha1Services: system.Services(ctrl.v1alpha1Runtime),
		},
		&files.CRIBaseRuntimeSpecController{},
		&files.CRIConfigController{
			EtcRoot: etcRoot,
		},
		&files.EtcFileConfigController{},
		&files.InlineDataVolumeController{},
		&files.IQNController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&files.NQNController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&files.UdevRulesController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&hardware.BMCDevicesController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&hardware.CPUInfoController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&hardware.NUMATopologyController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&hardware.CPUScalingConfigController{},
		&hardware.CPUScalingController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&hardware.PCIDevicesController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&hardware.PCIDriverRebindConfigController{},
		&hardware.PCIDriverRebindController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&hardware.PCRStatusController{},
		&hardware.SystemInfoController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&k8s.AddressFilterController{},
		k8s.NewControlPlaneAPIServerController(),
		k8s.NewControlPlaneAPIServerFinalController(),
		k8s.NewControlPlaneAdmissionControlController(),
		k8s.NewControlPlaneAuditPolicyController(),
		k8s.NewControlPlaneAuthenticationController(),
		k8s.NewControlPlaneAuthorizationController(),
		k8s.NewControlPlaneBootstrapManifestsController(),
		k8s.NewControlPlaneControllerManagerController(),
		k8s.NewControlPlaneControllerManagerFinalController(),
		k8s.NewControlPlaneExtraManifestsController(),
		k8s.NewControlPlaneSchedulerFinalController(),
		k8s.NewControlPlaneSchedulerController(),
		&k8s.ControlPlaneStaticPodController{},
		&k8s.EndpointController{},
		&k8s.EtcdEncryptionConfigController{},
		&k8s.ExtraManifestController{},
		k8s.NewKubeletConfigController(),
		&k8s.KubeletKubeconfigController{},
		&k8s.KubeletServiceController{
			V1Alpha1Services: system.Services(ctrl.v1alpha1Runtime),
		},
		&k8s.KubeletSpecController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&k8s.KubeletStaticPodController{},
		k8s.NewKubeletStatusController(),
		k8s.NewKubePrismEndpointsController(),
		k8s.NewKubePrismConfigController(),
		&k8s.KubePrismController{},
		&k8s.ManifestApplyController{},
		&k8s.ManifestController{},
		k8s.NewNodeIPConfigController(),
		&k8s.NodeIPController{},
		&k8s.NodeAnnotationSpecController{},
		&k8s.NodeApplyController{},
		&k8s.NodeCordonedSpecController{},
		&k8s.NodeLabelSpecController{},
		&k8s.NodeStatusController{},
		&k8s.NodeTaintSpecController{},
		&k8s.NodenameController{},
		&k8s.RenderConfigsStaticPodController{},
		&k8s.RenderSecretsStaticPodController{},
		&k8s.StaticEndpointController{},
		&k8s.StaticPodConfigController{},
		&k8s.StaticPodServerController{},
		kubeaccess.NewConfigController(),
		&kubeaccess.CRDController{},
		&kubeaccess.EndpointController{},
		kubespan.NewConfigController(),
		&kubespan.EndpointController{},
		&kubespan.IdentityController{},
		&kubespan.ManagerController{},
		&kubespan.PeerSpecController{},
		&network.AddressConfigController{
			Cmdline:      procfs.ProcCmdline(),
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&network.AddressEventController{
			V1Alpha1Events: ctrl.v1alpha1Runtime.Events(),
		},
		network.NewAddressMergeController(),
		&network.AddressSpecController{},
		&network.AddressStatusController{},
		&network.DeviceConfigController{},
		&network.DNSResolveCacheController{
			State:  ctrl.v1alpha1Runtime.State().V1Alpha2().Resources(),
			Logger: dnsCacheLogger,
		},
		&network.DNSUpstreamController{},
		&network.EtcFileController{
			EtcRoot:         networkEtcRoot,
			BindMountTarget: networkBindMountTarget,
			V1Alpha1Mode:    ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&network.EthernetConfigController{},
		network.NewEthernetMergeController(),
		&network.EthernetSpecController{},
		&network.EthernetStatusController{},
		&network.HardwareAddrController{},
		&network.HostDNSConfigController{},
		&network.StaticHostController{},
		&network.HostnameConfigController{
			Cmdline: procfs.ProcCmdline(),
		},
		network.NewHostnameMergeController(),
		&network.HostnameSpecController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&network.LinkAliasConfigController{},
		&network.LinkAliasSpecController{},
		&network.LinkConfigController{
			Cmdline: procfs.ProcCmdline(),
		},
		network.NewLinkMergeController(),
		&network.LinkSpecController{},
		&network.LinkStatusController{},
		&network.NfTablesChainConfigController{},
		&network.NfTablesChainController{},
		&network.NodeAddressController{},
		&network.NodeAddressSortAlgorithmController{},
		&network.OperatorConfigController{
			Cmdline:      procfs.ProcCmdline(),
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		network.NewOperatorMergeController(),
		&network.OperatorSpecController{
			V1alpha1Platform: ctrl.v1alpha1Runtime.State().Platform(),
			State:            ctrl.v1alpha1Runtime.State().V1Alpha2().Resources(),
		},
		&network.OperatorVIPConfigController{
			Cmdline: procfs.ProcCmdline(),
		},
		&network.PlatformConfigApplyController{
			V1alpha1Platform: ctrl.v1alpha1Runtime.State().Platform(),
		},
		&network.PlatformConfigController{
			V1alpha1Platform: ctrl.v1alpha1Runtime.State().Platform(),
			PlatformState:    ctrl.v1alpha1Runtime.State().V1Alpha2().Resources(),
		},
		&network.PlatformConfigLoadController{},
		&network.PlatformConfigStoreController{},
		&network.ProbeController{},
		&network.ProbeConfigController{},
		network.NewProbeMergeController(),
		&network.ResolverConfigController{
			Cmdline: procfs.ProcCmdline(),
		},
		network.NewResolverMergeController(),
		&network.ResolverSpecController{},
		&network.RouteConfigController{
			Cmdline: procfs.ProcCmdline(),
		},
		network.NewRouteMergeController(),
		&network.RouteSpecController{},
		&network.RouteStatusController{},
		&network.BGPInstanceConfigController{},
		&network.BGPController{},
		&network.RouterAdvertisementController{},
		&network.RoutingRuleConfigController{},
		network.NewRoutingRuleMergeController(),
		&network.RoutingRuleSpecController{},
		&network.RoutingRuleStatusController{},
		&network.StatusController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&network.TimeServerConfigController{
			Cmdline: procfs.ProcCmdline(),
		},
		network.NewTimeServerMergeController(),
		&network.TimeServerSpecController{},
		&perf.StatsController{},
		&runtimecontrollers.APIServiceConfigController{
			Cmdline:      procfs.ProcCmdline(),
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.BootedEntryController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.BootIDController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.BootPartitionStatusController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.CPUPartitionConfigController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.CPUPartitionController{},
		&runtimecontrollers.DevicesStatusController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.DiagnosticsController{},
		&runtimecontrollers.DiagnosticsLoggerController{},
		&runtimecontrollers.DropUpgradeFallbackController{
			MetaProvider: ctrl.v1alpha1Runtime.State().Machine(),
		},
		&runtimecontrollers.EnvironmentController{},
		runtimecontrollers.NewUnattendedInstallController(ctrl.v1alpha1Runtime),
		runtimecontrollers.NewRebootController(ctrl.v1alpha1Runtime, ctrl.reboot),
		&runtimecontrollers.ExtensionServiceConfigController{},
		&runtimecontrollers.ExtensionServiceConfigFilesController{
			V1Alpha1Mode:         ctrl.v1alpha1Runtime.State().Platform().Mode(),
			ExtensionsConfigRoot: extensionServiceConfigRoot,
		},
		&runtimecontrollers.EventsSinkConfigController{
			Cmdline:      procfs.ProcCmdline(),
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.EventsSinkController{
			V1Alpha1Events: ctrl.v1alpha1Runtime.Events(),
			Drainer:        drainer,
		},
		&runtimecontrollers.ExtensionServiceController{
			V1Alpha1Services: system.Services(ctrl.v1alpha1Runtime),
			ConfigPath:       constants.ExtensionServiceConfigPath,
		},
		&runtimecontrollers.ExtensionStatusController{},
		&runtimecontrollers.ImageFactorySchematicController{},
		&runtimecontrollers.KernelCmdlineController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.KernelModuleConfigController{},
		&runtimecontrollers.KernelModuleSpecController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.KernelParamConfigController{},
		&runtimecontrollers.KernelParamDefaultsController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.KernelParamSpecController{},
		&runtimecontrollers.KmsgLogConfigController{
			Cmdline: procfs.ProcCmdline(),
		},
		&runtimecontrollers.KmsgLogDeliveryController{
			Drainer: drainer,
		},
		&runtimecontrollers.KmsgLogStorageController{
			V1Alpha1Logging: ctrl.v1alpha1Runtime.Logging(),
			V1Alpha1Mode:    ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.LogPersistenceController{
			V1Alpha1Logging: ctrl.v1alpha1Runtime.Logging(),
		},
		&runtimecontrollers.KernelModuleStatusController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.MaintenanceConfigController{},
		&runtimecontrollers.MaintenanceServiceInformController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.MachineStatusController{
			V1Alpha1Events: ctrl.v1alpha1Runtime.Events(),
		},
		&runtimecontrollers.MachineStatusPublisherController{
			V1Alpha1Events: ctrl.v1alpha1Runtime.Events(),
		},
		&runtimecontrollers.MountStatusController{},
		&runtimecontrollers.SBOMItemController{},
		&runtimecontrollers.SecurityStateController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.UniqueMachineTokenController{},
		&runtimecontrollers.VersionController{},
		&runtimecontrollers.WatchdogTimerConfigController{},
		&runtimecontrollers.WatchdogTimerController{},
		&runtimecontrollers.WorkloadResourceConfigController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.WorkloadMemoryController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.WorkloadPidsController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
			Roots: []runtimecontrollers.WorkloadPidsRoot{
				{Cgroup: constants.CgroupTalosContainersRoot, ReservedPids: constants.CgroupTalosContainersReservedPids},
				{Cgroup: constants.CgroupVirtualMachines, ReservedPids: constants.CgroupVirtualMachinesReservedPids},
				{Cgroup: constants.CgroupExtensions, ReservedPids: constants.CgroupExtensionsReservedPids},
			},
		},
		&runtimecontrollers.OOMController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&runtimecontrollers.UdevServiceController{
			V1Alpha1Mode:     ctrl.v1alpha1Runtime.State().Platform().Mode(),
			V1Alpha1Services: system.Services(ctrl.v1alpha1Runtime),
		},
		&secrets.APICertSANsController{},
		&secrets.APIController{},
		&secrets.EncryptionSaltController{},
		&secrets.EtcdController{},
		secrets.NewKubeletController(),
		&secrets.KubernetesCertSANsController{},
		&secrets.KubernetesDynamicCertsController{},
		&secrets.KubernetesController{},
		&secrets.MaintenanceCertSANsController{},
		&secrets.MaintenanceRootController{},
		secrets.NewRootEtcdController(),
		secrets.NewRootKubernetesController(),
		secrets.NewRootOSController(),
		&secrets.TrustedRootsController{},
		&secrets.TrustdController{},
		&security.ImageVerificationConfigController{},
		&security.TUFTrustedRootController{},
		&siderolink.ConfigController{
			Cmdline:      procfs.ProcCmdline(),
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&siderolink.ManagerController{},
		&siderolink.StatusController{},
		&siderolink.UserspaceWireguardController{
			RelayRetryTimeout: 10 * time.Second,
		},
		&timecontrollers.AdjtimeStatusController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&timecontrollers.SyncController{
			V1Alpha1Mode: ctrl.v1alpha1Runtime.State().Platform().Mode(),
		},
		&v1alpha1.ServiceController{
			V1Alpha1Events: ctrl.v1alpha1Runtime.Events(),
		},
	} {
		if err := ctrl.controllerRuntime.RegisterController(ctrltrace.WrapController(c)); err != nil {
			return err
		}
	}

	for _, c := range []controller.QController{
		&files.EtcFileController{
			EtcRoot: etcRoot,
		},
	} {
		if err := ctrl.controllerRuntime.RegisterQController(c); err != nil {
			return err
		}
	}

	if ctrltrace.Enabled() {
		graph, err := ctrl.controllerRuntime.GetDependencyGraph()
		if err != nil {
			return err
		}

		ctrltrace.EmitGraph(graph)
	}

	return ctrl.controllerRuntime.Run(ctx)
}

// DependencyGraph returns controller-resources dependencies.
func (ctrl *Controller) DependencyGraph() (*controller.DependencyGraph, error) {
	return ctrl.controllerRuntime.GetDependencyGraph()
}

type loggingDestination struct {
	Format    string
	Endpoint  *url.URL
	ExtraTags map[string]string
}

func (a *loggingDestination) Equal(b *loggingDestination) bool {
	if a.Format != b.Format {
		return false
	}

	if a.Endpoint.String() != b.Endpoint.String() {
		return false
	}

	if len(a.ExtraTags) != len(b.ExtraTags) {
		return false
	}

	for k, v := range a.ExtraTags {
		if vv, ok := b.ExtraTags[k]; !ok || vv != v {
			return false
		}
	}

	return true
}

func (ctrl *Controller) watchMachineConfig(ctx context.Context) {
	watchCh := make(chan state.Event)

	if err := ctrl.v1alpha1Runtime.State().V1Alpha2().Resources().Watch(
		ctx,
		resource.NewMetadata(configresource.NamespaceName, configresource.MachineConfigType, configresource.ActiveID, resource.VersionUndefined),
		watchCh,
	); err != nil {
		ctrl.logger.Warn("error watching machine configuration", zap.Error(err))

		return
	}

	var loggingDestinations []loggingDestination

	for {
		var cfg talosconfig.Config

		select {
		case event := <-watchCh:
			if event.Type != state.Created && event.Type != state.Updated {
				continue
			}

			cfg = event.Resource.(*configresource.MachineConfig).Config()

		case <-ctx.Done():
			return
		}

		ctrl.updateConsoleLoggingConfig(cfg.Debug())

		if cfg.Machine() == nil {
			ctrl.updateLoggingConfig(ctx, nil, &loggingDestinations)
		} else {
			ctrl.updateLoggingConfig(ctx, cfg.Machine().Logging().Destinations(), &loggingDestinations)
		}
	}
}

func (ctrl *Controller) updateConsoleLoggingConfig(debug bool) {
	newLogLevel := zapcore.InfoLevel
	if debug {
		newLogLevel = zapcore.DebugLevel
	}

	if newLogLevel != ctrl.consoleLogLevel.Level() {
		ctrl.logger.Info("setting console log level", zap.Stringer("level", newLogLevel))
		ctrl.consoleLogLevel.SetLevel(newLogLevel)
	}
}

func (ctrl *Controller) updateLoggingConfig(ctx context.Context, dests []talosconfig.LoggingDestination, prevLoggingDestinations *[]loggingDestination) {
	loggingDestinations := make([]loggingDestination, len(dests))

	for i, dest := range dests {
		switch f := dest.Format(); f {
		case constants.LoggingFormatJSONLines:
			loggingDestinations[i] = loggingDestination{
				Format:    f,
				Endpoint:  dest.Endpoint(),
				ExtraTags: dest.ExtraTags(),
			}
		default:
			// should not be possible due to validation
			panic(fmt.Sprintf("unhandled log destination format %q", f))
		}
	}

	loggingChanged := len(*prevLoggingDestinations) != len(loggingDestinations)
	if !loggingChanged {
		for i, u := range *prevLoggingDestinations {
			if !u.Equal(&loggingDestinations[i]) {
				loggingChanged = true

				break
			}
		}
	}

	if !loggingChanged {
		return
	}

	*prevLoggingDestinations = loggingDestinations

	var prevSenders []runtime.LogSender

	if len(loggingDestinations) > 0 {
		senders := xslices.Map(dests, runtimelogging.NewJSONLines)

		ctrl.logger.Info("enabling JSON logging")
		prevSenders = ctrl.loggingManager.SetSenders(senders)
	} else {
		ctrl.logger.Info("disabling JSON logging")
		prevSenders = ctrl.loggingManager.SetSenders(nil)
	}

	closeCtx, closeCancel := context.WithTimeout(ctx, 3*time.Second)
	defer closeCancel()

	var wg sync.WaitGroup

	for _, sender := range prevSenders {
		wg.Go(func() {
			err := sender.Close(closeCtx)
			ctrl.logger.Info("log sender closed", zap.Error(err))
		})
	}

	wg.Wait()
}

// MakeLogger creates a logger for a service.
func (ctrl *Controller) MakeLogger(serviceName string) (*zap.Logger, error) {
	logWriter, err := ctrl.loggingManager.ServiceLog(serviceName).Writer()
	if err != nil {
		return nil, err
	}

	return logging.ZapLogger(
		logging.NewLogDestination(
			logWriter, zapcore.DebugLevel,
		),
		logging.NewLogDestination(
			logging.StdWriter, ctrl.consoleLogLevel,
			logging.WithoutTimestamp(),
			logging.WithoutLogLevels(),
			logging.WithControllerErrorSuppressor(constants.ConsoleLogErrorSuppressThreshold),
		),
	).With(logging.Component(serviceName)), nil
}
