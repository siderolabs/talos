# Talos Linux Threat Model

## Purpose

This document sets out what Sidero Labs treats as the security surface of Talos Linux, so that a security report can be judged against it.
A report is a security issue when it lets someone cross one of the trust boundaries below without the credentials that boundary requires.
A report about a tool outside this surface is handled as an ordinary bug, not as a security advisory.

See [SECURITY.md](SECURITY.md) for how to report a vulnerability.

## Scope

In scope:

- **Talos Linux as an operating system on a node:** the boot chain, machined and the system services it runs, the read-only root filesystem, on-node storage and disk encryption.
- **The Talos API:** apid (TCP 50000), the machined API behind it on local Unix sockets, trustd (TCP 50001), role-based access control, and the OS PKI that backs them.
- **Communication from talosctl to a node:** talosctl, and any client built on the machinery client library, talking to the Talos API.
- **Machine configuration as input to a node,** from every source a node accepts.

Everything else is listed under [Out of scope](#out-of-scope).

## Assets

- **Machine configuration:** holds the cluster's secrets (machine token, OS and Kubernetes CA keys on control plane nodes, etcd CA, bootstrap tokens).
  It is the most valuable asset on a node.
- **OS PKI:** the OS root CA (issuing CA and accepted CAs), apid server certificates, and client certificates in talosconfig files.
- **Machine token:** lets a node get an apid server certificate signed by trustd.
- **Disk encryption keys** for the STATE, EPHEMERAL and user volumes: static, node ID, KMS and TPM-sealed keys.
- **Integrity of the OS image and boot chain:** UKI, Secure Boot keys, system extensions.
- **META partition values.**
- **Data on node volumes,** including etcd data on control plane nodes.
- **Availability** of the node and its API.

## Actors

- **Cluster administrator:** holds a talosconfig with the `os:admin` role.
  Fully trusted.
- **Delegated users:** hold certificates with narrower roles: `os:operator`, `os:reader`, `os:etcd:backup`, `os:meta:writer`, `os:image:verifier`, `os:content-library:reader`, `os:content-library:writer`.
  Kubernetes workloads given Talos API access hold such certificates too (boundary 10).
- **Other nodes in the cluster:** apid on one controlplane node forwards requests to the nodes a request names, using its own certificate with the `os:impersonator` role.
  `os:impersonator` can also be granted to a user; it lets the holder claim any role, so it is equivalent to `os:admin`.
- **Compromised node:** someone with root on one node, most often a worker.
  They hold everything in that node's machine config, including secrets that all nodes in the cluster share.
- **Omni over SideroLink:** a trusted management plane when the node is configured to use it.
- **Network attacker:** can reach node ports and see or change traffic, but holds no valid credentials.
- **Workloads:** containers, pods and virtual machines running on the node.
  Untrusted relative to the OS.
- **Physical attacker:** someone with access to the disks, firmware or hypervisor.
  Partly in scope, depending on whether disk encryption and Secure Boot are in use.
- **Platform provider:** the cloud metadata service or other source that delivers machine configuration.
  Trusted when that source is used.

## Trust boundaries and entry points

### 1. Network to apid, normal mode

- Mutual TLS.
  The client certificate has to chain to the OS CA and carry only the client-auth extended key usage.
- Roles come from the Organization fields of the client certificate.
- A request that carries impersonation metadata from a client without `os:impersonator` is rejected.
  Clients with `os:impersonator` (other apid instances) pass the original caller's roles in gRPC metadata.
- apid hands requests to machined over a local Unix socket, so machined is not reachable from the network directly.
  machined takes the caller's roles from gRPC metadata and limits them by the identity of the calling process on the socket:
  apid and the installer may pass any role, extension services (trusted as part of the boot image, see [Assumptions](#assumptions)) and containers with `machinedAccess` enabled get every role, and other system services get only the roles they need (for example, containerd and CRI get `os:image:verifier`).
- RBAC is always on in this path.

### 2. Network to apid, maintenance mode

A node with no complete config runs the API in maintenance mode:

- Server-only TLS with a self-signed certificate.
  No client certificate is checked.
- Every caller gets `os:reader`, and node-to-node forwarding is off.
  A few calls are allowed for maintenance and checked in their handlers: applying a config, wiping unused block devices, and removing LVM volumes and MD arrays.
  Upgrade and install still need `os:admin`, so in maintenance mode they are available only over SideroLink.
- talosctl in insecure mode skips server verification unless the user pins the server certificate fingerprint.
- When SideroLink is configured, the API listens only on the SideroLink interface and every peer gets `os:admin`, because WireGuard has already authenticated the peer.
- **Accepted risk:** a node in maintenance mode without SideroLink can be taken over by anyone who can reach it, by applying a machine config, and its unused disks can be wiped.
  To avoid it, use SideroLink, deliver the config through the kernel command line or the platform, or keep the node on a trusted network until it is configured.

### 3. Network to trustd, control plane nodes only

- Server-only TLS.
  The caller proves itself with the machine token.
- trustd signs a CSR with server-auth usage only and strips the Organization field, so a certificate it issues can't carry API roles.
- trustd does not check the DNS names and IP addresses in the CSR against the caller.
- So a stolen machine token gives server certificates for apid, not client access.
  Because the names are not checked, it could still let an attacker pose as any node's API to talosctl or to another node's apid.

### 4. Config sources to machined

- Sources: the config already stored on the STATE partition, embedded config, the `talos.config`, `talos.config.early` and `talos.config.inline` kernel arguments, platform metadata such as cloud user data, and maintenance-mode apply.
- Talos trusts the content of each source as delivered.
  A `talos.config` URL doesn't have to be HTTPS, and anyone on the same network can usually fetch the same URL, so protecting that URL is outside the Talos security surface.
  The exception is the OAuth2 flow Talos provides for that fetch (the `talos.config.oauth` kernel arguments), which is in scope.

### 5. Workloads to the host OS

- Containers run through containerd and the CRI.
  The node has no shell and no SSH, and the root filesystem is read-only.
- An escape to the host from a container that is not privileged is a breach of this boundary.
  That means no privileged mode and no host mounts, which is what the Pod Security admission configuration Talos generates enforces by default (`baseline` for every namespace except `kube-system`).
  The operator can loosen or replace that configuration.
  An escape from a privileged container is expected to work and is not a vulnerability.
- Virtual machines run by the node's hypervisor are defined in the machine config, but the guest inside them is untrusted.
  An escape from a guest to the host, or into another guest, is a breach of this boundary.
- Workloads can send DNS queries to the host DNS resolver (directly, or through CoreDNS when `forwardKubeDNSToHost` is enabled).
  A query must not crash the resolver, deny DNS to the host, or poison the answers the host gets.

### 6. Boot chain and disks

- When the node boots a UKI with Secure Boot and uses TPM disk encryption, the TPM-sealed key is bound to PCR 11 through the UKI signing key, and to PCR 7 unless configured otherwise.
  Secure Boot and TPM disk encryption are optional, so this protection applies only where they are enabled.
- The STATE partition holds the machine config.
  Without disk encryption, physical access to the disk exposes the cluster's secrets.
- The node ID key is derived from the machine's UUID.
  It protects data only when the disk is taken away from the machine without being wiped; anyone who also has the machine, or knows its UUID, can unlock the disk.

### 7. The talosctl side

- talosctl checks the server against the CA in talosconfig and presents the client certificate stored there.
- The talosconfig file on the operator's machine holds the client key.
  Protecting that machine and file is the operator's job.
- A malicious Talos API response must not compromise the user's machine beyond the action the user asked for.
  For example, a response must not make talosctl write files outside the place the user chose, or change the user's local config beyond what the command was meant to do.

### 8. One node to the other nodes

- Every worker config holds some secrets that are shared across the cluster: the machine token, the Kubernetes bootstrap token, and the discovery cluster ID and secret.
  It holds the OS and Kubernetes CA certificates, but not their keys.
- Nodes act on data that other nodes publish about themselves: discovery affiliate data (addresses, KubeSpan WireGuard keys and endpoints), published through the discovery service or Kubernetes node annotations.
- So data from a peer is input from a possibly compromised node.
  Root on one worker must not turn into control of other nodes or of their traffic.
- The goal is that a compromised worker can't escape by obtaining cluster secrets or by getting access to the workload definitions of other nodes.

### 9. The environment to the OS

A node reads inputs from its environment that nobody authenticates.
Any such input that crashes a Talos component or denies service is a threat in this model.
Examples:

- Network protocol responses: DHCPv4 and DHCPv6 servers, IPv6 router advertisements, DNS answers, NTP servers, LLDP frames, messages from BGP neighbors, and traffic around a shared virtual IP.
- Platform metadata and user data from the cloud or hypervisor.
- Responses from the discovery service, image registries and KMS servers.
- Disks attached to the node: partition tables, filesystems and volume metadata.

For example, a malformed reply from a DHCP server must not crash the DHCP client or machined.

### 10. Kubernetes to the Talos API

- When Talos API access from Kubernetes is enabled (`machine.features.kubernetesTalosAPIAccess`), control plane nodes issue Talos client certificates, signed by the OS CA, for Talos `ServiceAccount` resources, and store them as Kubernetes secrets in the resource's namespace.
- Only namespaces in `allowedKubernetesNamespaces` and roles in `allowedRoles` are honored.
  Anyone who can create a Talos `ServiceAccount` or read secrets in an allowed namespace gets Talos API access with the allowed roles; choosing those namespaces and roles is the operator's decision.
- Issuing a certificate for a namespace or a role outside the allowlists is a breach of this boundary.

## Threats this model covers

- Access to the API without valid credentials, or with fewer roles than a call needs (authorization bypass, role confusion, spoofed impersonation metadata, forwarding through apid to another node).
- A role seeing secrets it shouldn't, for example `os:reader` or `os:operator` reading machine config secrets, including through the redacted view of sensitive resources.
- Tampering with machine config, the OS image, extensions or META.
- Interception of talosctl traffic to a node in normal mode.
- trustd issuing certificates beyond server certificates for nodes.
- Exposure or bypass of disk encryption keys.
- Escalation to the host from a workload that is not privileged, including escape from a virtual machine guest.
- Workloads crashing or poisoning the host DNS resolver.
- Talos API certificates issued to Kubernetes workloads beyond the allowed namespaces and roles.
- A compromised node attacking other nodes in the cluster, including through secrets that every node's config holds.
- Input from the environment (a DHCP reply, a router advertisement, a BGP message, platform metadata, a disk's contents) that crashes a Talos component or denies service.
- A malicious or compromised node sending API responses that compromise the talosctl user's machine beyond the action they asked for.
- Denial of service against apid or machined by an unauthenticated caller, in scope only where the resources the node spends on a request are far out of proportion to the size of the input.

## Out of scope

### Development and test tooling

The parts of talosctl that create local or lab clusters are development tools and sit outside the security surface:

- `talosctl cluster create` with the docker, qemu and dev providers, and the commands that manage those clusters.
- The remote provisioner: `talosctl remote-provision-launch` and the `--remote-endpoint` flag of `talosctl cluster` commands.
- The helper daemons talosctl starts for test clusters: QEMU, DHCP, DNS, load balancer, KMS, BGP, LLDP, NFS, virtiofsd, SideroLink and JSON log launchers.

Why: these tools run on a developer's own machine or lab host to build throwaway clusters.
They are not part of a Talos node, they don't carry the Talos API's authentication, and they assume that whoever can reach them is the developer who started them.
Running one on an untrusted network is outside their intended use.
Problems in them are handled as ordinary bugs, and the docs should say plainly that they must not be exposed.

### Other systems with their own threat models

- Kubernetes itself (API server, kubelet API, Kubernetes RBAC, admission), beyond how Talos configures and hosts it.
- Omni, Image Factory, the discovery service and KMS servers.
  Talos treats the services themselves as trusted endpoints when the node is configured to use them.
  Data that other nodes publish through them is still in scope (boundary 8), and so are malformed responses (boundary 9).
- Build and supply chain of the system packages and toolchain.

### Outside Talos's control

- The operator's workstation and the talosconfig file stored on it.
- Protecting a `talos.config` URL and the config behind it, apart from the OAuth2 flow Talos provides.
- Secrets passed as command line arguments: `extraArgs`, container `entrypoint` and `args`, static pod `command` and `args`.
  The command line of every process can be read with the `os:reader` role (`talosctl processes`), so arguments are not a place for secrets.
  The redaction of `--flag=value` values in sensitive resources is best-effort only.
  Environment variables, HTTP headers and files are the places for secrets.
- Physical attacks beyond what disk encryption and Secure Boot address, such as hardware implants or cold-boot attacks.
- Releases outside the two latest minor versions, as [SECURITY.md](SECURITY.md) states.
- Takeover of a node in maintenance mode without SideroLink, by applying a machine config.
  This is an accepted risk (boundary 2).

## Assumptions

- Everything that is part of the boot image is trusted: the kernel, the initramfs, system extensions, and the extension services they ship.
  Extension services run with full access to machined (boundary 1), so a flaw in one is a flaw in the host.
- Operators keep talosconfig files and machine config secrets private.
- Nodes in maintenance mode are reachable only from trusted networks or over SideroLink.
- The channel that delivers machine config is trusted.
- Vulnerabilities in the upstream kernel, containerd and other packages are fixed by shipping updated packages.
