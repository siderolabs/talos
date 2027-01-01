// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package create

import (
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	clustercmd "github.com/siderolabs/talos/cmd/talosctl/cmd/mgmt/cluster"
	"github.com/siderolabs/talos/cmd/talosctl/cmd/mgmt/cluster/create/clusterops"
	"github.com/siderolabs/talos/cmd/talosctl/cmd/mgmt/cluster/create/flags"
	"github.com/siderolabs/talos/cmd/talosctl/pkg/mgmt/helpers"
	"github.com/siderolabs/talos/pkg/cli"
	"github.com/siderolabs/talos/pkg/images"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

type legacyOps struct {
	clusterDiskSize   int
	clusterDiskDriver string
	extraDisks        int
	extraDiskSize     int
	extraDisksDrivers []string
	extraDisksTags    []string
	extraDisksSerials []string
}

var (
	createCmd    = getCreateCmd("create", true)
	createDevCmd = getCreateCmd("dev", false)
)

//nolint:gocyclo
func getCreateCmd(cmdName string, hidden bool) *cobra.Command {
	const (
		networkIPv4Flag                 = "ipv4"
		networkIPv6Flag                 = "ipv6"
		networkNoMasqueradeCIDRsFlag    = "no-masquerade-cidrs"
		nameserversFlag                 = "nameservers"
		preallocateDisksFlag            = "disk-preallocate"
		clusterUserVolumesFlag          = "user-volumes"
		clusterDiskSizeFlag             = "disk"
		clusterDiskDriverFlag           = "disk-driver"
		primaryDisksFlag                = "primary-disks"
		diskBlockSizeFlag               = "disk-block-size"
		useVIPFlag                      = "use-vip"
		bootloaderEnabledFlag           = "with-bootloader"
		skipInjectingExtraCmdlineFlag   = "skip-injecting-extra-cmdline"
		controlPlanePortFlag            = "control-plane-port"
		firewallFlag                    = "with-firewall"
		bgpFlag                         = "with-bgp"
		bgpCLOSFlag                     = "with-bgp-clos"
		nfsFlag                         = "with-nfs"
		tpmEnabledFlag                  = "with-tpm1_2"
		tpm2EnabledFlag                 = "with-tpm2"
		ipmiEnabledFlag                 = "with-ipmi"
		withIOMMUFlag                   = "with-iommu"
		withTPM2PPIFlag                 = "with-tpm2-ppi"
		talosconfigFlag                 = "talosconfig"
		applyConfigEnabledFlag          = "with-apply-config"
		wireguardCIDRFlag               = "wireguard-cidr"
		controlPlaneCpusFlag            = "cpus"
		workersCpusFlag                 = "cpus-workers"
		controlPlaneMemoryFlag          = "memory"
		workersMemoryFlag               = "memory-workers"
		clusterWaitFlag                 = "wait"
		clusterWaitTimeoutFlag          = "wait-timeout"
		forceInitNodeAsEndpointFlag     = "init-node-as-endpoint"
		withInitNodeFlag                = "with-init-node"
		skipKubeconfigFlag              = "skip-kubeconfig"
		skipInjectingConfigFlag         = "skip-injecting-config"
		configPatchFlag                 = "config-patch"
		configPatchControlPlaneFlag     = "config-patch-control-plane"
		configPatchWorkerFlag           = "config-patch-worker"
		skipUnattendedInstallConfigFlag = "skip-unattended-install-config"
		skipK8sNodeReadinessCheckFlag   = "skip-k8s-node-readiness-check"
		withJSONLogsFlag                = "with-json-logs"
		nodeVmlinuzPathFlag             = "vmlinuz-path"
		nodeISOPathFlag                 = "iso-path"
		nodeUSBPathFlag                 = "usb-path"
		nodeUKIPathFlag                 = "uki-path"
		nodeInitramfsPathFlag           = "initrd-path"
		nodeDiskImagePathFlag           = "disk-image-path"
		nodeIPXEBootScriptFlag          = "ipxe-boot-script"
		uefiEnabledFlag                 = "with-uefi"
		extraUEFISearchPathsFlag        = "extra-uefi-search-paths"
		extraDisksFlag                  = "extra-disks"
		extraDisksDriversFlag           = "extra-disks-drivers"
		extraDisksTagsFlag              = "extra-disks-tags"
		extraDisksSerialsFlag           = "extra-disks-serials"
		extraDiskSizeFlag               = "extra-disks-size"
		extraDisksOnControlplanesFlag   = "extra-disks-on-controlplanes"
		targetArchFlag                  = "arch"
		cniBinPathFlag                  = "cni-bin-path"
		cniConfDirFlag                  = "cni-conf-dir"
		cniCacheDirFlag                 = "cni-cache-dir"
		cniBundleURLFlag                = "cni-bundle-url"
		badRTCFlag                      = "bad-rtc"
		extraBootKernelArgsFlag         = "extra-boot-kernel-args"
		dhcpSkipHostnameFlag            = "disable-dhcp-hostname"
		networkChaosFlag                = "with-network-chaos"
		jitterFlag                      = "with-network-jitter"
		latencyFlag                     = "with-network-latency"
		packetLossFlag                  = "with-network-packet-loss"
		packetReorderFlag               = "with-network-packet-reorder"
		packetCorruptFlag               = "with-network-packet-corrupt"
		bandwidthFlag                   = "with-network-bandwidth"
		withUUIDHostnamesFlag           = "with-uuid-hostnames"
		withSiderolinkAgentFlag         = "with-siderolink"
		configInjectionMethodFlag       = "config-injection-method"
		airgappedFlag                   = "airgapped"
		imageCachePathFlag              = "image-cache-path"
		imageCacheTLSCertFileFlag       = "image-cache-tls-cert-file"
		imageCacheTLSKeyFileFlag        = "image-cache-tls-key-file"
		imageCachePortFlag              = "image-cache-port"

		// The following flags are the gen options - the options that are only used in machine configuration (i.e., not during the qemu/docker provisioning).
		// They are not applicable when no machine configuration is generated, hence mutually exclusive with the --input-dir flag.

		nodeInstallImageFlag          = "install-image"
		configDebugFlag               = "with-debug"
		dnsDomainFlag                 = "dns-domain"
		withClusterDiscoveryFlag      = "with-cluster-discovery"
		withStaticEndpointsFlag       = "with-static-endpoints"
		registryInsecureFlag          = "registry-insecure-skip-verify"
		customCNIUrlFlag              = "custom-cni-url"
		encryptStatePartitionFlag     = "encrypt-state"
		encryptEphemeralPartitionFlag = "encrypt-ephemeral"
		encryptUserVolumeFlag         = "encrypt-user-volumes"
		enableKubeSpanFlag            = "with-kubespan"
		forceEndpointFlag             = "endpoint"
		kubePrismFlag                 = "kubeprism-port"
		diskEncryptionKeyTypesFlag    = "disk-encryption-key-types"
		skipEtcdK8sFlag               = "skip-etcd-k8s"
	)

	unImplementedFlagsDarwin := []string{
		networkNoMasqueradeCIDRsFlag,
		cniBinPathFlag,
		cniConfDirFlag,
		cniCacheDirFlag,
		cniBundleURLFlag,
		badRTCFlag,
		networkChaosFlag,
		jitterFlag,
		latencyFlag,
		packetLossFlag,
		packetReorderFlag,
		packetCorruptFlag,
		bandwidthFlag,
		airgappedFlag,
		ipmiEnabledFlag,

		// The following might work but need testing first.
		configInjectionMethodFlag,
	}

	qOps := clusterops.GetQemu()
	cOps := clusterops.GetCommon()
	legacyOps := legacyOps{}

	getCommonFlags := func() *pflag.FlagSet {
		common := pflag.NewFlagSet("common", pflag.PanicOnError)

		addControlplaneCpusFlag(common, &cOps.ControlplaneResources.CPU, controlPlaneCpusFlag)
		addWorkersCpusFlag(common, &cOps.WorkerResources.CPU, workersCpusFlag)
		addControlPlaneMemoryFlag(common, &cOps.ControlplaneResources.Memory, controlPlaneMemoryFlag)
		addWorkersMemoryFlag(common, &cOps.WorkerResources.Memory, workersMemoryFlag)

		addWorkersFlag(common, &cOps.Workers)
		addControlplanesFlag(common, &cOps.Controlplanes)
		addKubernetesVersionFlag(common, &cOps.KubernetesVersion)
		addTalosconfigDestinationFlag(common, &cOps.TalosconfigDestination, talosconfigFlag)
		addConfigPatchFlag(common, &cOps.ConfigPatch, configPatchFlag)
		addConfigPatchControlPlaneFlag(common, &cOps.ConfigPatchControlPlane, configPatchControlPlaneFlag)
		addConfigPatchWorkerFlag(common, &cOps.ConfigPatchWorker, configPatchWorkerFlag)
		addRegistryMirrorFlag(common, &cOps.RegistryMirrors)
		addNetworkMTUFlag(common, &cOps.NetworkMTU)
		addTalosVersionFlag(common, &cOps.TalosVersion, "the desired Talos version to generate config for")
		addWithPQCFlag(common, &cOps.WithPQC)

		common.StringVar(&cOps.NetworkCIDR, networkCIDRFlagName, cOps.NetworkCIDR, "CIDR of the cluster network (IPv4, ULA network for IPv6 is derived in automated way)")
		common.StringVar(&cOps.WireguardCIDR, wireguardCIDRFlag, cOps.WireguardCIDR, "CIDR of the wireguard network")
		common.BoolVar(&cOps.ApplyConfigEnabled, applyConfigEnabledFlag, cOps.ApplyConfigEnabled, "enable apply config when the VM is starting in maintenance mode")
		common.StringSliceVar(&cOps.RegistryInsecure, registryInsecureFlag, cOps.RegistryInsecure, "list of registry hostnames to skip TLS verification for")
		common.IntVar(&cOps.ControlPlanePort, controlPlanePortFlag, cOps.ControlPlanePort, "control plane port (load balancer and local API port)")
		common.BoolVar(&cOps.ConfigDebug, configDebugFlag, cOps.ConfigDebug, "enable debug in Talos config to send service logs to the console")
		common.BoolVar(&cOps.NetworkIPv4, networkIPv4Flag, cOps.NetworkIPv4, "enable IPv4 network in the cluster")
		common.BoolVar(&cOps.ClusterWait, clusterWaitFlag, cOps.ClusterWait, "wait for the cluster to be ready before returning")
		common.DurationVar(&cOps.ClusterWaitTimeout, clusterWaitTimeoutFlag, cOps.ClusterWaitTimeout, "timeout to wait for the cluster to be ready")
		common.BoolVar(&cOps.ForceInitNodeAsEndpoint, forceInitNodeAsEndpointFlag, cOps.ForceInitNodeAsEndpoint, "use init node as endpoint instead of any load balancer endpoint")
		common.StringVar(&cOps.ForceEndpoint, forceEndpointFlag, cOps.ForceEndpoint, "use endpoint instead of provider defaults")
		common.BoolVar(&cOps.WithInitNode, withInitNodeFlag, cOps.WithInitNode, "create the cluster with an init node")
		common.StringVar(&cOps.CustomCNIUrl, customCNIUrlFlag, cOps.CustomCNIUrl, "install custom CNI from the URL (Talos cluster)")
		common.StringVar(&cOps.DNSDomain, dnsDomainFlag, cOps.DNSDomain, "the dns domain to use for cluster")
		common.BoolVar(&cOps.SkipKubeconfig, skipKubeconfigFlag, cOps.SkipKubeconfig, "skip merging kubeconfig from the created cluster")
		common.BoolVar(&cOps.SkipInjectingConfig, skipInjectingConfigFlag, cOps.SkipInjectingConfig,
			"skip injecting config from embedded metadata server, write config files to current directory")
		common.BoolVar(&cOps.EnableClusterDiscovery, withClusterDiscoveryFlag, cOps.EnableClusterDiscovery, "enable cluster discovery")
		common.BoolVar(&cOps.WithStaticEndpoints, withStaticEndpointsFlag, cOps.WithStaticEndpoints,
			"generate a StaticEndpointsConfig document listing the IPs of all controlplane nodes and apply it to all nodes")
		common.BoolVar(&cOps.EnableKubeSpan, enableKubeSpanFlag, cOps.EnableKubeSpan, "enable KubeSpan system")
		common.IntVar(&cOps.KubePrismPort, kubePrismFlag, cOps.KubePrismPort, "KubePrism port (set to 0 to disable)")
		common.BoolVar(&cOps.SkipK8sNodeReadinessCheck, skipK8sNodeReadinessCheckFlag, cOps.SkipK8sNodeReadinessCheck, "skip k8s node readiness checks")
		common.BoolVar(&cOps.SkipUnattendedInstallConfig, skipUnattendedInstallConfigFlag, cOps.SkipUnattendedInstallConfig, "skip generating UnattendedInstallConfig document")
		common.BoolVar(&cOps.WithJSONLogs, withJSONLogsFlag, cOps.WithJSONLogs, "enable JSON logs receiver and configure Talos to send logs there")
		common.BoolVar(&cOps.WithUUIDHostnames, withUUIDHostnamesFlag, cOps.WithUUIDHostnames, "use machine UUIDs as default hostnames")
		common.BoolVar(&cOps.NetworkIPv6, networkIPv6Flag, cOps.NetworkIPv6, "enable IPv6 network in the cluster")
		common.BoolVar(&cOps.SkipEtcdK8sConfig, skipEtcdK8sFlag, cOps.SkipEtcdK8sConfig, "skip etcd and Kubernetes machine configuration (experimental)")

		return common
	}

	getQemuFlags := func() *pflag.FlagSet {
		qemu := pflag.NewFlagSet("qemu", pflag.PanicOnError)

		qemu.BoolVar(&qOps.PreallocateDisks, preallocateDisksFlag, true, "whether disk space should be preallocated")
		qemu.StringSliceVar(&qOps.ClusterUserVolumes, clusterUserVolumesFlag, qOps.ClusterUserVolumes, "list of user volumes to create for each VM in format: <name1>:<size1>:<name2>:<size2>")
		qemu.StringVar(&qOps.NodeInstallImage, nodeInstallImageFlag, helpers.DefaultImage(images.InstallerImageRepository("metal")), "the installer image to use")
		qemu.StringVar(&qOps.NodeVmlinuzPath, nodeVmlinuzPathFlag, helpers.ArtifactPath(constants.KernelAssetWithArch), "the compressed kernel image to use")
		qemu.StringVar(&qOps.NodeISOPath, nodeISOPathFlag, qOps.NodeISOPath, "the ISO path to use for the initial boot")
		qemu.StringVar(&qOps.NodeUSBPath, nodeUSBPathFlag, qOps.NodeUSBPath, "the USB stick image path to use for the initial boot")
		qemu.StringVar(&qOps.NodeUKIPath, nodeUKIPathFlag, qOps.NodeUKIPath, "the UKI image path to use for the initial boot")
		qemu.StringVar(&qOps.NodeInitramfsPath, nodeInitramfsPathFlag, helpers.ArtifactPath(constants.InitramfsAssetWithArch), "initramfs image to use")
		qemu.StringVar(&qOps.NodeDiskImagePath, nodeDiskImagePathFlag, qOps.NodeDiskImagePath, "disk image to use")
		qemu.StringVar(&qOps.NodeIPXEBootScript, nodeIPXEBootScriptFlag, qOps.NodeIPXEBootScript, "iPXE boot script (URL) to use")
		qemu.BoolVar(&qOps.BootloaderEnabled, bootloaderEnabledFlag, qOps.BootloaderEnabled, "enable bootloader to load kernel and initramfs from disk image after install")
		qemu.BoolVar(&qOps.SkipInjectingExtraCmdline, skipInjectingExtraCmdlineFlag, qOps.SkipInjectingExtraCmdline,
			"skip injecting extra kernel cmdline parameters via EFI vars through bootloader")
		qemu.BoolVar(&qOps.UefiEnabled, uefiEnabledFlag, qOps.UefiEnabled, "enable UEFI on x86_64 architecture")
		qemu.BoolVar(&qOps.Tpm1_2Enabled, tpmEnabledFlag, qOps.Tpm1_2Enabled, "enable TPM 1.2 emulation support using swtpm")
		qemu.BoolVar(&qOps.Tpm2Enabled, tpm2EnabledFlag, qOps.Tpm2Enabled, "enable TPM 2.0 emulation support using swtpm")
		qemu.BoolVar(&qOps.WithTPM2PPI, withTPM2PPIFlag, qOps.WithTPM2PPI,
			"keep VMs running across reboots, so that TPM 2.0 Physical Presence Interface requests reach the firmware, and confirm its TPM clear prompt (requires --with-tpm2)")
		qemu.IntVar(&qOps.NUMANodes, "numa-nodes", qOps.NUMANodes, "number of NUMA nodes per VM (0 preserves the default topology)")
		qemu.BoolVar(&qOps.IPMIEnabled, ipmiEnabledFlag, qOps.IPMIEnabled, "enable BMC (IPMI) emulation using QEMU's built-in BMC simulator (amd64 only)")
		qemu.BoolVar(&qOps.WithIOMMU, withIOMMUFlag, qOps.WithIOMMU, "enable IOMMU support, this also add a new PCI root port and an interface attached to it")
		qemu.StringSliceVar(&qOps.ExtraUEFISearchPaths, extraUEFISearchPathsFlag, qOps.ExtraUEFISearchPaths, "additional search paths for UEFI firmware (only applies when UEFI is enabled)")
		qemu.StringSliceVar(&qOps.NetworkNoMasqueradeCIDRs, networkNoMasqueradeCIDRsFlag, qOps.NetworkNoMasqueradeCIDRs, "list of CIDRs to exclude from NAT")
		qemu.StringSliceVar(&qOps.Nameservers, nameserversFlag, qOps.Nameservers, "list of nameservers to use")
		qemu.UintVar(&qOps.DiskBlockSize, diskBlockSizeFlag, qOps.DiskBlockSize, "disk block size")
		qemu.StringVar(&qOps.TargetArch, targetArchFlag, qOps.TargetArch, "cluster architecture")
		qemu.StringSliceVar(&qOps.CniBinPath, cniBinPathFlag, qOps.CniBinPath, "search path for CNI binaries")
		qemu.StringVar(&qOps.CniConfDir, cniConfDirFlag, qOps.CniConfDir, "CNI config directory path")
		qemu.StringVar(&qOps.CniCacheDir, cniCacheDirFlag, qOps.CniCacheDir, "CNI cache directory path")
		qemu.StringVar(&qOps.CniBundleURL, cniBundleURLFlag, qOps.CniBundleURL, "URL to download CNI bundle from")
		qemu.BoolVar(&qOps.EncryptStatePartition, encryptStatePartitionFlag, qOps.EncryptStatePartition, "enable state partition encryption")
		qemu.BoolVar(&qOps.EncryptEphemeralPartition, encryptEphemeralPartitionFlag, qOps.EncryptEphemeralPartition, "enable ephemeral partition encryption")
		qemu.BoolVar(&qOps.EncryptUserVolumes, encryptUserVolumeFlag, qOps.EncryptUserVolumes, "enable ephemeral partition encryption")
		qemu.StringArrayVar(&qOps.DiskEncryptionKeyTypes, diskEncryptionKeyTypesFlag, []string{"uuid"}, "encryption key types to use for disk encryption (uuid, kms)")
		qemu.BoolVar(&qOps.UseVIP, useVIPFlag, qOps.UseVIP, "use a virtual IP for the controlplane endpoint instead of the loadbalancer")
		qemu.BoolVar(&qOps.BadRTC, badRTCFlag, qOps.BadRTC, "launch VM with bad RTC state")
		qemu.StringVar(&qOps.ExtraBootKernelArgs, extraBootKernelArgsFlag, qOps.ExtraBootKernelArgs, "add extra kernel args to the initial boot from vmlinuz and initramfs")
		qemu.BoolVar(&qOps.DHCPSkipHostname, dhcpSkipHostnameFlag, qOps.DHCPSkipHostname, "skip announcing hostname via DHCP")
		qemu.BoolVar(&qOps.NetworkChaos, networkChaosFlag, qOps.NetworkChaos, "enable to use network chaos parameters")
		qemu.DurationVar(&qOps.Jitter, jitterFlag, qOps.Jitter, "specify jitter on the bridge interface")
		qemu.DurationVar(&qOps.Latency, latencyFlag, qOps.Latency, "specify latency on the bridge interface")
		qemu.Float64Var(&qOps.PacketLoss, packetLossFlag, qOps.PacketLoss,
			"specify percent of packet loss on the bridge interface. e.g. 50% = 0.50 (default: 0.0)")
		qemu.Float64Var(&qOps.PacketReorder, packetReorderFlag, qOps.PacketReorder,
			"specify percent of reordered packets on the bridge interface. e.g. 50% = 0.50 (default: 0.0)")
		qemu.Float64Var(&qOps.PacketCorrupt, packetCorruptFlag, qOps.PacketCorrupt,
			"specify percent of corrupt packets on the bridge interface. e.g. 50% = 0.50 (default: 0.0)")
		qemu.IntVar(&qOps.Bandwidth, bandwidthFlag, qOps.Bandwidth, "specify bandwidth restriction (in kbps) on the bridge interface")
		qemu.StringVar(&qOps.WithFirewall, firewallFlag, qOps.WithFirewall, "inject firewall rules into the cluster, value is default policy - accept/block")
		qemu.BoolVar(&qOps.WithLLDP, "with-lldp", qOps.WithLLDP, "run a continuous LLDP receive-test advertiser on the QEMU host")
		qemu.BoolVar(&qOps.WithBGP, bgpFlag, qOps.WithBGP, "run an embedded GoBGP fabric peer on the bridge gateway for testing native BGP")
		qemu.BoolVar(&qOps.WithBGPCLOS, bgpCLOSFlag, qOps.WithBGPCLOS, "full-CLOS BGP test: nodes have only dedicated unnumbered fabric uplinks to a host fabric peer, reachable via a BGP loopback")
		qemu.BoolVar(&qOps.WithNFS, nfsFlag, qOps.WithNFS, "run an embedded userspace NFS server and mount NFSv3 and NFSv4 test volumes")
		qemu.Var(&qOps.WithSiderolinkAgent, withSiderolinkAgentFlag,
			"enables the use of siderolink agent as configuration apply mechanism. `true` or `wireguard` enables the agent, `tunnel` enables the agent with grpc tunneling")
		qemu.StringVar(&qOps.ConfigInjectionMethod,
			configInjectionMethodFlag, qOps.ConfigInjectionMethod, "a method to inject machine config: default is HTTP server, 'metal-iso' to mount an ISO")
		qemu.BoolVar(&qOps.Airgapped, airgappedFlag, qOps.Airgapped, "limit VM network access to the provisioning network only")
		qemu.StringVar(&qOps.ImageCachePath, imageCachePathFlag, qOps.ImageCachePath, "path to image cache")
		qemu.StringVar(&qOps.ImageCacheTLSCertFile, imageCacheTLSCertFileFlag, qOps.ImageCacheTLSCertFile, "path to image cache TLS cert")
		qemu.StringVar(&qOps.ImageCacheTLSKeyFile, imageCacheTLSKeyFileFlag, qOps.ImageCacheTLSKeyFile, "path to image cache TLS key")
		qemu.Uint16Var(&qOps.ImageCachePort, imageCachePortFlag, qOps.ImageCachePort, "port on which to serve image cache")

		return qemu
	}

	// createCmd is the developer oriented create command.
	createCmd := &cobra.Command{
		Use:   cmdName,
		Short: "Creates a local QEMU-based cluster for Talos development.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmdName == "create" {
				cli.Warning("the developer oriented 'cluster create' command has been moved to 'cluster create dev'")
			}

			if err := validateQemuFlags(cmd.Flags(), unImplementedFlagsDarwin); err != nil {
				return err
			}

			var disks strings.Builder
			fmt.Fprintf(&disks, "%s:%d", legacyOps.clusterDiskDriver, legacyOps.clusterDiskSize)

			for i := range legacyOps.extraDisks {
				driver := "ide"
				tag := ""
				serial := ""

				// ide driver is not supported on arm64
				if qOps.TargetArch == constants.ArchArm64 {
					driver = "virtio"
				}

				if i < len(legacyOps.extraDisksDrivers) {
					driver = legacyOps.extraDisksDrivers[i]
				}

				if i < len(legacyOps.extraDisksTags) {
					if legacyOps.extraDisksTags[i] != "" {
						tag = fmt.Sprintf(":tag=%s", legacyOps.extraDisksTags[i])
					}
				}

				if i < len(legacyOps.extraDisksSerials) {
					if legacyOps.extraDisksSerials[i] != "" {
						serial = fmt.Sprintf(":serial=%s", legacyOps.extraDisksSerials[i])
					}
				}

				fmt.Fprintf(&disks, ",%s:%d%s%s", driver, legacyOps.extraDiskSize, tag, serial)
			}

			qOps.Disks = flags.Disks{}

			if err := qOps.Disks.Set(disks.String()); err != nil {
				return err
			}

			// for dev mode, provision extra DHCP records for host-exposed workloads in the cluster
			qOps.ExtraDHCPRecordsCount = 50

			return createDevCluster(cmd.Context(), cOps, qOps)
		},
	}
	createCmd.Flags().IntVar(&legacyOps.clusterDiskSize, clusterDiskSizeFlag, 6*1024, "default limit on disk size in MB (each VM)")
	createCmd.Flags().StringVar(&legacyOps.clusterDiskDriver, clusterDiskDriverFlag, "virtio",
		"driver for the primary (system) disks (virtio, ide, ahci, scsi, nvme, megaraid, usb, mmc)")
	createCmd.Flags().IntVar(&qOps.PrimaryDisks, primaryDisksFlag, qOps.PrimaryDisks, "number of primary disks to create for each VM (each sized by --disk)")
	createCmd.Flags().IntVar(&legacyOps.extraDisks, extraDisksFlag, 0, "number of extra disks to create for each worker VM")
	createCmd.Flags().StringSliceVar(&legacyOps.extraDisksDrivers, extraDisksDriversFlag, nil, "driver for each extra disk (virtio, ide, ahci, scsi, nvme, megaraid, usb, mmc, virtiofs)")
	createCmd.Flags().StringSliceVar(&legacyOps.extraDisksTags, extraDisksTagsFlag, nil, "tags for each extra disk (only used by virtiofs)")
	createCmd.Flags().StringSliceVar(&legacyOps.extraDisksSerials, extraDisksSerialsFlag, nil, "serials for each extra disk")
	createCmd.Flags().IntVar(&legacyOps.extraDiskSize, extraDiskSizeFlag, 5*1024, "default limit on disk size in MB (each VM)")
	createCmd.Flags().BoolVar(&qOps.ExtraDisksOnControlplanes, extraDisksOnControlplanesFlag, false,
		"attach the extra disks to controlplane machines as well (by default they are attached only to workers)")

	clustercmd.AddProvisionerFlag(createCmd)
	cli.Should(createCmd.Flags().MarkHidden(clustercmd.ProvisionerFlagName))

	createCmd.Flags().AddFlagSet(getCommonFlags())
	createCmd.Flags().AddFlagSet(getQemuFlags())
	addOmniJoinTokenFlag(createCmd, &cOps.OmniAPIEndpoint, configPatchFlag, configPatchWorkerFlag, configPatchControlPlaneFlag)

	createCmd.MarkFlagsMutuallyExclusive(tpmEnabledFlag, tpm2EnabledFlag)

	hideUnimplementedQemuFlags(createCmd, unImplementedFlagsDarwin)

	if hidden {
		createCmd.Flags().VisitAll(func(f *pflag.Flag) {
			f.Hidden = true
		})

		createCmd.Short = "Create a local Talos cluster."
		createCmd.DisableFlagsInUseLine = true
	}

	return createCmd
}

func init() {
	createCmd.AddCommand(createDevCmd)
	clustercmd.Cmd.AddCommand(createCmd)
}

func validateQemuFlags(allCmdFlags *pflag.FlagSet, unImplementedQemuFlagsDarwin []string) error {
	errMsg := ""

	allCmdFlags.VisitAll(func(f *pflag.Flag) {
		if f.Changed {
			if runtime.GOOS == "darwin" && slices.Contains(unImplementedQemuFlagsDarwin, f.Name) {
				errMsg += fmt.Sprintf("the \"%s\" flag is not supported on macos\n", f.Name)
			}
		}
	})

	if errMsg != "" {
		return fmt.Errorf("%sinvalid flags found", errMsg)
	}

	return nil
}

func hideUnimplementedQemuFlags(cmd *cobra.Command, unImplementedQemuFlagsDarwin []string) {
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if runtime.GOOS != "darwin" {
			return
		}

		for _, unimplemented := range unImplementedQemuFlagsDarwin {
			if f.Name == unimplemented {
				f.Hidden = true
			}
		}
	})
}
