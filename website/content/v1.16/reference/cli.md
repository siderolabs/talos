---
description: Talosctl CLI tool reference.
title: CLI
---

<!-- markdownlint-disable -->

## talosctl apply-config

Apply a new configuration to a node

```
talosctl apply-config [flags]
```

### Options

```
      --cert-fingerprint strings            list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -c, --cluster string                      cluster to connect to if a proxy endpoint is used
  -p, --config-patch stringArray            the list of config patches to apply to the local config file before sending it to the node
      --context string                      context to be used in command
      --dry-run[=true|false]                check how the config change will be applied in dry-run mode
  -e, --endpoints strings                   override default endpoints in Talos configuration
  -f, --file string                         the filename of the updated configuration
  -h, --help[=true|false]                   help for apply-config
  -i, --insecure[=true|false]               use the insecure (encrypted with no auth) maintenance service
  -m, --mode auto, no-reboot, staged, try   apply config mode (default auto)
  -n, --nodes strings                       target the specified nodes
      --siderov1-keys-dir string            the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string                  the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
      --timeout duration                    the config will be rolled back after specified timeout (if try mode is selected) (default 1m0s)
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl bootstrap

Bootstrap the etcd cluster on the specified node.

### Synopsis

When Talos cluster is created etcd service on control plane nodes enter the join loop waiting
to join etcd peers from other control plane nodes. One node should be picked as the bootstrap node.
When bootstrap command is issued, the node aborts join process and bootstraps etcd cluster as a single node cluster.
Other control plane nodes will join etcd cluster once Kubernetes is bootstrapped on the bootstrap node.

This command should not be used when "init" type node are used.

Talos etcd cluster can be recovered from a known snapshot with '--recover-from=' flag.

```
talosctl bootstrap [flags]
```

### Options

```
  -c, --cluster string                         cluster to connect to if a proxy endpoint is used
      --context string                         context to be used in command
  -e, --endpoints strings                      override default endpoints in Talos configuration
  -h, --help[=true|false]                      help for bootstrap
  -n, --nodes strings                          target the specified nodes
      --recover-from string                    recover etcd cluster from the snapshot
      --recover-skip-hash-check[=true|false]   skip integrity check when recovering etcd (use when recovering from data directory copy)
      --siderov1-keys-dir string               the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string                     the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl cgroups

Retrieve cgroups usage information

### Synopsis

The cgroups command fetches control group v2 (cgroupv2) usage details from the machine.
Several presets are available to focus on specific cgroup subsystems:

* cpu
* cpuset
* io
* memory
* process
* psi
* swap

You can specify the preset using the --preset flag.

Alternatively, a custom schema can be provided using the --schema-file flag.
To see schema examples, refer to https://github.com/siderolabs/talos/tree/main/cmd/talosctl/cmd/talos/cgroupsprinter/presets.


```
talosctl cgroups [flags]
```

### Options

```
  -c, --cluster string                  cluster to connect to if a proxy endpoint is used
      --context string                  context to be used in command
  -e, --endpoints strings               override default endpoints in Talos configuration
  -h, --help[=true|false]               help for cgroups
  -n, --nodes strings                   target the specified nodes
      --preset string                   preset name (one of: [cpu cpuset io memory process psi swap])
      --schema-file string              path to the columns schema file
      --siderov1-keys-dir string        the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --skip-cri-resolve[=true|false]   do not resolve cgroup names via a request to CRI
      --talosconfig string              the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl cluster create dev

Creates a local QEMU-based cluster for Talos development.

```
talosctl cluster create dev [flags]
```

### Options

```
      --airgapped[=true|false]                        limit VM network access to the provisioning network only
      --arch string                                   cluster architecture (default "amd64")
      --bad-rtc[=true|false]                          launch VM with bad RTC state
      --cidr string                                   CIDR of the cluster network (IPv4, ULA network for IPv6 is derived in automated way) (default "10.5.0.0/24")
      --cni-bin-path strings                          search path for CNI binaries (default [/home/user/.talos/cni/bin])
      --cni-bundle-url string                         URL to download CNI bundle from (default "https://github.com/siderolabs/talos/releases/download/v1.16.0-alpha.0/talosctl-cni-bundle-${ARCH}.tar.gz")
      --cni-cache-dir string                          CNI cache directory path (default "/home/user/.talos/cni/cache")
      --cni-conf-dir string                           CNI config directory path (default "/home/user/.talos/cni/conf.d")
      --config-injection-method string                a method to inject machine config: default is HTTP server, 'metal-iso' to mount an ISO
      --config-patch stringArray                      patch generated machineconfigs (applied to all node types), use @file to read a patch from file
      --config-patch-control-plane stringArray        patch generated machineconfigs (applied to 'controlplane' type)
      --config-patch-worker stringArray               patch generated machineconfigs (applied to 'worker' type)
      --control-plane-port int                        control plane port (load balancer and local API port) (default 6443)
      --controlplanes int                             the number of controlplanes to create (default 1)
      --cpus string                                   the share of CPUs as fraction for each control plane/VM (default "2.0")
      --cpus-workers string                           the share of CPUs as fraction for each worker/VM (default "2.0")
      --custom-cni-url string                         install custom CNI from the URL (Talos cluster)
      --disable-dhcp-hostname[=true|false]            skip announcing hostname via DHCP
      --disk int                                      default limit on disk size in MB (each VM) (default 6144)
      --disk-block-size uint                          disk block size (default 512)
      --disk-driver string                            driver for the primary (system) disks (virtio, ide, ahci, scsi, nvme, megaraid, usb, mmc) (default "virtio")
      --disk-encryption-key-types stringArray         encryption key types to use for disk encryption (uuid, kms) (default [uuid])
      --disk-image-path string                        disk image to use
      --disk-preallocate[=true|false]                 whether disk space should be preallocated (default true)
      --dns-domain string                             the dns domain to use for cluster (default "cluster.local")
      --encrypt-ephemeral[=true|false]                enable ephemeral partition encryption
      --encrypt-state[=true|false]                    enable state partition encryption
      --encrypt-user-volumes[=true|false]             enable ephemeral partition encryption
      --endpoint string                               use endpoint instead of provider defaults
      --extra-boot-kernel-args string                 add extra kernel args to the initial boot from vmlinuz and initramfs
      --extra-disks int                               number of extra disks to create for each worker VM
      --extra-disks-drivers strings                   driver for each extra disk (virtio, ide, ahci, scsi, nvme, megaraid, usb, mmc, virtiofs)
      --extra-disks-on-controlplanes[=true|false]     attach the extra disks to controlplane machines as well (by default they are attached only to workers)
      --extra-disks-serials strings                   serials for each extra disk
      --extra-disks-size int                          default limit on disk size in MB (each VM) (default 5120)
      --extra-disks-tags strings                      tags for each extra disk (only used by virtiofs)
      --extra-uefi-search-paths strings               additional search paths for UEFI firmware (only applies when UEFI is enabled)
  -h, --help[=true|false]                             help for dev
      --image-cache-path string                       path to image cache
      --image-cache-port uint16                       port on which to serve image cache (default 5000)
      --image-cache-tls-cert-file string              path to image cache TLS cert
      --image-cache-tls-key-file string               path to image cache TLS key
      --init-node-as-endpoint[=true|false]            use init node as endpoint instead of any load balancer endpoint
      --initrd-path string                            initramfs image to use (default "_out/initramfs-${ARCH}.xz")
      --install-image string                          the installer image to use (default "factory.talos.dev/metal-installer/376567988ad370138ad8b2698212367b8edcb69b5fd68c80be1f2ec7d603b4ba:latest")
      --ipv4[=true|false]                             enable IPv4 network in the cluster (default true)
      --ipv6[=true|false]                             enable IPv6 network in the cluster
      --ipxe-boot-script string                       iPXE boot script (URL) to use
      --iso-path string                               the ISO path to use for the initial boot
      --kubeprism-port int                            KubePrism port (set to 0 to disable) (default 7445)
      --kubernetes-version string                     desired kubernetes version to run (default "1.38.0")
      --memory string(mb,gb)                          the limit on memory usage for each control plane/VM (default 2.0GiB)
      --memory-workers string(mb,gb)                  the limit on memory usage for each worker/VM (default 2.0GiB)
      --mtu int                                       MTU of the cluster network (default 1500)
      --nameservers strings                           list of nameservers to use
      --no-masquerade-cidrs strings                   list of CIDRs to exclude from NAT
      --numa-nodes int                                number of NUMA nodes per VM (0 preserves the default topology)
      --omni-api-endpoint string                      the Omni API endpoint (must include a scheme, a hostname and a join token, e.g. 'https://siderolink.omni.example?jointoken=foobar')
      --primary-disks int                             number of primary disks to create for each VM (each sized by --disk) (default 1)
      --registry-insecure-skip-verify strings         list of registry hostnames to skip TLS verification for
      --registry-mirror strings                       list of registry mirrors to use in format: <registry host>=<mirror URL>
      --skip-etcd-k8s[=true|false]                    skip etcd and Kubernetes machine configuration (experimental)
      --skip-injecting-config[=true|false]            skip injecting config from embedded metadata server, write config files to current directory
      --skip-injecting-extra-cmdline[=true|false]     skip injecting extra kernel cmdline parameters via EFI vars through bootloader
      --skip-k8s-node-readiness-check[=true|false]    skip k8s node readiness checks
      --skip-kubeconfig[=true|false]                  skip merging kubeconfig from the created cluster
      --skip-unattended-install-config[=true|false]   skip generating UnattendedInstallConfig document
      --talos-version string                          the desired Talos version to generate config for (default "latest")
      --talosconfig string                            The location to save the generated Talos configuration file to. Defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order.
      --uki-path string                               the UKI image path to use for the initial boot
      --usb-path string                               the USB stick image path to use for the initial boot
      --use-vip[=true|false]                          use a virtual IP for the controlplane endpoint instead of the loadbalancer
      --user-volumes strings                          list of user volumes to create for each VM in format: <name1>:<size1>:<name2>:<size2>
      --vmlinuz-path string                           the compressed kernel image to use (default "_out/vmlinuz-${ARCH}")
      --wait[=true|false]                             wait for the cluster to be ready before returning (default true)
      --wait-timeout duration                         timeout to wait for the cluster to be ready (default 20m0s)
      --wireguard-cidr string                         CIDR of the wireguard network
      --with-apply-config[=true|false]                enable apply config when the VM is starting in maintenance mode
      --with-bgp[=true|false]                         run an embedded GoBGP fabric peer on the bridge gateway for testing native BGP
      --with-bgp-clos[=true|false]                    full-CLOS BGP test: nodes have only dedicated unnumbered fabric uplinks to a host fabric peer, reachable via a BGP loopback
      --with-bootloader[=true|false]                  enable bootloader to load kernel and initramfs from disk image after install (default true)
      --with-cluster-discovery[=true|false]           enable cluster discovery (default true)
      --with-debug[=true|false]                       enable debug in Talos config to send service logs to the console
      --with-firewall string                          inject firewall rules into the cluster, value is default policy - accept/block
      --with-init-node[=true|false]                   create the cluster with an init node
      --with-iommu[=true|false]                       enable IOMMU support, this also add a new PCI root port and an interface attached to it
      --with-ipmi[=true|false]                        enable BMC (IPMI) emulation using QEMU's built-in BMC simulator (amd64 only)
      --with-json-logs[=true|false]                   enable JSON logs receiver and configure Talos to send logs there
      --with-kubespan[=true|false]                    enable KubeSpan system
      --with-lldp[=true|false]                        run a continuous LLDP receive-test advertiser on the QEMU host
      --with-network-bandwidth int                    specify bandwidth restriction (in kbps) on the bridge interface
      --with-network-chaos[=true|false]               enable to use network chaos parameters
      --with-network-jitter duration                  specify jitter on the bridge interface
      --with-network-latency duration                 specify latency on the bridge interface
      --with-network-packet-corrupt float             specify percent of corrupt packets on the bridge interface. e.g. 50% = 0.50 (default: 0.0)
      --with-network-packet-loss float                specify percent of packet loss on the bridge interface. e.g. 50% = 0.50 (default: 0.0)
      --with-network-packet-reorder float             specify percent of reordered packets on the bridge interface. e.g. 50% = 0.50 (default: 0.0)
      --with-nfs[=true|false]                         run an embedded userspace NFS server and mount NFSv3 and NFSv4 test volumes
      --with-pqc[=true|false]                         generate post-quantum (ML-DSA) certificate authorities for the PKIs which support it (currently Talos API only)
      --with-siderolink true                          enables the use of siderolink agent as configuration apply mechanism. true or `wireguard` enables the agent, `tunnel` enables the agent with grpc tunneling (default none)
      --with-static-endpoints[=true|false]            generate a StaticEndpointsConfig document listing the IPs of all controlplane nodes and apply it to all nodes
      --with-tpm1_2[=true|false]                      enable TPM 1.2 emulation support using swtpm
      --with-tpm2[=true|false]                        enable TPM 2.0 emulation support using swtpm
      --with-tpm2-ppi[=true|false]                    keep VMs running across reboots, so that TPM 2.0 Physical Presence Interface requests reach the firmware, and confirm its TPM clear prompt (requires --with-tpm2)
      --with-uefi[=true|false]                        enable UEFI on x86_64 architecture (default true)
      --with-uuid-hostnames[=true|false]              use machine UUIDs as default hostnames
      --workers int                                   the number of workers to create (default 1)
```

### Options inherited from parent commands

```
      --name string              the name of the cluster (default "talos-default")
      --remote-endpoint string   host:port of a talosctl remote-provision-launch server to delegate provisioning to; when set, no local QEMU is required
      --state string             directory path to store cluster state (default "/home/user/.talos/clusters")
```

### SEE ALSO

* [talosctl cluster create](#talosctl-cluster-create)	 - Create a local Talos cluster.

## talosctl cluster create docker

Create a local Docker based kubernetes cluster

### Synopsis

Create a local Docker based kubernetes cluster.

This command respects DOCKER_* environment variables.
If you are using a non-standard Docker socket location, please ensure that DOCKER_HOST is set correctly.

```
talosctl cluster create docker [flags]
```

### Options

```
      --config-patch stringArray                 patch generated machineconfigs (applied to all node types), use @file to read a patch from file
      --config-patch-controlplanes stringArray   patch generated machineconfigs (applied to 'controlplane' type)
      --config-patch-workers stringArray         patch generated machineconfigs (applied to 'worker' type)
      --cpus-controlplanes string                the share of CPUs as fraction for each control plane/VM (default "2.0")
      --cpus-workers string                      the share of CPUs as fraction for each worker/VM (default "2.0")
  -p, --exposed-ports string                     comma-separated list of ports/protocols to expose on init node. Ex -p <hostPort>:<containerPort>/<protocol (tcp or udp)>
  -h, --help[=true|false]                        help for docker
      --host-ip string                           Host IP to forward exposed ports to (default "0.0.0.0")
      --image string                             the talos image to run (default "ghcr.io/siderolabs/talos:latest")
      --kubernetes-version string                desired kubernetes version to run (default "1.38.0")
      --memory-controlplanes string(mb,gb)       the limit on memory usage for each control plane/VM (default 2.0GiB)
      --memory-workers string(mb,gb)             the limit on memory usage for each worker/VM (default 2.0GiB)
      --mount mount                              attach a mount to the container (docker --mount syntax)
      --subnet string                            Docker network subnet CIDR (default "10.5.0.0/24")
      --talosconfig-destination string           The location to save the generated Talos configuration file to. Defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order.
      --with-pqc[=true|false]                    generate post-quantum (ML-DSA) certificate authorities for the PKIs which support it (currently Talos API only)
      --workers int                              the number of workers to create (default 1)
```

### Options inherited from parent commands

```
      --name string              the name of the cluster (default "talos-default")
      --remote-endpoint string   host:port of a talosctl remote-provision-launch server to delegate provisioning to; when set, no local QEMU is required
      --state string             directory path to store cluster state (default "/home/user/.talos/clusters")
```

### SEE ALSO

* [talosctl cluster create](#talosctl-cluster-create)	 - Create a local Talos cluster.

## talosctl cluster create qemu

Create a local QEMU based Talos cluster.

### Synopsis

Create a local QEMU based Talos cluster.

Available presets:
  - iso: Configure Talos to boot from an ISO from the Image Factory.
  - iso-secureboot: Configure Talos for Secureboot via ISO. Only available on Linux hosts.
  - pxe: Configure Talos to boot via PXE from the Image Factory.
  - disk-image: Configure Talos to boot from a disk image from the Image Factory.
  - maintenance: Skip applying machine configuration and leave the machines in maintenance mode. The machine configuration files are written to the working directory.

Note: exactly one of 'iso', 'iso-secureboot', 'pxe' or 'disk-image' presets must be specified.
See the 'talosctl cluster create dev' command for more advanced QEMU options.


```
talosctl cluster create qemu [flags]
```

### Options

```
      --cidr string                              CIDR of the cluster network (default "10.5.0.0/24")
      --config-patch stringArray                 patch generated machineconfigs (applied to all node types), use @file to read a patch from file
      --config-patch-controlplanes stringArray   patch generated machineconfigs (applied to 'controlplane' type)
      --config-patch-workers stringArray         patch generated machineconfigs (applied to 'worker' type)
      --controlplanes int                        the number of controlplanes to create (default 1)
      --cpus-controlplanes string                the share of CPUs as fraction for each control plane/VM (default "2.0")
      --cpus-workers string                      the share of CPUs as fraction for each worker/VM (default "2.0")
      --disks disks                              list of disks to create in format "<driver1>:<size1>", drivers: virtio, ide, ahci, scsi, nvme, megaraid, usb, mmc, virtiofs (disks after the first one are added only to worker machines) (default virtio:10GiB,virtio:6GiB)
  -h, --help[=true|false]                        help for qemu
      --image-factory-auth string                username:password for authenticating with the Image Factory
      --image-factory-url string                 Image Factory url (default "https://factory.talos.dev/")
      --kubernetes-version string                desired kubernetes version to run (default "1.38.0")
      --memory-controlplanes string(mb,gb)       the limit on memory usage for each control plane/VM (default 2.0GiB)
      --memory-workers string(mb,gb)             the limit on memory usage for each worker/VM (default 2.0GiB)
      --omni-api-endpoint string                 the Omni API endpoint (must include a scheme, a hostname and a join token, e.g. 'https://siderolink.omni.example?jointoken=foobar')
      --presets strings                          list of presets to apply (default [iso])
      --schematic-id string                      Image Factory schematic id (defaults to an empty schematic)
      --talos-version string                     the desired talos version (default "latest")
      --talosconfig-destination string           The location to save the generated Talos configuration file to. Defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order.
      --with-pqc[=true|false]                    generate post-quantum (ML-DSA) certificate authorities for the PKIs which support it (currently Talos API only)
      --workers int                              the number of workers to create (default 1)
```

### Options inherited from parent commands

```
      --name string              the name of the cluster (default "talos-default")
      --remote-endpoint string   host:port of a talosctl remote-provision-launch server to delegate provisioning to; when set, no local QEMU is required
      --state string             directory path to store cluster state (default "/home/user/.talos/clusters")
```

### SEE ALSO

* [talosctl cluster create](#talosctl-cluster-create)	 - Create a local Talos cluster.

## talosctl cluster destroy

Destroys a local Talos kubernetes cluster

```
talosctl cluster destroy [flags]
```

### Options

```
  -f, --force[=true|false]                      force deletion of cluster directory if there were errors
  -h, --help[=true|false]                       help for destroy
      --save-cluster-logs-archive-path string   save cluster logs archive to the specified file on destroy
      --save-support-archive-path string        save support archive to the specified file on destroy
```

### Options inherited from parent commands

```
      --name string              the name of the cluster (default "talos-default")
      --remote-endpoint string   host:port of a talosctl remote-provision-launch server to delegate provisioning to; when set, no local QEMU is required
      --state string             directory path to store cluster state (default "/home/user/.talos/clusters")
```

### SEE ALSO

* [talosctl cluster](#talosctl-cluster)	 - A collection of commands for managing local docker-based or QEMU-based clusters

## talosctl cluster logs

Stream QEMU console logs for cluster machines

### Synopsis

Streams QEMU console logs (the per-machine <machine>.log files).

With no machine argument, every machine in the cluster is tailed, each line
prefixed with its machine name. Works against a local cluster or, with
--remote-endpoint, a remote-provision server.

```
talosctl cluster logs [machine] [flags]
```

### Options

```
  -f, --follow[=true|false]   keep streaming new output (tail -F)
  -h, --help[=true|false]     help for logs
```

### Options inherited from parent commands

```
      --name string              the name of the cluster (default "talos-default")
      --remote-endpoint string   host:port of a talosctl remote-provision-launch server to delegate provisioning to; when set, no local QEMU is required
      --state string             directory path to store cluster state (default "/home/user/.talos/clusters")
```

### SEE ALSO

* [talosctl cluster](#talosctl-cluster)	 - A collection of commands for managing local docker-based or QEMU-based clusters

## talosctl cluster reboot

Forcefully reboots cluster nodes

### Synopsis

Forcefully reboots cluster nodes by restarting the underlying VMs.

By default all nodes are rebooted; pass --node (repeatable) to reboot only specific
nodes, matched by name or IP address. Local and remote QEMU clusters are supported.

```
talosctl cluster reboot [flags]
```

### Options

```
  -h, --help[=true|false]   help for reboot
  -n, --node strings        node name or IP to reboot, can be repeated (default: all nodes)
```

### Options inherited from parent commands

```
      --name string              the name of the cluster (default "talos-default")
      --remote-endpoint string   host:port of a talosctl remote-provision-launch server to delegate provisioning to; when set, no local QEMU is required
      --state string             directory path to store cluster state (default "/home/user/.talos/clusters")
```

### SEE ALSO

* [talosctl cluster](#talosctl-cluster)	 - A collection of commands for managing local docker-based or QEMU-based clusters

## talosctl cluster show

Shows info about a local provisioned kubernetes cluster

```
talosctl cluster show [flags]
```

### Options

```
  -h, --help[=true|false]    help for show
      --provisioner string   cluster provisioner to use (default "docker")
```

### Options inherited from parent commands

```
      --name string              the name of the cluster (default "talos-default")
      --remote-endpoint string   host:port of a talosctl remote-provision-launch server to delegate provisioning to; when set, no local QEMU is required
      --state string             directory path to store cluster state (default "/home/user/.talos/clusters")
```

### SEE ALSO

* [talosctl cluster](#talosctl-cluster)	 - A collection of commands for managing local docker-based or QEMU-based clusters

## talosctl cluster sync

Sync kernel and initramfs to a remote cluster

### Synopsis

Uploads the locally-built kernel and initramfs to a remote QEMU cluster.

Artifacts are content-addressed, so unchanged files are not uploaded. The command
updates the stable boot paths used by clusters created without a bootloader. Run
'talosctl cluster reboot' afterward to restart the VMs with the new artifacts.

```
talosctl cluster sync [flags]
```

### Options

```
  -h, --help[=true|false]   help for sync
```

### Options inherited from parent commands

```
      --name string              the name of the cluster (default "talos-default")
      --remote-endpoint string   host:port of a talosctl remote-provision-launch server to delegate provisioning to; when set, no local QEMU is required
      --state string             directory path to store cluster state (default "/home/user/.talos/clusters")
```

### SEE ALSO

* [talosctl cluster](#talosctl-cluster)	 - A collection of commands for managing local docker-based or QEMU-based clusters

## talosctl cluster

A collection of commands for managing local docker-based or QEMU-based clusters

### Options

```
  -h, --help[=true|false]        help for cluster
      --name string              the name of the cluster (default "talos-default")
      --remote-endpoint string   host:port of a talosctl remote-provision-launch server to delegate provisioning to; when set, no local QEMU is required
      --state string             directory path to store cluster state (default "/home/user/.talos/clusters")
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos
* [talosctl cluster create](#talosctl-cluster-create)	 - Create a local Talos cluster.
* [talosctl cluster destroy](#talosctl-cluster-destroy)	 - Destroys a local Talos kubernetes cluster
* [talosctl cluster logs](#talosctl-cluster-logs)	 - Stream QEMU console logs for cluster machines
* [talosctl cluster reboot](#talosctl-cluster-reboot)	 - Forcefully reboots cluster nodes
* [talosctl cluster show](#talosctl-cluster-show)	 - Shows info about a local provisioned kubernetes cluster
* [talosctl cluster sync](#talosctl-cluster-sync)	 - Sync kernel and initramfs to a remote cluster

## talosctl completion bash

Generate the autocompletion script for bash

### Synopsis

Generate the autocompletion script for the bash shell.

This script depends on the 'bash-completion' package.
If it is not installed already, you can install it via your OS's package manager.

To load completions in your current shell session:

```
source <(talosctl completion bash)
```

To load completions for every new session, execute once:

#### Linux:

```
talosctl completion bash > /etc/bash_completion.d/talosctl
```

#### macOS:

```
talosctl completion bash > $(brew --prefix)/etc/bash_completion.d/talosctl
```

You will need to start a new shell for this setup to take effect.


```
talosctl completion bash
```

### Options

```
  -h, --help[=true|false]              help for bash
      --no-descriptions[=true|false]   disable completion descriptions
```

### SEE ALSO

* [talosctl completion](#talosctl-completion)	 - Generate the autocompletion script for the specified shell

## talosctl completion fish

Generate the autocompletion script for fish

### Synopsis

Generate the autocompletion script for the fish shell.

To load completions in your current shell session:

```
talosctl completion fish | source
```

To load completions for every new session, execute once:

```
talosctl completion fish > ~/.config/fish/completions/talosctl.fish
```

You will need to start a new shell for this setup to take effect.


```
talosctl completion fish [flags]
```

### Options

```
  -h, --help[=true|false]              help for fish
      --no-descriptions[=true|false]   disable completion descriptions
```

### SEE ALSO

* [talosctl completion](#talosctl-completion)	 - Generate the autocompletion script for the specified shell

## talosctl completion powershell

Generate the autocompletion script for powershell

### Synopsis

Generate the autocompletion script for powershell.

To load completions in your current shell session:

```
talosctl completion powershell | Out-String | Invoke-Expression
```

To load completions for every new session, add the output of the above command
to your powershell profile.


```
talosctl completion powershell [flags]
```

### Options

```
  -h, --help[=true|false]              help for powershell
      --no-descriptions[=true|false]   disable completion descriptions
```

### SEE ALSO

* [talosctl completion](#talosctl-completion)	 - Generate the autocompletion script for the specified shell

## talosctl completion zsh

Generate the autocompletion script for zsh

### Synopsis

Generate the autocompletion script for the zsh shell.

If shell completion is not already enabled in your environment you will need
to enable it.  You can execute the following once:

```
echo "autoload -U compinit; compinit" >> ~/.zshrc
```

To load completions in your current shell session:

```
source <(talosctl completion zsh)
```

To load completions for every new session, execute once:

#### Linux:

```
talosctl completion zsh > "${fpath[1]}/_talosctl"
```

#### macOS:

```
talosctl completion zsh > $(brew --prefix)/share/zsh/site-functions/_talosctl
```

You will need to start a new shell for this setup to take effect.


```
talosctl completion zsh [flags]
```

### Options

```
  -h, --help[=true|false]              help for zsh
      --no-descriptions[=true|false]   disable completion descriptions
```

### SEE ALSO

* [talosctl completion](#talosctl-completion)	 - Generate the autocompletion script for the specified shell

## talosctl completion

Generate the autocompletion script for the specified shell

### Synopsis

Generate the autocompletion script for talosctl for the specified shell.
See each sub-command's help for details on how to use the generated script.


### Options

```
  -h, --help[=true|false]   help for completion
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos
* [talosctl completion bash](#talosctl-completion-bash)	 - Generate the autocompletion script for bash
* [talosctl completion fish](#talosctl-completion-fish)	 - Generate the autocompletion script for fish
* [talosctl completion powershell](#talosctl-completion-powershell)	 - Generate the autocompletion script for powershell
* [talosctl completion zsh](#talosctl-completion-zsh)	 - Generate the autocompletion script for zsh

## talosctl config add

Add a new context

```
talosctl config add <context> [flags]
```

### Options

```
      --ca string           the path to the CA certificate
      --crt string          the path to the certificate
  -h, --help[=true|false]   help for add
      --key string          the path to the key
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl config](#talosctl-config)	 - Manage the client configuration file (talosconfig)

## talosctl config context

Set the current context

```
talosctl config context <context> [flags]
```

### Options

```
  -h, --help[=true|false]   help for context
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl config](#talosctl-config)	 - Manage the client configuration file (talosconfig)

## talosctl config contexts

List defined contexts

```
talosctl config contexts [flags]
```

### Options

```
  -h, --help[=true|false]   help for contexts
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl config](#talosctl-config)	 - Manage the client configuration file (talosconfig)

## talosctl config endpoint

Set the endpoint(s) for the current context

```
talosctl config endpoint <endpoint>... [flags]
```

### Options

```
  -h, --help[=true|false]   help for endpoint
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl config](#talosctl-config)	 - Manage the client configuration file (talosconfig)

## talosctl config info

Show information about the current context

```
talosctl config info [flags]
```

### Options

```
  -h, --help[=true|false]   help for info
  -o, --output string       output format (json|yaml|text). Default text. (default "text")
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl config](#talosctl-config)	 - Manage the client configuration file (talosconfig)

## talosctl config merge

Merge additional contexts from another client configuration file

### Synopsis

Contexts with the same name are renamed while merging configs.

```
talosctl config merge <from> [flags]
```

### Options

```
  -h, --help[=true|false]   help for merge
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl config](#talosctl-config)	 - Manage the client configuration file (talosconfig)

## talosctl config new

Generate a new client configuration file

```
talosctl config new [<path>] [flags]
```

### Options

```
      --crt-ttl duration    certificate TTL (default 8760h0m0s)
  -h, --help[=true|false]   help for new
      --roles strings       roles (default [os:admin])
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl config](#talosctl-config)	 - Manage the client configuration file (talosconfig)

## talosctl config node

Set the node(s) for the current context

```
talosctl config node <endpoint>... [flags]
```

### Options

```
  -h, --help[=true|false]   help for node
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl config](#talosctl-config)	 - Manage the client configuration file (talosconfig)

## talosctl config proxy-url

Set the proxy URL for the current context

### Synopsis

Set the proxy URL for the current context.

Supported schemes: socks5, http, https.
Use "direct" to explicitly bypass any proxy, including environment variable proxies.
Pass an empty string to clear the proxy URL.
Omit the argument to display the current proxy URL.

```
talosctl config proxy-url [url] [flags]
```

### Options

```
  -h, --help[=true|false]   help for proxy-url
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl config](#talosctl-config)	 - Manage the client configuration file (talosconfig)

## talosctl config remove

Remove contexts

```
talosctl config remove <context> [flags]
```

### Options

```
      --dry-run[=true|false]     dry run
  -h, --help[=true|false]        help for remove
  -y, --noconfirm[=true|false]   do not ask for confirmation
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl config](#talosctl-config)	 - Manage the client configuration file (talosconfig)

## talosctl config

Manage the client configuration file (talosconfig)

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for config
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos
* [talosctl config add](#talosctl-config-add)	 - Add a new context
* [talosctl config context](#talosctl-config-context)	 - Set the current context
* [talosctl config contexts](#talosctl-config-contexts)	 - List defined contexts
* [talosctl config endpoint](#talosctl-config-endpoint)	 - Set the endpoint(s) for the current context
* [talosctl config info](#talosctl-config-info)	 - Show information about the current context
* [talosctl config merge](#talosctl-config-merge)	 - Merge additional contexts from another client configuration file
* [talosctl config new](#talosctl-config-new)	 - Generate a new client configuration file
* [talosctl config node](#talosctl-config-node)	 - Set the node(s) for the current context
* [talosctl config proxy-url](#talosctl-config-proxy-url)	 - Set the proxy URL for the current context
* [talosctl config remove](#talosctl-config-remove)	 - Remove contexts

## talosctl conformance kubernetes

Run Kubernetes conformance tests

```
talosctl conformance kubernetes [flags]
```

### Options

```
  -h, --help[=true|false]   help for kubernetes
      --mode string         conformance test mode: [fast, certified, network-policy] (default "fast")
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl conformance](#talosctl-conformance)	 - Run conformance tests

## talosctl conformance

Run conformance tests

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for conformance
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos
* [talosctl conformance kubernetes](#talosctl-conformance-kubernetes)	 - Run Kubernetes conformance tests

## talosctl containers

List containers

```
talosctl containers [flags]
```

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for containers
      --namespace string           namespace to use: "system" (default, Talos service containers), "cri" for Kubernetes workloads, "taloscontainers" for containers declared via ContainerConfig (default "system")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl copy

Copy data out from the node

### Synopsis

Creates an .tar.gz archive at the node starting at <src-path> and
streams it back to the client.

If '-' is given for <local-path>, archive is written to stdout.
Otherwise archive is extracted to <local-path> which should be an empty directory or
talosctl creates a directory if <local-path> doesn't exist. Command doesn't preserve
ownership and access mode for the files in extract mode, while  streamed .tar archive
captures ownership and permission bits.

```
talosctl copy <src-path> -|<local-path> [flags]
```

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for copy
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl dashboard

Cluster dashboard with node overview, containers, logs and real-time metrics

### Synopsis

Provide a text-based UI to navigate node overview, containers, logs and real-time metrics.

Keyboard shortcuts:

 - ? - show the keyboard shortcuts of the current screen, <Esc> closes the popup
 - <F1>, <F2>, ... - switch the screen
 - h, <Left> - switch one node to the left
 - l, <Right> - switch one node to the right
 - <C-z> - pause updates


```
talosctl dashboard [flags]
```

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for dashboard
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
  -d, --update-interval duration   interval between updates (default 3s)
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl debug

Run a debug container from an image archive or reference

```
talosctl debug [<image-tar-path|image ref>] [flags]
```

### Examples

```
  # Run a debug container from a local tar archive (image will be loaded into Talos from the archive)
    talosctl debug ./debug-tools.tar --args /bin/sh

  # Run a debug container from an image reference (Talos will pull the image if not present)
    talosctl debug docker.io/library/alpine:latest --args /bin/sh
```

### Options

```
      --args strings               arguments to pass to the container
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for debug
      --namespace system           namespace to use: system (CRI containerd) or `inmem` for in-memory containerd instance (default "inmem")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl diskfree

Retrieve disk usage information for mounted volumes

### Synopsis

Reports storage and inode usage for the volumes Talos has mounted.

Only volumes backed by a filesystem of their own are listed. Directory, symlink and
overlay volumes are omitted, since their usage is already accounted for by the volume
they sit on top of.

This is a per-volume view rather than the node's full mount table: use
'talosctl mounts' to see every mount the kernel reports.

```
talosctl diskfree [volume ID] [flags]
```

### Options

```
  -b, --bytes[=true|false]         print sizes in bytes rather than in human-readable format
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for diskfree
  -i, --inodes[=true|false]        list inode information instead of block usage
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl dmesg

Retrieve kernel logs

```
talosctl dmesg [flags]
```

### Options

```
      --cert-fingerprint strings   list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -f, --follow[=true|false]        specify if the kernel log should be streamed
  -h, --help[=true|false]          help for dmesg
  -i, --insecure[=true|false]      use the insecure (encrypted with no auth) maintenance service
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --tail[=true|false]          specify if only new messages should be sent (makes sense only when combined with --follow)
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl edit

Edit Talos node machine configuration with the default editor.

### Synopsis

The edit command allows you to directly edit the machine configuration
of a Talos node using your preferred text editor.

It will open the editor defined by your TALOS_EDITOR,
or EDITOR environment variables, or fall back to 'vi' for Linux
or 'notepad' for Windows.

```
talosctl edit machineconfig [flags]
```

### Options

```
  -c, --cluster string                      cluster to connect to if a proxy endpoint is used
      --context string                      context to be used in command
      --dry-run[=true|false]                do not apply the change after editing and print the change summary instead
  -e, --endpoints strings                   override default endpoints in Talos configuration
  -h, --help[=true|false]                   help for edit
  -m, --mode auto, no-reboot, staged, try   apply config mode (default auto)
      --namespace string                    resource namespace (default is to use default namespace per resource)
  -n, --nodes strings                       target the specified nodes
      --siderov1-keys-dir string            the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string                  the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
      --timeout duration                    the config will be rolled back after specified timeout (if try mode is selected) (default 1m0s)
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl etcd alarm disarm

Disarm the etcd alarms for the node.

```
talosctl etcd alarm disarm [flags]
```

### Options

```
  -h, --help[=true|false]   help for disarm
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd alarm](#talosctl-etcd-alarm)	 - Manage etcd alarms

## talosctl etcd alarm list

List the etcd alarms for the node.

```
talosctl etcd alarm list [flags]
```

### Options

```
  -h, --help[=true|false]   help for list
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd alarm](#talosctl-etcd-alarm)	 - Manage etcd alarms

## talosctl etcd alarm

Manage etcd alarms

### Options

```
  -h, --help[=true|false]   help for alarm
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd](#talosctl-etcd)	 - Manage etcd
* [talosctl etcd alarm disarm](#talosctl-etcd-alarm-disarm)	 - Disarm the etcd alarms for the node.
* [talosctl etcd alarm list](#talosctl-etcd-alarm-list)	 - List the etcd alarms for the node.

## talosctl etcd defrag

Defragment etcd database on the node

### Synopsis

Defragmentation is a maintenance operation that releases unused space from the etcd database file.
Defragmentation is a resource heavy operation and should be performed only when necessary on a single node at a time.

```
talosctl etcd defrag [flags]
```

### Options

```
  -h, --help[=true|false]   help for defrag
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd](#talosctl-etcd)	 - Manage etcd

## talosctl etcd downgrade cancel

Cancel etcd storage system downgrade.

```
talosctl etcd downgrade cancel [flags]
```

### Options

```
  -h, --help[=true|false]   help for cancel
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd downgrade](#talosctl-etcd-downgrade)	 - Manage etcd storage system downgrades

## talosctl etcd downgrade enable

Enable etcd storage system downgrade to the specified version.

```
talosctl etcd downgrade enable <version> [flags]
```

### Options

```
  -h, --help[=true|false]   help for enable
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd downgrade](#talosctl-etcd-downgrade)	 - Manage etcd storage system downgrades

## talosctl etcd downgrade validate

Validate if the etcd storage system can be downgraded to the specified version.

```
talosctl etcd downgrade validate <version> [flags]
```

### Options

```
  -h, --help[=true|false]   help for validate
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd downgrade](#talosctl-etcd-downgrade)	 - Manage etcd storage system downgrades

## talosctl etcd downgrade

Manage etcd storage system downgrades

### Options

```
  -h, --help[=true|false]   help for downgrade
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd](#talosctl-etcd)	 - Manage etcd
* [talosctl etcd downgrade cancel](#talosctl-etcd-downgrade-cancel)	 - Cancel etcd storage system downgrade.
* [talosctl etcd downgrade enable](#talosctl-etcd-downgrade-enable)	 - Enable etcd storage system downgrade to the specified version.
* [talosctl etcd downgrade validate](#talosctl-etcd-downgrade-validate)	 - Validate if the etcd storage system can be downgraded to the specified version.

## talosctl etcd forfeit-leadership

Tell node to forfeit etcd cluster leadership

```
talosctl etcd forfeit-leadership [flags]
```

### Options

```
  -h, --help[=true|false]   help for forfeit-leadership
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd](#talosctl-etcd)	 - Manage etcd

## talosctl etcd leave

Tell nodes to leave etcd cluster

```
talosctl etcd leave [flags]
```

### Options

```
  -h, --help[=true|false]   help for leave
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd](#talosctl-etcd)	 - Manage etcd

## talosctl etcd members

Get the list of etcd cluster members

```
talosctl etcd members [flags]
```

### Options

```
  -h, --help[=true|false]   help for members
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd](#talosctl-etcd)	 - Manage etcd

## talosctl etcd remove-member

Remove the node from etcd cluster

### Synopsis

Use this command only if you want to remove a member which is in broken state.
If there is no access to the node, or the node can't access etcd to call etcd leave.
Always prefer etcd leave over this command.

```
talosctl etcd remove-member <member ID> [flags]
```

### Options

```
  -h, --help[=true|false]   help for remove-member
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd](#talosctl-etcd)	 - Manage etcd

## talosctl etcd snapshot

Stream snapshot of the etcd node to the path.

```
talosctl etcd snapshot <path> [flags]
```

### Options

```
  -h, --help[=true|false]   help for snapshot
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd](#talosctl-etcd)	 - Manage etcd

## talosctl etcd status

Get the status of etcd cluster member

### Synopsis

Returns the status of etcd member on the node, use multiple nodes to get status of all members.

```
talosctl etcd status [flags]
```

### Options

```
  -h, --help[=true|false]   help for status
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl etcd](#talosctl-etcd)	 - Manage etcd

## talosctl etcd

Manage etcd

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for etcd
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos
* [talosctl etcd alarm](#talosctl-etcd-alarm)	 - Manage etcd alarms
* [talosctl etcd defrag](#talosctl-etcd-defrag)	 - Defragment etcd database on the node
* [talosctl etcd downgrade](#talosctl-etcd-downgrade)	 - Manage etcd storage system downgrades
* [talosctl etcd forfeit-leadership](#talosctl-etcd-forfeit-leadership)	 - Tell node to forfeit etcd cluster leadership
* [talosctl etcd leave](#talosctl-etcd-leave)	 - Tell nodes to leave etcd cluster
* [talosctl etcd members](#talosctl-etcd-members)	 - Get the list of etcd cluster members
* [talosctl etcd remove-member](#talosctl-etcd-remove-member)	 - Remove the node from etcd cluster
* [talosctl etcd snapshot](#talosctl-etcd-snapshot)	 - Stream snapshot of the etcd node to the path.
* [talosctl etcd status](#talosctl-etcd-status)	 - Get the status of etcd cluster member

## talosctl events

Stream runtime events

```
talosctl events [flags]
```

### Options

```
      --actor-id string            filter events by the specified actor ID (default is no filter)
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
      --duration duration          show events for the past duration interval (one second resolution, default is to show no history)
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for events
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --since string               show events after the specified event ID (default is to show no history)
      --tail int32                 show specified number of past events (use -1 to show full history, default is to show no history)
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl gen config

Generates a set of configuration files for Talos cluster

### Synopsis

By default, the generated configuration runs Kubernetes and etcd, and the cluster
endpoint is required: it is the URL for the Kubernetes API. If you decide to use
a control plane node, common in a single node control plane setup, use port 6443 as
this is the port that the API server binds to on every control plane node. For an HA
setup, usually involving a load balancer, use the IP and port of the load balancer.

With --with-kubernetes=false, the generated configuration runs Talos without Kubernetes
and etcd, e.g. for containers or virtual machines only. The cluster endpoint is not used.

```
talosctl gen config <cluster name> [<cluster endpoint>] [flags]
```

### Options

```
      --additional-sans strings                  additional Subject-Alt-Names for the APIServer certificate
      --config-patch stringArray                 patch generated machineconfigs (applied to all node types), use @file to read a patch from file
      --config-patch-control-plane stringArray   patch generated machineconfigs (applied to 'init' and 'controlplane' types)
      --config-patch-worker stringArray          patch generated machineconfigs (applied to 'worker' type)
      --dns-domain string                        the dns domain to use for cluster (default "cluster.local")
  -h, --help[=true|false]                        help for config
      --install-disk string                      the disk to install to (default "/dev/sda")
      --install-image string                     the image used to perform an installation (default "factory.talos.dev/metal-installer/376567988ad370138ad8b2698212367b8edcb69b5fd68c80be1f2ec7d603b4ba:latest")
      --kubernetes-version string                desired kubernetes version to run (default "1.38.0")
  -o, --output string                            destination to output generated files. when multiple output types are specified, it must be a directory. for a single output type, it must either be a file path, or "-" for stdout
  -t, --output-types strings                     types of outputs to be generated. valid types are: ["controlplane" "worker" "talosconfig"] (default [controlplane,worker,talosconfig])
      --registry-mirror strings                  list of registry mirrors to use in format: <registry host>=<mirror URL>
      --talos-version string                     the desired Talos version to generate config for (backwards compatibility, e.g. v0.8)
      --version string                           the desired machine config version to generate (default "v1alpha1")
      --with-cluster-discovery[=true|false]      enable cluster discovery feature (default true)
      --with-docs[=true|false]                   renders all machine configs adding the documentation for each field (default true)
      --with-etcd[=true|false]                   generate etcd configuration; follows --with-kubernetes unless set (default true)
      --with-examples[=true|false]               renders all machine configs with the commented examples (default true)
      --with-kubernetes[=true|false]             generate Kubernetes configuration; disable to run Talos without Kubernetes (e.g. for containers or virtual machines only) (default true)
      --with-kubespan[=true|false]               enable KubeSpan feature
      --with-pqc[=true|false]                    generate post-quantum (ML-DSA) certificate authorities for the PKIs which support it (currently Talos API only)
      --with-secrets string                      use a secrets file generated using 'gen secrets'
```

### Options inherited from parent commands

```
  -f, --force[=true|false]   will overwrite existing files
```

### SEE ALSO

* [talosctl gen](#talosctl-gen)	 - Generate base secrets, machine configuration, and other files.

## talosctl gen secrets

Generates a secrets bundle file which can later be used to generate a config

```
talosctl gen secrets [flags]
```

### Options

```
      --from-controlplane-config string     use the provided controlplane Talos machine configuration as input
  -p, --from-kubernetes-pki string          use a Kubernetes PKI directory (e.g. /etc/kubernetes/pki) as input
  -h, --help[=true|false]                   help for secrets
  -t, --kubernetes-bootstrap-token string   use the provided bootstrap token as input
  -o, --output-file string                  path of the output file, or "-" for stdout (default "secrets.yaml")
      --talos-version string                the desired Talos version to generate secrets bundle for (backwards compatibility, e.g. v0.8)
      --with-etcd[=true|false]              generate etcd secrets; follows --with-kubernetes unless set (default true)
      --with-kubernetes[=true|false]        generate Kubernetes secrets; disable to run Talos without Kubernetes (e.g. for containers or virtual machines only) (default true)
      --with-pqc[=true|false]               generate post-quantum (ML-DSA) certificate authorities for the PKIs which support it (currently Talos API only)
```

### Options inherited from parent commands

```
  -f, --force[=true|false]   will overwrite existing files
```

### SEE ALSO

* [talosctl gen](#talosctl-gen)	 - Generate base secrets, machine configuration, and other files.

## talosctl gen secureboot database

Generates a UEFI database to enroll the signing certificate

```
talosctl gen secureboot database [flags]
```

### Options

```
      --enrolled-certificate string                  path to the certificate to enroll (default "_out/uki-signing-cert.pem")
  -h, --help[=true|false]                            help for database
      --include-well-known-uefi-certs[=true|false]   include well-known UEFI (Microsoft) certificates in the database
      --signing-certificate string                   path to the certificate used to sign the database (default "_out/uki-signing-cert.pem")
      --signing-key string                           path to the key used to sign the database (default "_out/uki-signing-key.pem")
```

### Options inherited from parent commands

```
  -f, --force[=true|false]   will overwrite existing files
  -o, --output string        path to the directory storing the generated files (default "_out")
```

### SEE ALSO

* [talosctl gen secureboot](#talosctl-gen-secureboot)	 - Generates secrets for the SecureBoot process

## talosctl gen secureboot pcr

Generates a key which is used to sign TPM PCR values

```
talosctl gen secureboot pcr [flags]
```

### Options

```
  -h, --help[=true|false]   help for pcr
```

### Options inherited from parent commands

```
  -f, --force[=true|false]   will overwrite existing files
  -o, --output string        path to the directory storing the generated files (default "_out")
```

### SEE ALSO

* [talosctl gen secureboot](#talosctl-gen-secureboot)	 - Generates secrets for the SecureBoot process

## talosctl gen secureboot uki

Generates a certificate which is used to sign boot assets (UKI)

```
talosctl gen secureboot uki [flags]
```

### Options

```
      --common-name string   common name for the certificate (default "Test UKI Signing Key")
  -h, --help[=true|false]    help for uki
```

### Options inherited from parent commands

```
  -f, --force[=true|false]   will overwrite existing files
  -o, --output string        path to the directory storing the generated files (default "_out")
```

### SEE ALSO

* [talosctl gen secureboot](#talosctl-gen-secureboot)	 - Generates secrets for the SecureBoot process

## talosctl gen secureboot

Generates secrets for the SecureBoot process

### Options

```
  -h, --help[=true|false]   help for secureboot
  -o, --output string       path to the directory storing the generated files (default "_out")
```

### Options inherited from parent commands

```
  -f, --force[=true|false]   will overwrite existing files
```

### SEE ALSO

* [talosctl gen](#talosctl-gen)	 - Generate base secrets, machine configuration, and other files.
* [talosctl gen secureboot database](#talosctl-gen-secureboot-database)	 - Generates a UEFI database to enroll the signing certificate
* [talosctl gen secureboot pcr](#talosctl-gen-secureboot-pcr)	 - Generates a key which is used to sign TPM PCR values
* [talosctl gen secureboot uki](#talosctl-gen-secureboot-uki)	 - Generates a certificate which is used to sign boot assets (UKI)

## talosctl gen

Generate base secrets, machine configuration, and other files.

### Options

```
  -f, --force[=true|false]   will overwrite existing files
  -h, --help[=true|false]    help for gen
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos
* [talosctl gen config](#talosctl-gen-config)	 - Generates a set of configuration files for Talos cluster
* [talosctl gen secrets](#talosctl-gen-secrets)	 - Generates a secrets bundle file which can later be used to generate a config
* [talosctl gen secureboot](#talosctl-gen-secureboot)	 - Generates secrets for the SecureBoot process

## talosctl get

Get a specific resource or list of resources (use 'talosctl get rd' to see all available resource types).

### Synopsis

Similar to 'kubectl get', 'talosctl get' returns a set of resources from the OS.
To get a list of all available resource definitions, issue 'talosctl get rd'

```
talosctl get <type> [<id>] [flags]
```

### Options

```
      --cert-fingerprint strings   list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for get
  -i, --insecure[=true|false]      use the insecure (encrypted with no auth) maintenance service
      --namespace string           resource namespace (default is to use default namespace per resource)
  -n, --nodes strings              target the specified nodes
  -o, --output string              output mode (json, table, yaml, jsonpath) (default "table")
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
  -w, --watch[=true|false]         watch resource changes
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl health

Check cluster health

```
talosctl health [flags]
```

### Options

```
  -c, --cluster string                cluster to connect to if a proxy endpoint is used
      --context string                context to be used in command
      --control-plane-nodes strings   specify IPs of control plane nodes
  -e, --endpoints strings             override default endpoints in Talos configuration
  -h, --help[=true|false]             help for health
      --init-node string              specify IPs of init node
      --k8s-endpoint string           use endpoint instead of kubeconfig default
  -n, --nodes strings                 target the specified nodes
      --run-e2e[=true|false]          run Kubernetes e2e test
      --server[=true|false]           run server-side check (default true)
      --siderov1-keys-dir string      the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string            the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
      --wait-timeout duration         timeout to wait for the cluster to be ready (default 20m0s)
      --worker-nodes strings          specify IPs of worker nodes
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl hypervisor console

Attach to a virtual machine's live serial console

### Synopsis

Attach to a VM's live serial console from a Unix client (Windows is not supported). Requires Admin access and exactly one target node. Press Ctrl-] to detach without stopping the VM. Ctrl-C is forwarded to the guest. This does not replay previous console output.

```
talosctl hypervisor console <vm-name> [flags]
```

### Options

```
  -h, --help[=true|false]   help for console
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl hypervisor](#talosctl-hypervisor)	 - Manage the Talos hypervisor

## talosctl hypervisor content-library delete

Delete an alias or a SHA-256 object from a content library

### Synopsis

A filename removes only that alias and retains the immutable object.
A sha256:<hex> target explicitly removes the stored object. If any symlinks refer
to it, deletion fails without changing them. Use --force to remove all of those
symlinks before removing the object. Pool-owned copies are not affected.

```
talosctl hypervisor content-library delete <library_id> <name|sha256:digest> [flags]
```

### Options

```
      --force[=true|false]   remove all symlinks to the selected SHA-256 object before deleting it
  -h, --help[=true|false]    help for delete
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl hypervisor content-library](#talosctl-hypervisor-content-library)	 - Manage the contents of content libraries

## talosctl hypervisor content-library list

List SHA256 objects and their attached names

```
talosctl hypervisor content-library list <library_id> [flags]
```

### Options

```
  -h, --help[=true|false]   help for list
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl hypervisor content-library](#talosctl-hypervisor-content-library)	 - Manage the contents of content libraries

## talosctl hypervisor content-library upload

Upload a file to a content library

### Synopsis

Uploads a local file as an immutable SHA-256 object and creates a name for it.
An existing name is never overwritten, even when its contents are identical.
Choose a new name, or explicitly delete an unused name before reusing it.

If '-' is given for <filename>, the contents are read from stdin, and --name is required
to say what the file should be called within the library.

With --digest, the node verifies what it received before storing it, and refuses the
upload unless the contents hash to the digest given.

```
talosctl hypervisor content-library upload <library_id> <filename> [flags]
```

### Options

```
      --digest string       expected digest of the contents as sha256:<hex>; the upload is refused unless the contents match it
  -h, --help[=true|false]   help for upload
      --name string         new name within the library (defaults to the base name of <filename>)
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl hypervisor content-library](#talosctl-hypervisor-content-library)	 - Manage the contents of content libraries

## talosctl hypervisor content-library

Manage the contents of content libraries

### Synopsis

Content libraries store immutable SHA-256 objects under objects/sha256/<hex>.
Names at the library root are create-only symlinks. Identical uploads share one object.
Libraries are declared with ContentLibraryConfig.

Deleting a name retains its object, including retired cloud-init seed contents.
There is no automatic garbage collection.

### Options

```
  -h, --help[=true|false]   help for content-library
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl hypervisor](#talosctl-hypervisor)	 - Manage the Talos hypervisor
* [talosctl hypervisor content-library delete](#talosctl-hypervisor-content-library-delete)	 - Delete an alias or a SHA-256 object from a content library
* [talosctl hypervisor content-library list](#talosctl-hypervisor-content-library-list)	 - List SHA256 objects and their attached names
* [talosctl hypervisor content-library upload](#talosctl-hypervisor-content-library-upload)	 - Upload a file to a content library

## talosctl hypervisor reboot

Reboot a running virtual machine

### Synopsis

Restarts the guest of a running virtual machine. The machine configuration is not affected.

```
talosctl hypervisor reboot <vm-name> [flags]
```

### Options

```
      --graceful[=true|false]   ask the guest to restart itself; --graceful=false destroys the domain instead (default true)
  -h, --help[=true|false]       help for reboot
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl hypervisor](#talosctl-hypervisor)	 - Manage the Talos hypervisor

## talosctl hypervisor screenshot

Capture the display of a virtual machine

### Synopsis

Captures the current display of a running virtual machine and writes it as a PNG image.

The image is at the guest's native resolution, unless --max-width or --max-height is set:
then it is scaled down on the node to fit, keeping its aspect ratio. It is never enlarged.

```
talosctl hypervisor screenshot <vm-name> [flags]
```

### Options

```
  -f, --force[=true|false]   overwrite the output file if it already exists
  -h, --help[=true|false]    help for screenshot
      --max-height uint32    scale the image down to at most this height in pixels, keeping its aspect ratio (0 for no bound)
      --max-width uint32     scale the image down to at most this width in pixels, keeping its aspect ratio (0 for no bound)
  -o, --output string        output file path (defaults to <vm-name>.png)
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl hypervisor](#talosctl-hypervisor)	 - Manage the Talos hypervisor

## talosctl hypervisor start

Start a virtual machine

### Synopsis

Overrides the power state of the virtual machine to running until the node reboots. The machine configuration is not affected.

```
talosctl hypervisor start <vm-name> [flags]
```

### Options

```
  -h, --help[=true|false]   help for start
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl hypervisor](#talosctl-hypervisor)	 - Manage the Talos hypervisor

## talosctl hypervisor stop

Stop a virtual machine

### Synopsis

Overrides the power state of the virtual machine to stopped until the node reboots. The machine configuration is not affected.

```
talosctl hypervisor stop <vm-name> [flags]
```

### Options

```
      --graceful[=true|false]   ask the guest to power itself off; --graceful=false destroys the domain instead (default true)
  -h, --help[=true|false]       help for stop
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl hypervisor](#talosctl-hypervisor)	 - Manage the Talos hypervisor

## talosctl hypervisor storage-pool delete

Delete a volume from a storage pool

```
talosctl hypervisor storage-pool delete <pool_id> <name> [flags]
```

### Options

```
  -h, --help[=true|false]   help for delete
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl hypervisor storage-pool](#talosctl-hypervisor-storage-pool)	 - Manage volumes in storage pools

## talosctl hypervisor storage-pool list

List volumes in a storage pool

```
talosctl hypervisor storage-pool list <pool_id> [flags]
```

### Options

```
  -h, --help[=true|false]   help for list
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl hypervisor storage-pool](#talosctl-hypervisor-storage-pool)	 - Manage volumes in storage pools

## talosctl hypervisor storage-pool

Manage volumes in storage pools

### Options

```
  -h, --help[=true|false]   help for storage-pool
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl hypervisor](#talosctl-hypervisor)	 - Manage the Talos hypervisor
* [talosctl hypervisor storage-pool delete](#talosctl-hypervisor-storage-pool-delete)	 - Delete a volume from a storage pool
* [talosctl hypervisor storage-pool list](#talosctl-hypervisor-storage-pool-list)	 - List volumes in a storage pool

## talosctl hypervisor vnc

Expose a virtual machine's VNC console on a local TCP port

### Synopsis

Expose a VM's VNC console on IPv4 loopback. Requires Admin access and exactly one target node. Connect your VNC viewer to the printed TCP endpoint (not a VNC display number). Local processes that can connect to this port gain access to the guest console. Only one viewer may connect at a time. The listener stays open for reconnects until Ctrl-C; no viewer is launched automatically.

```
talosctl hypervisor vnc <vm-name> [flags]
```

### Options

```
  -h, --help[=true|false]   help for vnc
      --port int            Local loopback TCP port (0 selects an available port)
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl hypervisor](#talosctl-hypervisor)	 - Manage the Talos hypervisor

## talosctl hypervisor

Manage the Talos hypervisor

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for hypervisor
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos
* [talosctl hypervisor console](#talosctl-hypervisor-console)	 - Attach to a virtual machine's live serial console
* [talosctl hypervisor content-library](#talosctl-hypervisor-content-library)	 - Manage the contents of content libraries
* [talosctl hypervisor reboot](#talosctl-hypervisor-reboot)	 - Reboot a running virtual machine
* [talosctl hypervisor screenshot](#talosctl-hypervisor-screenshot)	 - Capture the display of a virtual machine
* [talosctl hypervisor start](#talosctl-hypervisor-start)	 - Start a virtual machine
* [talosctl hypervisor stop](#talosctl-hypervisor-stop)	 - Stop a virtual machine
* [talosctl hypervisor storage-pool](#talosctl-hypervisor-storage-pool)	 - Manage volumes in storage pools
* [talosctl hypervisor vnc](#talosctl-hypervisor-vnc)	 - Expose a virtual machine's VNC console on a local TCP port

## talosctl image cache-cert-gen

Generate TLS certificates and CA patch required for securing image cache to Talos communication

### Synopsis

Generate TLS certificates and CA patch required for securing image cache to Talos communication

```
talosctl image cache-cert-gen [flags]
```

### Options

```
      --advertised-address ipSlice   The addresses to advertise. (default [])
      --advertised-name strings      The DNS names to advertise.
  -h, --help[=true|false]            help for cache-cert-gen
      --tls-ca-file string           TLS certificate authority file (default "ca.crt")
      --tls-cert-file string         TLS certificate file to use for serving (default "tls.crt")
      --tls-key-file string          TLS key file to use for serving (default "tls.key")
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
      --namespace string           namespace to use: "system" (etcd and kubelet images), "cri" for all Kubernetes workloads, "inmem" for in-memory containerd instance, "taloscontainers" for containers declared via ContainerConfig (default "cri")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl image](#talosctl-image)	 - Manage container images

## talosctl image cache-create

Create a cache of images in OCI format into a directory

### Synopsis

Create a cache of images in OCI format into a directory

```
talosctl image cache-create [flags]
```

### Examples

```
talosctl images cache-create --images=ghcr.io/siderolabs/kubelet:v1.38.0 --image-cache-path=/tmp/talos-image-cache

Alternatively, stdin can be piped to the command:
talosctl images default | talosctl images cache-create --image-cache-path=/tmp/talos-image-cache --images=-

```

### Options

```
      --cosign-signatures[=true|false]   pull and cache cosign signatures for images (default true)
      --force[=true|false]               force overwrite of existing image cache
  -h, --help[=true|false]                help for cache-create
      --image-cache-path string          directory to save the image cache in OCI format
      --image-layer-cache-path string    directory to save the image layer cache
      --images strings                   images to cache
      --insecure[=true|false]            allow insecure registries
      --layout string                    Specifies the cache layout format: "oci" for an OCI image layout directory, or "flat" for a registry-like flat file structure (default "oci")
      --platform strings                 platform(s) to cache (e.g. linux/amd64,linux/arm64), or "all" to cache every platform in the image index (default [linux/amd64])
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
      --namespace string           namespace to use: "system" (etcd and kubelet images), "cri" for all Kubernetes workloads, "inmem" for in-memory containerd instance, "taloscontainers" for containers declared via ContainerConfig (default "cri")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl image](#talosctl-image)	 - Manage container images

## talosctl image cache-serve

Serve an OCI image cache directory over HTTP(S) as a container registry

### Synopsis

Serve an OCI image cache directory over HTTP(S) as a container registry

```
talosctl image cache-serve [flags]
```

### Options

```
      --address string            address to serve the registry on (default "127.0.0.1:3172")
  -h, --help[=true|false]         help for cache-serve
      --image-cache-path string   directory to save the image cache in flat format
      --mirror strings            list of registry mirrors to add to the Talos config patch (default [docker.io,ghcr.io,registry.k8s.io])
      --tls-cert-file string      TLS certificate file to use for serving
      --tls-key-file string       TLS key file to use for serving
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
      --namespace string           namespace to use: "system" (etcd and kubelet images), "cri" for all Kubernetes workloads, "inmem" for in-memory containerd instance, "taloscontainers" for containers declared via ContainerConfig (default "cri")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl image](#talosctl-image)	 - Manage container images

## talosctl image k8s-bundle

List the default Kubernetes images used by Talos

```
talosctl image k8s-bundle [flags]
```

### Options

```
      --coredns-version semver                 CoreDNS semantic version (default v1.15.0)
      --etcd-version semver                    ETCD semantic version (default v3.7.5)
      --flannel-version semver                 Flannel CNI semantic version (default v0.29.0)
  -h, --help[=true|false]                      help for k8s-bundle
      --k8s-version semver                     Kubernetes semantic version (default v1.38.0)
      --kube-network-policies-version semver   kube-network-policies semantic version (default v1.1.3)
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
      --namespace string           namespace to use: "system" (etcd and kubelet images), "cri" for all Kubernetes workloads, "inmem" for in-memory containerd instance, "taloscontainers" for containers declared via ContainerConfig (default "cri")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl image](#talosctl-image)	 - Manage container images

## talosctl image list

List images in the machine's container runtime

```
talosctl image list [flags]
```

### Options

```
  -h, --help[=true|false]   help for list
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
      --namespace string           namespace to use: "system" (etcd and kubelet images), "cri" for all Kubernetes workloads, "inmem" for in-memory containerd instance, "taloscontainers" for containers declared via ContainerConfig (default "cri")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl image](#talosctl-image)	 - Manage container images

## talosctl image pull

Pull an image into the machine's container runtime

```
talosctl image pull <image> [flags]
```

### Options

```
  -h, --help[=true|false]   help for pull
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
      --namespace string           namespace to use: "system" (etcd and kubelet images), "cri" for all Kubernetes workloads, "inmem" for in-memory containerd instance, "taloscontainers" for containers declared via ContainerConfig (default "cri")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl image](#talosctl-image)	 - Manage container images

## talosctl image remove

Remove an image from the machine's container runtime

```
talosctl image remove <image> [flags]
```

### Options

```
  -h, --help[=true|false]   help for remove
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
      --namespace string           namespace to use: "system" (etcd and kubelet images), "cri" for all Kubernetes workloads, "inmem" for in-memory containerd instance, "taloscontainers" for containers declared via ContainerConfig (default "cri")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl image](#talosctl-image)	 - Manage container images

## talosctl image talos-bundle

List the default system images and extensions used for Talos

```
talosctl image talos-bundle [talos-version] [flags]
```

### Options

```
      --extensions[=true|false]   Include images that belong to Talos extensions (default true)
  -h, --help[=true|false]         help for talos-bundle
      --overlays[=true|false]     Include images that belong to Talos overlays (default true)
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
      --namespace string           namespace to use: "system" (etcd and kubelet images), "cri" for all Kubernetes workloads, "inmem" for in-memory containerd instance, "taloscontainers" for containers declared via ContainerConfig (default "cri")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl image](#talosctl-image)	 - Manage container images

## talosctl image

Manage container images

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for image
      --namespace string           namespace to use: "system" (etcd and kubelet images), "cri" for all Kubernetes workloads, "inmem" for in-memory containerd instance, "taloscontainers" for containers declared via ContainerConfig (default "cri")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos
* [talosctl image cache-cert-gen](#talosctl-image-cache-cert-gen)	 - Generate TLS certificates and CA patch required for securing image cache to Talos communication
* [talosctl image cache-create](#talosctl-image-cache-create)	 - Create a cache of images in OCI format into a directory
* [talosctl image cache-serve](#talosctl-image-cache-serve)	 - Serve an OCI image cache directory over HTTP(S) as a container registry
* [talosctl image k8s-bundle](#talosctl-image-k8s-bundle)	 - List the default Kubernetes images used by Talos
* [talosctl image list](#talosctl-image-list)	 - List images in the machine's container runtime
* [talosctl image pull](#talosctl-image-pull)	 - Pull an image into the machine's container runtime
* [talosctl image remove](#talosctl-image-remove)	 - Remove an image from the machine's container runtime
* [talosctl image talos-bundle](#talosctl-image-talos-bundle)	 - List the default system images and extensions used for Talos

## talosctl inject serviceaccount

Inject Talos API ServiceAccount into Kubernetes manifests

```
talosctl inject serviceaccount [--roles='<ROLE_1>,<ROLE_2>'] -f <manifest.yaml> [flags]
```

### Examples

```
talosctl inject serviceaccount --roles="os:admin" -f deployment.yaml > deployment-injected.yaml

Alternatively, stdin can be piped to the command:
cat deployment.yaml | talosctl inject serviceaccount --roles="os:admin" -f - > deployment-injected.yaml

```

### Options

```
  -f, --file string         file with Kubernetes manifests to be injected with ServiceAccount
  -h, --help[=true|false]   help for serviceaccount
  -r, --roles strings       roles to add to the generated ServiceAccount manifests (default [os:reader])
```

### SEE ALSO

* [talosctl inject](#talosctl-inject)	 - Inject Talos API resources into Kubernetes manifests

## talosctl inject

Inject Talos API resources into Kubernetes manifests

### Options

```
  -h, --help[=true|false]   help for inject
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos
* [talosctl inject serviceaccount](#talosctl-inject-serviceaccount)	 - Inject Talos API ServiceAccount into Kubernetes manifests

## talosctl inspect dependencies

Inspect controller-resource dependencies as graphviz graph.

### Synopsis

Inspect controller-resource dependencies as graphviz graph.

Pipe the output of the command through the "dot" program (part of graphviz package)
to render the graph:

    talosctl inspect dependencies | dot -Tpng > graph.png


```
talosctl inspect dependencies [flags]
```

### Options

```
  -h, --help[=true|false]             help for dependencies
      --with-resources[=true|false]   display live resource information with dependencies
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl inspect](#talosctl-inspect)	 - Inspect internals of Talos

## talosctl inspect

Inspect internals of Talos

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for inspect
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos
* [talosctl inspect dependencies](#talosctl-inspect-dependencies)	 - Inspect controller-resource dependencies as graphviz graph.

## talosctl kubeconfig

Download the admin kubeconfig from the node

### Synopsis

Download the admin kubeconfig from the node.
If merge flag is true, config will be merged with ~/.kube/config or [local-path] if specified.
Otherwise, kubeconfig will be written to PWD or [local-path] if specified.

If merge flag is false and [local-path] is "-", config will be written to stdout.

```
talosctl kubeconfig [local-path] [flags]
```

### Options

```
  -c, --cluster string              cluster to connect to if a proxy endpoint is used
      --context string              context to be used in command
  -e, --endpoints strings           override default endpoints in Talos configuration
  -f, --force[=true|false]          Force overwrite of kubeconfig if already present, force overwrite on kubeconfig merge
      --force-context-name string   Force context name for kubeconfig merge
  -h, --help[=true|false]           help for kubeconfig
  -m, --merge[=true|false]          Merge with existing kubeconfig (default true)
  -n, --nodes strings               target the specified nodes
      --siderov1-keys-dir string    the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string          the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl list

Retrieve a directory listing

```
talosctl list [path] [flags]
```

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -d, --depth int32                maximum recursion depth (default 1)
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for list
  -H, --humanize[=true|false]      humanize size and time in the output
  -l, --long[=true|false]          display additional file details
  -n, --nodes strings              target the specified nodes
  -r, --recurse[=true|false]       recurse into subdirectories
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
  -t, --type strings               filter by specified types:
                                   f	regular file
                                   d	directory
                                   l, L	symbolic link
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl logs

Retrieve service, container, or VM serial logs

### Synopsis

Select container, VM, or service logs with --kind. Omitting --kind preserves legacy service/container routing. VM serial history uses --kind=vm with a raw VM name and requires Admin access and one target node. Tail reads only the active file; follow drains it and follows replacements after rotation. VM output is safely rendered as a byte stream, including unterminated prompts; it does not attach to the live console.

```
talosctl logs <name> [flags]
```

### Options

```
      --cert-fingerprint strings   list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -f, --follow[=true|false]        specify if the logs should be streamed
  -h, --help[=true|false]          help for logs
  -i, --insecure[=true|false]      use the insecure (encrypted with no auth) maintenance service
      --kind string                log source kind: container, vm, or service (default: legacy routing)
      --namespace string           namespace to use: "system" (default, Talos service containers), "cri" for Kubernetes workloads, "taloscontainers" for containers declared via ContainerConfig (default "system")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --tail int32                 lines of log file to display (default is to show from the beginning) (default -1)
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl machineconfig gen

Generates a set of configuration files for Talos cluster

### Synopsis

By default, the generated configuration runs Kubernetes and etcd, and the cluster
endpoint is required: it is the URL for the Kubernetes API. If you decide to use
a control plane node, common in a single node control plane setup, use port 6443 as
this is the port that the API server binds to on every control plane node. For an HA
setup, usually involving a load balancer, use the IP and port of the load balancer.

With --with-kubernetes=false, the generated configuration runs Talos without Kubernetes
and etcd, e.g. for containers or virtual machines only. The cluster endpoint is not used.

```
talosctl machineconfig gen <cluster name> [<cluster endpoint>] [flags]
```

### Options

```
      --additional-sans strings                  additional Subject-Alt-Names for the APIServer certificate
      --config-patch stringArray                 patch generated machineconfigs (applied to all node types), use @file to read a patch from file
      --config-patch-control-plane stringArray   patch generated machineconfigs (applied to 'init' and 'controlplane' types)
      --config-patch-worker stringArray          patch generated machineconfigs (applied to 'worker' type)
      --dns-domain string                        the dns domain to use for cluster (default "cluster.local")
  -f, --force[=true|false]                       will overwrite existing files
  -h, --help[=true|false]                        help for gen
      --install-disk string                      the disk to install to (default "/dev/sda")
      --install-image string                     the image used to perform an installation (default "factory.talos.dev/metal-installer/376567988ad370138ad8b2698212367b8edcb69b5fd68c80be1f2ec7d603b4ba:latest")
      --kubernetes-version string                desired kubernetes version to run (default "1.38.0")
  -o, --output string                            destination to output generated files. when multiple output types are specified, it must be a directory. for a single output type, it must either be a file path, or "-" for stdout
  -t, --output-types strings                     types of outputs to be generated. valid types are: ["controlplane" "worker" "talosconfig"] (default [controlplane,worker,talosconfig])
      --registry-mirror strings                  list of registry mirrors to use in format: <registry host>=<mirror URL>
      --talos-version string                     the desired Talos version to generate config for (backwards compatibility, e.g. v0.8)
      --version string                           the desired machine config version to generate (default "v1alpha1")
      --with-cluster-discovery[=true|false]      enable cluster discovery feature (default true)
      --with-docs[=true|false]                   renders all machine configs adding the documentation for each field (default true)
      --with-etcd[=true|false]                   generate etcd configuration; follows --with-kubernetes unless set (default true)
      --with-examples[=true|false]               renders all machine configs with the commented examples (default true)
      --with-kubernetes[=true|false]             generate Kubernetes configuration; disable to run Talos without Kubernetes (e.g. for containers or virtual machines only) (default true)
      --with-kubespan[=true|false]               enable KubeSpan feature
      --with-pqc[=true|false]                    generate post-quantum (ML-DSA) certificate authorities for the PKIs which support it (currently Talos API only)
      --with-secrets string                      use a secrets file generated using 'gen secrets'
```

### SEE ALSO

* [talosctl machineconfig](#talosctl-machineconfig)	 - Machine config related commands

## talosctl machineconfig patch

Patch a machine config

```
talosctl machineconfig patch <machineconfig-file> [flags]
```

### Options

```
  -h, --help[=true|false]   help for patch
  -o, --output string       output destination. if not specified, output will be printed to stdout
  -p, --patch stringArray   patch generated machineconfigs (applied to all node types), use @file to read a patch from file
```

### SEE ALSO

* [talosctl machineconfig](#talosctl-machineconfig)	 - Machine config related commands

## talosctl machineconfig

Machine config related commands

### Options

```
  -h, --help[=true|false]   help for machineconfig
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos
* [talosctl machineconfig gen](#talosctl-machineconfig-gen)	 - Generates a set of configuration files for Talos cluster
* [talosctl machineconfig patch](#talosctl-machineconfig-patch)	 - Patch a machine config

## talosctl memory

Show memory usage

```
talosctl memory [flags]
```

### Options

```
      --cert-fingerprint strings   list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for memory
  -i, --insecure[=true|false]      use the insecure (encrypted with no auth) maintenance service
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
  -v, --verbose[=true|false]       display extended memory statistics
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl meta delete

Delete a key from the META partition.

```
talosctl meta delete key [flags]
```

### Options

```
  -h, --help[=true|false]   help for delete
```

### Options inherited from parent commands

```
      --cert-fingerprint strings   list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -i, --insecure[=true|false]      use the insecure (encrypted with no auth) maintenance service
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl meta](#talosctl-meta)	 - Write and delete keys in the META partition

## talosctl meta write

Write a key-value pair to the META partition.

```
talosctl meta write key value [flags]
```

### Options

```
  -h, --help[=true|false]   help for write
```

### Options inherited from parent commands

```
      --cert-fingerprint strings   list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -i, --insecure[=true|false]      use the insecure (encrypted with no auth) maintenance service
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl meta](#talosctl-meta)	 - Write and delete keys in the META partition

## talosctl meta

Write and delete keys in the META partition

### Options

```
      --cert-fingerprint strings   list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for meta
  -i, --insecure[=true|false]      use the insecure (encrypted with no auth) maintenance service
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos
* [talosctl meta delete](#talosctl-meta-delete)	 - Delete a key from the META partition.
* [talosctl meta write](#talosctl-meta-write)	 - Write a key-value pair to the META partition.

## talosctl mounts

List mounts

```
talosctl mounts [flags]
```

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for mounts
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl netstat

Show network connections and sockets

### Synopsis

Show network connections and sockets.

You can pass an optional argument to view a specific pod's connections.
To do this, format the argument as "namespace/pod".
Note that only pods with a pod network namespace are allowed.
If you don't pass an argument, the command will show host connections.

```
talosctl netstat [flags]
```

### Options

```
  -a, --all[=true|false]           display all sockets states (default: connected)
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -x, --extend[=true|false]        show detailed socket information
  -h, --help[=true|false]          help for netstat
  -4, --ipv4[=true|false]          display only ipv4 sockets
  -6, --ipv6[=true|false]          display only ipv6 sockets
  -l, --listening[=true|false]     display listening server sockets
  -n, --nodes strings              target the specified nodes
  -k, --pods[=true|false]          show sockets used by Kubernetes pods
  -p, --programs[=true|false]      show process using socket
  -w, --raw[=true|false]           display only RAW sockets
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
  -t, --tcp[=true|false]           display only TCP sockets
  -o, --timers[=true|false]        display timers
  -u, --udp[=true|false]           display only UDP sockets
  -U, --udplite[=true|false]       display only UDPLite sockets
  -v, --verbose[=true|false]       display sockets of all supported transport protocols
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl patch

Patch machine configuration of a Talos node with a local patch.

```
talosctl patch machineconfig [flags]
```

### Options

```
  -c, --cluster string                      cluster to connect to if a proxy endpoint is used
      --context string                      context to be used in command
      --dry-run[=true|false]                print the change summary and patch preview without applying the changes
  -e, --endpoints strings                   override default endpoints in Talos configuration
  -h, --help[=true|false]                   help for patch
  -m, --mode auto, no-reboot, staged, try   apply config mode (default auto)
      --namespace string                    resource namespace (default is to use default namespace per resource)
  -n, --nodes strings                       target the specified nodes
  -p, --patch stringArray                   the patch to be applied to the resource file, use @file to read a patch from file.
      --patch-file string                   a file containing a patch to be applied to the resource.
      --siderov1-keys-dir string            the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string                  the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
      --timeout duration                    the config will be rolled back after specified timeout (if try mode is selected) (default 1m0s)
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl pcap

Capture the network packets from the node.

### Synopsis

The command launches packet capture on the node and streams back the packets as raw pcap file.

```
talosctl pcap [flags]
```

### Examples

```
Default behavior is to decode the packets with internal decoder to stdout:

    talosctl pcap -i eth0

Raw pcap file can be saved with `--output` flag:

    talosctl pcap -i eth0 --output eth0.pcap

Output can be piped to tcpdump:

    talosctl pcap -i eth0 -o - | tcpdump -vvv -r -

BPF filter can be applied, but it has to compiled to BPF instructions first using tcpdump.
Correct link type should be specified for the tcpdump: EN10MB for Ethernet links and RAW
for e.g. Wireguard tunnels:

    talosctl pcap -i eth0 --bpf-filter "$(tcpdump -dd -y EN10MB 'tcp and dst port 80')"

    talosctl pcap -i kubespan --bpf-filter "$(tcpdump -dd -y RAW 'port 50000')"

As packet capture is transmitted over the network, it is recommended to filter out the Talos API traffic,
e.g. by excluding packets with the port 50000.
   
```

### Options

```
      --bpf-filter string          bpf filter to apply, tcpdump -dd format
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
      --duration duration          duration of the capture
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for pcap
  -i, --interface string           interface name to capture packets on (default "eth0")
  -n, --nodes strings              target the specified nodes
  -o, --output string              if not set, decode packets to stdout; if set write raw pcap data to a file, use '-' for stdout
      --promiscuous[=true|false]   put interface into promiscuous mode
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl processes

List running processes

```
talosctl processes [flags]
```

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for processes
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
  -s, --sort string                Column to sort output by. [rss|cpu] (default "rss")
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl read

Read a file on the machine

```
talosctl read <path> [flags]
```

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for read
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl reboot

Reboot a node

```
talosctl reboot [flags]
```

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
      --debug[=true|false]         debug operation from kernel logs. --wait is set to true when this flag is set
      --drain[=true|false]         drain the Kubernetes node before rebooting (cordon + evict pods)
      --drain-timeout duration     timeout for draining the Kubernetes node (default 5m0s)
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for reboot
  -m, --mode string                select the reboot mode during upgrade. Mode "powercycle" bypasses kexec. Values: [default force powercycle] (default "default")
  -n, --nodes strings              target the specified nodes
      --progress string            output mode for upgrade progress. Values: [auto plain] (default "auto")
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
      --timeout duration           time to wait for the operation is complete if --debug or --wait is set (default 30m0s)
      --wait[=true|false]          wait for the operation to complete, tracking its progress. always set to true when --debug is set (default true)
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl remote-provision-launch

Run the remote QEMU provisioner gRPC server

### Synopsis

Long-running gRPC daemon that wraps the in-process QEMU provisioner
so 'talosctl cluster create --remote-endpoint=...' can delegate to it.

The host must provide the full QEMU provisioner toolchain on PATH —
qemu-system-{amd64,arm64}, qemu-img, swtpm, virtiofsd, mkisofs — plus
OVMF firmware and access to /dev/kvm, /dev/net/tun and /dev/vhost-net.

Operators packaging their own image can layer talosctl on top of a
toolchain base, e.g.:

  FROM ghcr.io/siderolabs/build-container:<tag>
  COPY --from=ghcr.io/siderolabs/talosctl:<tag> /talosctl /usr/local/bin/talosctl
  ENTRYPOINT ["/usr/local/bin/talosctl", "remote-provision-launch"]


```
talosctl remote-provision-launch [flags]
```

### Options

```
  -h, --help[=true|false]   help for remote-provision-launch
      --listen string       address to listen on for gRPC (default "0.0.0.0:50100")
      --state-dir string    directory for per-cluster state and artifact cache (default "/var/lib/talos-remote-provision")
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl reset

Reset a node

```
talosctl reset [flags]
```

### Options

```
  -c, --cluster string                           cluster to connect to if a proxy endpoint is used
      --context string                           context to be used in command
      --debug[=true|false]                       debug operation from kernel logs. --wait is set to true when this flag is set
  -e, --endpoints strings                        override default endpoints in Talos configuration
      --graceful[=true|false]                    if true, attempt to cordon/drain node and leave etcd (if applicable) (default true)
  -h, --help[=true|false]                        help for reset
  -n, --nodes strings                            target the specified nodes
      --reboot[=true|false]                      if true, reboot the node after resetting instead of shutting down
      --siderov1-keys-dir string                 the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --system-labels-to-wipe strings            if set, just wipe selected system disk partitions by label but keep other partitions intact
      --talosconfig string                       the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
      --timeout duration                         time to wait for the operation is complete if --debug or --wait is set (default 30m0s)
      --user-disks-to-wipe strings               if set, wipes defined devices in the list
      --wait[=true|false]                        wait for the operation to complete, tracking its progress. always set to true when --debug is set (default true)
      --wipe-mode all, system-disk, user-disks   disk reset mode (default all)
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl restart

Restart a process

```
talosctl restart <id> [flags]
```

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for restart
      --namespace string           namespace to use: "system" (default, Talos service containers), "cri" for Kubernetes workloads, "taloscontainers" for containers declared via ContainerConfig (default "system")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl rollback

Rollback a node to the previous installation

```
talosctl rollback [flags]
```

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for rollback
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl rotate-ca

Rotate cluster CAs (Talos API, Kubernetes API and etcd).

### Synopsis

The command can rotate Talos and Kubernetes root CAs (for the API), and the etcd CA.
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
control plane node (one node at a time).

```
talosctl rotate-ca [flags]
```

### Options

```
  -c, --cluster string                cluster to connect to if a proxy endpoint is used
      --context string                context to be used in command
      --control-plane-nodes strings   specify IPs of control plane nodes
      --dry-run[=true|false]          dry-run mode (no changes to the cluster) (default true)
  -e, --endpoints strings             override default endpoints in Talos configuration
      --etcd[=true|false]             rotate etcd CA
  -h, --help[=true|false]             help for rotate-ca
      --init-node string              specify IPs of init node
      --k8s-endpoint string           use endpoint instead of kubeconfig default
      --kubernetes[=true|false]       rotate Kubernetes API CA (default true)
  -n, --nodes strings                 target the specified nodes
  -o, --output talosconfig            path to the output new talosconfig (default "talosconfig")
      --siderov1-keys-dir string      the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talos[=true|false]            rotate Talos API CA (default true)
      --talosconfig string            the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
      --with-docs[=true|false]        patch all machine configs adding the documentation for each field (default true)
      --with-examples[=true|false]    patch all machine configs with the commented examples (default true)
      --with-pqc[=true|false]         rotate the Talos API CA to a post-quantum (ML-DSA) one, or with --with-pqc=false rotate a post-quantum CA back to ECDSA P-384 (by default the key type is kept, Ed25519 is replaced with P-384)
      --worker-nodes strings          specify IPs of worker nodes
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl service

Retrieve the state of a service (or all services), control service state

### Synopsis

Service control command. If run without arguments, lists all the services and their state.
If service ID is specified, default action 'status' is executed which shows status of a single list service.
With actions 'start', 'stop', 'restart', service state is updated respectively.

```
talosctl service [<id> [start|stop|restart|status]] [flags]
```

### Options

```
      --cert-fingerprint strings   list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for service
  -i, --insecure[=true|false]      use the insecure (encrypted with no auth) maintenance service
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl shutdown

Shutdown a node

```
talosctl shutdown [flags]
```

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
      --debug[=true|false]         debug operation from kernel logs. --wait is set to true when this flag is set
  -e, --endpoints strings          override default endpoints in Talos configuration
      --force[=true|false]         if true, force a node to shutdown without a cordon/drain
  -h, --help[=true|false]          help for shutdown
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
      --timeout duration           time to wait for the operation is complete if --debug or --wait is set (default 30m0s)
      --wait[=true|false]          wait for the operation to complete, tracking its progress. always set to true when --debug is set (default true)
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl stats

Get container stats

```
talosctl stats [flags]
```

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for stats
      --namespace string           namespace to use: "system" (default, Talos service containers), "cri" for Kubernetes workloads, "taloscontainers" for containers declared via ContainerConfig (default "system")
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl support

Dump debug information about the cluster

### Synopsis

Generated bundle contains the following debug information:

- For each node:

	- Kernel logs.
	- All Talos internal services logs.
	- All kube-system pods logs.
	- Talos COSI resources without secrets.
	- COSI runtime state graph.
	- Processes snapshot.
	- IO pressure snapshot.
	- Mounts list.
	- PCI devices info.
	- Talos version.

- For the cluster:

	- Kubernetes nodes and kube-system pods manifests.

By default, the generated bundle is encrypted using age encryption to the list of recipients
set by the members of the 'siderolabs' GitHub organization. The encrypted bundle by default will
only be decryptable by the Sidero Labs team, but you can also specify additional recipients using the
--encryption-recipients flag, or disable encryption completely using the --no-encryption flag.
Default encryption recipients can be removed by setting --encryption-no-default-recipients flag.


```
talosctl support [flags]
```

### Options

```
      --cert-fingerprint strings                        list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -c, --cluster string                                  cluster to connect to if a proxy endpoint is used
      --context string                                  context to be used in command
      --encryption-no-default-recipients[=true|false]   do not encrypt to the default recipients, only to the ones provided via --encryption-recipients
      --encryption-recipients stringArray               additional age recipients (SSH or age public keys) to encrypt the support bundle to (can be specified multiple times)
  -e, --endpoints strings                               override default endpoints in Talos configuration
  -h, --help[=true|false]                               help for support
  -i, --insecure[=true|false]                           use the insecure (encrypted with no auth) maintenance service
      --no-encryption[=true|false]                      do not encrypt the support bundle (output is written as-is)
  -n, --nodes strings                                   target the specified nodes
  -w, --num-workers int                                 number of workers per node (default 1)
  -O, --output string                                   output file to write support archive to
      --siderov1-keys-dir string                        the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string                              the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
  -v, --verbose[=true|false]                            verbose output
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl time

Gets current server time

```
talosctl time [--check server] [flags]
```

### Options

```
      --check string               checks server time against specified ntp server
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for time
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl upgrade

Upgrade Talos on the target node(s)

### Synopsis

Upgrade Talos on the target node(s)

For nodes running Talos versions before 1.14 supplying an --image flag is necessary.

For nodes running Talos 1.14 and newer, the upgrade image is automatically detected for each node.
This means that each node retains its schematic, Image Factory host, platform and secureboot setting as they are set on that node.
The options can be optionally modified with the cli flags.

```
talosctl upgrade [flags]
```

### Examples

```
# upgrade node(s) to a set version keeping other parameters the same
# (each node retains its schematic, Image Factory host, platform and secureboot setting)
talosctl upgrade -n <NODE(S)> --talos-version 1.14.2

# upgrade node(s) to a different schematic
# (--talos-version defaults to the talosctl version, so set it explicitly to keep the current Talos version)
talosctl upgrade -n <NODE(S)> --schematic-id=e3c92... --talos-version 1.14.2

# upgrade node(s) to an exact image
talosctl upgrade -n <NODE(S)> --image=factory.talos.dev/metal-installer-secureboot/ecc3...b557:v1.14.2
```

### Options

```
  -c, --cluster string              cluster to connect to if a proxy endpoint is used
      --context string              context to be used in command
      --debug[=true|false]          debug operation from kernel logs. --wait is set to true when this flag is set
      --drain[=true|false]          drain the Kubernetes node before rebooting (cordon + evict pods) (default true)
      --drain-timeout duration      timeout for draining the Kubernetes node (default 5m0s)
  -e, --endpoints strings           override default endpoints in Talos configuration
  -h, --help[=true|false]           help for upgrade
  -i, --image string                the container image to use for performing the install
      --image-factory-host string   Image Factory host to use for the installer image, e.g. factory.talos.dev (defaults to the node's factory)
      --k8s-endpoint string         use endpoint instead of kubeconfig default when draining the Kubernetes node
      --legacy[=true|false]         force use of legacy upgrade method
      --namespace string            namespace to use: "system" (etcd and kubelet images), "cri" for all Kubernetes workloads, "inmem" for in-memory containerd instance (the only one supported when SELinux is in enforcing mode) (default "system")
      --no-reboot[=true|false]      do not reboot the node after upgrade (skip reboot and drain)
  -n, --nodes strings               target the specified nodes
      --progress string             output mode for upgrade progress. Values: [auto plain] (default "auto")
  -m, --reboot-mode string          select the reboot mode during upgrade. Mode "powercycle" bypasses kexec. Values: [default force powercycle] (default "default")
      --schematic-id string         Image Factory schematic ID to use for the installer image (defaults to the node's current schematic)
      --secure-boot[=true|false]    use the SecureBoot installer image (defaults to the node's current SecureBoot state)
      --siderov1-keys-dir string    the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talos-version string        Talos version to upgrade to (defaults to talosctl version) (default "v1.16.0-alpha.0")
      --talosconfig string          the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
      --timeout duration            time to wait for the operation is complete if --debug or --wait is set (default 30m0s)
      --wait[=true|false]           wait for the operation to complete, tracking its progress. always set to true when --debug is set (default true)
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl upgrade-k8s

Upgrade Kubernetes control plane in the Talos cluster.

### Synopsis

Upgrade Kubernetes control plane components between specified versions.

For repository flags such as --apiserver-image, Talos adds the
target version tag and keeps an existing digest if the repository and
tag match.

Use an image reference flag to specify an exact image with a tag matching --to,
for example --apiserver-image-ref registry.example.com/kube-apiserver:v1.35.0@sha256:<digest>.
Omit the digest from the reference to remove an existing pin.

```
talosctl upgrade-k8s [flags]
```

### Options

```
      --apiserver-image string                 image repository without a tag or digest (default "registry.k8s.io/kube-apiserver")
      --apiserver-image-ref string             exact image reference tagged with the target version, optionally with a digest
  -c, --cluster string                         cluster to connect to if a proxy endpoint is used
      --context string                         context to be used in command
      --controller-manager-image string        image repository without a tag or digest (default "registry.k8s.io/kube-controller-manager")
      --controller-manager-image-ref string    exact image reference tagged with the target version, optionally with a digest
      --dry-run[=true|false]                   skip the actual upgrade and show the upgrade plan instead
      --endpoint string                        the cluster control plane endpoint
  -e, --endpoints strings                      override default endpoints in Talos configuration
      --from string                            the Kubernetes control plane version to upgrade from
  -h, --help[=true|false]                      help for upgrade-k8s
      --kubelet-image string                   image repository without a tag or digest (default "ghcr.io/siderolabs/kubelet")
      --kubelet-image-ref string               exact image reference tagged with the target version, optionally with a digest (applies to all nodes, overriding per-node -fat and -slim variants)
      --manifests-force[=true|false]           whether to recreate objects that contain immutable field changes
      --manifests-inventory-policy string      kubernetes SSA inventory policy (one of 'MustMatch', 'AdoptIfNoInventory' or 'AdoptAll') (default "AdoptIfNoInventory")
      --manifests-no-prune[=true|false]        whether pruning of previously applied objects should happen after apply
      --manifests-reconcile-timeout duration   how long to wait for resources to be fully reconciled (set to zero to disable waiting) (default 5m0s)
  -n, --nodes strings                          target the specified nodes
      --pre-pull-images[=true|false]           pre-pull images before upgrade (default true)
      --proxy-image string                     image repository without a tag or digest (default "registry.k8s.io/kube-proxy")
      --proxy-image-ref string                 exact image reference tagged with the target version, optionally with a digest
      --scheduler-image string                 image repository without a tag or digest (default "registry.k8s.io/kube-scheduler")
      --scheduler-image-ref string             exact image reference tagged with the target version, optionally with a digest
      --siderov1-keys-dir string               the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string                     the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
      --to string                              the Kubernetes control plane version to upgrade to (default "1.38.0")
      --upgrade-kubelet[=true|false]           upgrade kubelet service (default true)
      --with-docs[=true|false]                 patch all machine configs adding the documentation for each field (default true)
      --with-examples[=true|false]             patch all machine configs with the commented examples (default true)
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl usage

Retrieve a disk usage

```
talosctl usage [path1] [path2] ... [pathN] [flags]
```

### Options

```
  -a, --all[=true|false]           write counts for all files, not just directories
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -d, --depth int32                maximum recursion depth
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for usage
  -H, --humanize[=true|false]      humanize size and time in the output
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
  -t, --threshold int              threshold exclude entries smaller than SIZE if positive, or entries greater than SIZE if negative
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl validate

Validate config

```
talosctl validate [flags]
```

### Options

```
  -c, --config string         the path of the config file
  -h, --help[=true|false]     help for validate
  -m, --mode string           the mode to validate the config for (valid values are metal, cloud, and container)
      --strict[=true|false]   treat validation warnings as errors
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl version

Prints the version

```
talosctl version [flags]
```

### Options

```
      --cert-fingerprint strings   list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
      --client[=true|false]        Print client version only
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for version
  -i, --insecure[=true|false]      use the insecure (encrypted with no auth) maintenance service
  -n, --nodes strings              target the specified nodes
      --short[=true|false]         Print the short version
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos

## talosctl wipe disk

Wipe a block device (disk or partition) which is not used as a volume

### Synopsis

Wipe a block device (disk or partition) which is not used as a volume.

Use device names as arguments, for example: vda or sda5.

```
talosctl wipe disk <device names>... [flags]
```

### Options

```
      --cert-fingerprint strings      list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
      --drop-partition[=true|false]   drop partition after wipe (if applicable)
  -h, --help[=true|false]             help for disk
  -i, --insecure[=true|false]         use the insecure (encrypted with no auth) maintenance service
      --method string                 wipe method to use [FAST ZEROES] (default "FAST")
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl wipe](#talosctl-wipe)	 - Wipe block device or volumes

## talosctl wipe lv

Remove an LVM logical volume

### Synopsis

Remove an LVM logical volume.

The argument is the qualified logical-volume name, e.g. vg0/lv0.

```
talosctl wipe lv <vg/lv> [flags]
```

### Options

```
      --cert-fingerprint strings   list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -h, --help[=true|false]          help for lv
  -i, --insecure[=true|false]      use the insecure (encrypted with no auth) maintenance service
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl wipe](#talosctl-wipe)	 - Wipe block device or volumes

## talosctl wipe md

Destroy an MD (software RAID) array

### Synopsis

Stop an MD (software RAID) array and clear the superblock on every member device.

WARNING: this is destructive. The array must not be in use (mounted or claimed
by another device). The argument is the full array device path, e.g.
/dev/disk/by-id/md-name-data.

```
talosctl wipe md <device> [flags]
```

### Options

```
      --cert-fingerprint strings   list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -h, --help[=true|false]          help for md
  -i, --insecure[=true|false]      use the insecure (encrypted with no auth) maintenance service
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl wipe](#talosctl-wipe)	 - Wipe block device or volumes

## talosctl wipe pv

Remove an LVM physical volume label

### Synopsis

Wipe LVM metadata from a block device.

The PV must not be part of an active volume group; remove the VG first with "talosctl wipe vg".

The argument is a full device path, e.g. /dev/sda1.

```
talosctl wipe pv <device> [flags]
```

### Options

```
      --cert-fingerprint strings   list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -h, --help[=true|false]          help for pv
  -i, --insecure[=true|false]      use the insecure (encrypted with no auth) maintenance service
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl wipe](#talosctl-wipe)	 - Wipe block device or volumes

## talosctl wipe vg

Remove an LVM volume group (cascades to its LVs)

### Synopsis

Remove an LVM volume group.

WARNING: this is destructive. Every logical volume inside the group is
removed first, then the volume group itself. There is no separate
confirmation per LV. The underlying physical volumes keep their LVM
labels and remain claimable until you run "talosctl wipe pv".

```
talosctl wipe vg <name> [flags]
```

### Options

```
      --cert-fingerprint strings   list of server certificate fingerprints to accept (defaults to no check, only used with --insecure flag)
  -h, --help[=true|false]          help for vg
  -i, --insecure[=true|false]      use the insecure (encrypted with no auth) maintenance service
```

### Options inherited from parent commands

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl wipe](#talosctl-wipe)	 - Wipe block device or volumes

## talosctl wipe

Wipe block device or volumes

### Options

```
  -c, --cluster string             cluster to connect to if a proxy endpoint is used
      --context string             context to be used in command
  -e, --endpoints strings          override default endpoints in Talos configuration
  -h, --help[=true|false]          help for wipe
  -n, --nodes strings              target the specified nodes
      --siderov1-keys-dir string   the path to the SideroV1 auth PGP keys directory, defaults to 'SIDEROV1_KEYS_DIR' env variable if set, otherwise '$HOME/.talos/keys'; only valid for Contexts that use SideroV1 auth
      --talosconfig string         the path to the Talos configuration file, defaults to 'TALOSCONFIG' env variable if set, otherwise '$HOME/.talos/config' and '/var/run/secrets/talos.dev/config' in order
```

### SEE ALSO

* [talosctl](#talosctl)	 - A CLI for out-of-band management of Kubernetes nodes created by Talos
* [talosctl wipe disk](#talosctl-wipe-disk)	 - Wipe a block device (disk or partition) which is not used as a volume
* [talosctl wipe lv](#talosctl-wipe-lv)	 - Remove an LVM logical volume
* [talosctl wipe md](#talosctl-wipe-md)	 - Destroy an MD (software RAID) array
* [talosctl wipe pv](#talosctl-wipe-pv)	 - Remove an LVM physical volume label
* [talosctl wipe vg](#talosctl-wipe-vg)	 - Remove an LVM volume group (cascades to its LVs)

## talosctl

A CLI for out-of-band management of Kubernetes nodes created by Talos

### Options

```
  -h, --help[=true|false]   help for talosctl
```

### SEE ALSO

* [talosctl apply-config](#talosctl-apply-config)	 - Apply a new configuration to a node
* [talosctl bootstrap](#talosctl-bootstrap)	 - Bootstrap the etcd cluster on the specified node.
* [talosctl cgroups](#talosctl-cgroups)	 - Retrieve cgroups usage information
* [talosctl cluster](#talosctl-cluster)	 - A collection of commands for managing local docker-based or QEMU-based clusters
* [talosctl completion](#talosctl-completion)	 - Generate the autocompletion script for the specified shell
* [talosctl config](#talosctl-config)	 - Manage the client configuration file (talosconfig)
* [talosctl conformance](#talosctl-conformance)	 - Run conformance tests
* [talosctl containers](#talosctl-containers)	 - List containers
* [talosctl copy](#talosctl-copy)	 - Copy data out from the node
* [talosctl dashboard](#talosctl-dashboard)	 - Cluster dashboard with node overview, containers, logs and real-time metrics
* [talosctl debug](#talosctl-debug)	 - Run a debug container from an image archive or reference
* [talosctl diskfree](#talosctl-diskfree)	 - Retrieve disk usage information for mounted volumes
* [talosctl dmesg](#talosctl-dmesg)	 - Retrieve kernel logs
* [talosctl edit](#talosctl-edit)	 - Edit Talos node machine configuration with the default editor.
* [talosctl etcd](#talosctl-etcd)	 - Manage etcd
* [talosctl events](#talosctl-events)	 - Stream runtime events
* [talosctl gen](#talosctl-gen)	 - Generate base secrets, machine configuration, and other files.
* [talosctl get](#talosctl-get)	 - Get a specific resource or list of resources (use 'talosctl get rd' to see all available resource types).
* [talosctl health](#talosctl-health)	 - Check cluster health
* [talosctl hypervisor](#talosctl-hypervisor)	 - Manage the Talos hypervisor
* [talosctl image](#talosctl-image)	 - Manage container images
* [talosctl inject](#talosctl-inject)	 - Inject Talos API resources into Kubernetes manifests
* [talosctl inspect](#talosctl-inspect)	 - Inspect internals of Talos
* [talosctl kubeconfig](#talosctl-kubeconfig)	 - Download the admin kubeconfig from the node
* [talosctl list](#talosctl-list)	 - Retrieve a directory listing
* [talosctl logs](#talosctl-logs)	 - Retrieve service, container, or VM serial logs
* [talosctl machineconfig](#talosctl-machineconfig)	 - Machine config related commands
* [talosctl memory](#talosctl-memory)	 - Show memory usage
* [talosctl meta](#talosctl-meta)	 - Write and delete keys in the META partition
* [talosctl mounts](#talosctl-mounts)	 - List mounts
* [talosctl netstat](#talosctl-netstat)	 - Show network connections and sockets
* [talosctl patch](#talosctl-patch)	 - Patch machine configuration of a Talos node with a local patch.
* [talosctl pcap](#talosctl-pcap)	 - Capture the network packets from the node.
* [talosctl processes](#talosctl-processes)	 - List running processes
* [talosctl read](#talosctl-read)	 - Read a file on the machine
* [talosctl reboot](#talosctl-reboot)	 - Reboot a node
* [talosctl remote-provision-launch](#talosctl-remote-provision-launch)	 - Run the remote QEMU provisioner gRPC server
* [talosctl reset](#talosctl-reset)	 - Reset a node
* [talosctl restart](#talosctl-restart)	 - Restart a process
* [talosctl rollback](#talosctl-rollback)	 - Rollback a node to the previous installation
* [talosctl rotate-ca](#talosctl-rotate-ca)	 - Rotate cluster CAs (Talos API, Kubernetes API and etcd).
* [talosctl service](#talosctl-service)	 - Retrieve the state of a service (or all services), control service state
* [talosctl shutdown](#talosctl-shutdown)	 - Shutdown a node
* [talosctl stats](#talosctl-stats)	 - Get container stats
* [talosctl support](#talosctl-support)	 - Dump debug information about the cluster
* [talosctl time](#talosctl-time)	 - Gets current server time
* [talosctl upgrade](#talosctl-upgrade)	 - Upgrade Talos on the target node(s)
* [talosctl upgrade-k8s](#talosctl-upgrade-k8s)	 - Upgrade Kubernetes control plane in the Talos cluster.
* [talosctl usage](#talosctl-usage)	 - Retrieve a disk usage
* [talosctl validate](#talosctl-validate)	 - Validate config
* [talosctl version](#talosctl-version)	 - Prints the version
* [talosctl wipe](#talosctl-wipe)	 - Wipe block device or volumes

