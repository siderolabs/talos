---
description: |
    ContainerConfig is a container configuration document.
    ContainerConfig declares a container to be run by Talos directly, without Kubernetes.

    The container is started as soon as the configuration is applied, with no image rebuild
    and no reboot. It runs against the CRI containerd instance in the dedicated
    `taloscontainers` namespace, and by default is restarted 5 seconds after it stops.

    Containers are not Talos services: they do not appear in `talosctl services`, and
    `talosctl service` does not apply to them. Status is reported via `ContainerStatus`.
title: ContainerConfig
---

<!-- markdownlint-disable -->









{{< highlight yaml >}}
apiVersion: v1alpha1
kind: ContainerConfig
name: nginx # Name of the container.
image: docker.io/library/nginx:1.27 # OCI image reference supplying the container's root filesystem.
# Environment variables, in `KEY=value` form, merged over the image's own ENV.
environment:
    - NGINX_PORT=8080
# Filesystems to mount into the container.
mounts:
    - # Mount a user, existing, external or inline data volume by name.
      volume:
        name: web-content # Name of the volume to mount.
        destination: /usr/share/nginx/html # Absolute path inside the container's mount namespace.
        # Mount options. Volume mounts are writable by default (`rw`).
        options:
            - ro
    - # Mount a tmpfs for scratch space.
      tmpfs:
        destination: /tmp # Absolute path inside the container's mount namespace.
        size: 64MiB # Size of the tmpfs, e.g. `64MiB`. Empty means the kernel default.
# Resource limits, applied as cgroup v2 settings.
resources:
    # Hard ceilings the container cannot exceed.
    limits:
        cpu: 1500m # CPU ceiling in millicores, mapped onto cgroup v2 `cpu.max`.
        memory: 512MiB # Memory ceiling, mapped onto cgroup v2 `memory.max`.

        # # Swap ceiling, mapped onto cgroup v2 `memory.swap.max`.
        # swap: "0"
# Lifecycle settings for the container.
lifecycle:
    # Conditions which must be satisfied before the container is started.
    dependsOn:
        # Host paths which must exist before the container starts.
        paths:
            - /var/mnt/web-content
        # Network readiness conditions which must be satisfied.
        network:
            - addresses
        time: true # Whether the clock must be synchronized before the container starts.

        # # Other containers, by document name, which must be running first, or have succeeded.
        # containers:
        #     - name: migrate
        #       condition: succeeded
        #     - db

    # # Probe deciding whether the running container is healthy.
    # healthCheck:
    #     # Probe by sending an HTTP GET request to the port.
    #     http:
    #         port: 8080 # Port to connect to on the container's loopback address.
    #         path: /healthz # Request path.
    #     interval: 10s # Interval between checks.
    #     timeout: 1s # Time after which a single check is considered failed.

    # # Time the container gets to exit after SIGTERM before it is killed with SIGKILL.
    # stopTimeout: 30s

# # Devices to hand to the container.
# devices:
#     - # Hand a raw volume to the container as a block device.
#       rawVolume:
#         name: data # Name of the `RawVolumeConfig` document.
#         destination: /dev/data # Path of the device node inside the container.
{{< /highlight >}}


| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`name` |string |Name of the container.<br><br>Must be between 1 and 63 characters long, and can only contain lowercase ASCII<br>letters, digits and hyphens. It is used as the containerd container ID and as the<br>container's log identifier, so it may not collide with a Talos service name.  | |
|`image` |string |OCI image reference supplying the container's root filesystem.<br><br>A digest-pinned reference (`repo@sha256:...`) is recommended: it is the only form<br>that guarantees the same bytes on every pull. Short references are accepted and<br>normalized, so `nginx` becomes `index.docker.io/library/nginx:latest`. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
image: docker.io/library/nginx:1.27
{{< /highlight >}}</details> | |
|`entrypoint` |[]string |Overrides the image's ENTRYPOINT.<br><br>Unset means the image's own entrypoint is used.<br><br>Argument values are not treated as secrets: the command line of every process can be<br>read with the `os:reader` role (`talosctl processes`). Pass secrets with `environment` or in mounted files instead.  | |
|`args` |[]string |Overrides the image's CMD.<br><br>Argument values are not treated as secrets: the command line of every process can be<br>read with the `os:reader` role (`talosctl processes`). Pass secrets with `environment` or in mounted files instead.  | |
|`workingDir` |string |Overrides the image's WORKDIR.  | |
|`runAs` |<a href="#ContainerConfig.runAs">ContainerRunAs</a> |Overrides the image's USER uid and/or gid.<br><br>There are no user namespaces, so a container running as uid 0 is root on the host.  | |
|`environment` |[]string |Environment variables, in `KEY=value` form, merged over the image's own ENV.<br><br>Values are stored in the machine configuration verbatim, so treat anything put here<br>as being as sensitive as the machine configuration itself.  | |
|`mounts` |<a href="#ContainerConfig.mounts.">[]ContainerMount</a> |Filesystems to mount into the container.  | |
|`devices` |<a href="#ContainerConfig.devices.">[]ContainerDevice</a> |Devices to hand to the container. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
devices:
    - # Hand a raw volume to the container as a block device.
      rawVolume:
        name: data # Name of the `RawVolumeConfig` document.
        destination: /dev/data # Path of the device node inside the container.
{{< /highlight >}}</details> | |
|`security` |<a href="#ContainerConfig.security">ContainerSecurity</a> |Security settings for the container.  | |
|`network` |<a href="#ContainerConfig.network">ContainerNetwork</a> |Network settings for the container.  | |
|`resources` |<a href="#ContainerConfig.resources">ContainerResources</a> |Resource limits, applied as cgroup v2 settings.  | |
|`lifecycle` |<a href="#ContainerConfig.lifecycle">ContainerLifecycle</a> |Lifecycle settings for the container.  | |




## runAs {#ContainerConfig.runAs}

ContainerRunAs overrides the image's user and group.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`uid` |uint32 |UID to run the container's entrypoint as.<br><br>Unset means use the image's own USER. There are no user namespaces, so uid 0 is host<br>root.<br><br>Required when the image's USER names its user rather than giving a numeric uid<br>(e.g. `app` or `app:app`): Talos does not read the image's /etc/passwd, and rejects<br>such a container instead of running it as root. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
uid: 65534
{{< /highlight >}}</details> | |
|`gid` |uint32 |GID to run the container's entrypoint as.<br><br>Unset means use the image's own USER.<br><br>Required when the image's USER names its group (e.g. `app:app`), or names only a user<br>(e.g. `app`), whose primary group would come from the image's /etc/passwd: Talos does<br>not read it, and rejects such a container instead of running it as root. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
gid: 65534
{{< /highlight >}}</details> | |






## mounts[] {#ContainerConfig.mounts.}

ContainerMount describes a single filesystem to mount into the container.

Exactly one source must be set. Raw OCI mounts are deliberately not exposed; every source is
typed so that Talos can reason about what a container is allowed to reach.





| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`volume` |<a href="#ContainerConfig.mounts..volume">VolumeMount</a> |Mount a user, existing, external or inline data volume by name.<br><br>The name is that of a `UserVolumeConfig`, `ExistingVolumeConfig`, `ExternalVolumeConfig`<br>or `InlineDataVolumeConfig` document. Volume names are unique across those kinds, so the<br>name resolves to one volume. The volume must be declared in the same configuration.<br><br>The volume is mounted from `/var/mnt/<name>` on the host; an inline data volume is a read-only bind<br>under `/run/inline-data-volumes`, which picks up file updates live. The container waits for the<br>volume to be ready before it starts.  | |
|`tmpfs` |<a href="#ContainerConfig.mounts..tmpfs">TmpfsMount</a> |Mount a tmpfs for scratch space.  | |
|`hostPath` |<a href="#ContainerConfig.mounts..hostPath">HostPathMount</a> |Bind-mount a path from the host.<br><br>The source must already exist; Talos will not create it. This is the widest of the<br>three sources and the only one that can reach arbitrary host state.  | |




### volume {#ContainerConfig.mounts..volume}

VolumeMount mounts a volume by name.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`name` |string |Name of the volume to mount.<br><br>The name of a `UserVolumeConfig`, `ExistingVolumeConfig`, `ExternalVolumeConfig` or `InlineDataVolumeConfig` document.<br><br>Ownership of a user volume is set by its `mount.owner`, `mount.group` and `mount.mode`.<br>With SELinux categories enabled, files written by one `restricted` container can't be read by another.  | |
|`destination` |string |Absolute path inside the container's mount namespace.  | |
|`options` |[]string |Mount options. Volume mounts are writable by default (`rw`).<br><br>A volume whose `ExistingVolumeConfig` or `ExternalVolumeConfig` declares it<br>read-only must be mounted with `ro`.<br><br>An inline data volume is always mounted `ro`, `nosuid`, `nodev`, `noexec` and `rprivate`,<br>so `ro` may be omitted, and `rw` and `rshared` are rejected.  |`ro`<br />`rw`<br />`noexec`<br />`nosuid`<br />`nodev`<br />`noatime`<br />`rbind`<br />`rshared`<br /> |






### tmpfs {#ContainerConfig.mounts..tmpfs}

TmpfsMount mounts a tmpfs.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`destination` |string |Absolute path inside the container's mount namespace.  | |
|`size` |string |Size of the tmpfs, e.g. `64MiB`. Empty means the kernel default. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
size: 64MiB
{{< /highlight >}}</details> | |
|`options` |[]string |Mount options. Tmpfs mounts are writable by default (`rw`).  | |






### hostPath {#ContainerConfig.mounts..hostPath}

HostPathMount bind-mounts a host path.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`source` |string |Absolute path on the host. Must already exist.  | |
|`destination` |string |Absolute path inside the container's mount namespace.  | |
|`options` |[]string |Mount options. Host path mounts are writable by default (`rw`).  | |








## devices[] {#ContainerConfig.devices.}

ContainerDevice describes a single device to hand to the container.

Exactly one source must be set.




{{< highlight yaml >}}
devices:
    - # Hand a raw volume to the container as a block device.
      rawVolume:
        name: data # Name of the `RawVolumeConfig` document.
        destination: /dev/data # Path of the device node inside the container.
{{< /highlight >}}


| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`rawVolume` |<a href="#ContainerConfig.devices..rawVolume">RawVolumeDevice</a> |Hand a raw volume to the container as a block device.<br><br>The raw volume is referenced by the name of its `RawVolumeConfig` document.<br>The container gets a device node at the destination and is allowed to read and write<br>that device, and no other block device. This works with the `restricted` profile,<br>no capabilities are added. For an encrypted raw volume the node is the unlocked device.<br><br>Declaring this device makes the container wait for the raw volume to be ready, and the<br>raw volume is not closed while the container is running. A raw volume can be handed to<br>a single container only.  | |




### rawVolume {#ContainerConfig.devices..rawVolume}

RawVolumeDevice hands a raw volume to the container by name.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`name` |string |Name of the `RawVolumeConfig` document.  | |
|`destination` |string |Path of the device node inside the container.<br><br>Must be under `/dev/`, and not one of the entries the container runtime creates there<br>itself (e.g. `/dev/null`, `/dev/pts`). The node keeps the owner and mode of the device<br>on the host. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
destination: /dev/data
{{< /highlight >}}</details> | |








## security {#ContainerConfig.security}

ContainerSecurity configures the container's security posture.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`profile` |ContainerSecurityProfile |Security profile.<br><br>`restricted` drops all capabilities, allows no device access, and mounts sysfs<br>read-only. `privileged` grants all grantable capabilities and all devices, and mounts<br>sysfs read-write.<br><br>The profile also sets the default of `readOnlyRootFS`.  |`restricted`<br />`privileged`<br /> |
|`capabilities` |<a href="#ContainerConfig.security.capabilities">ContainerCapabilities</a> |Linux capabilities to add or drop on top of the profile.<br><br>When the container runs as a non-root user (through `runAs` or the image's `USER`), the<br>resulting capabilities (the profile's, minus `drop`, plus `add`) are also raised into the<br>ambient set, so that they remain effective after the entrypoint is executed. Ambient<br>capabilities are inherited by every program the container runs, not only its entrypoint,<br>so grant only what the workload needs.  | |
|`machinedAccess` |bool |Publishes the container's PID so machined's API can recognize it, and bind-mounts the<br>machined API socket into the container.<br><br>This alone does not grant DAC access to the socket, which is owned by the `apid` user:<br>reaching it in practice still requires `profile: privileged` or an equivalent capability/<br>`runAs` grant. Once connected, the container may request any role, same as extension<br>services; the RPC's own role requirements are what actually gate access.  | |
|`seccompProfile` |<a href="#ContainerConfig.security.seccompProfile">ContainerSeccomp</a> |Seccomp profile applied to the container.<br><br>Unset means the containerd default seccomp profile, independently of the security<br>profile: even a `privileged` container is filtered by it. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
seccompProfile:
    type: localhost # Seccomp profile type.
    localhostProfile: audit.json # Name of the seccomp profile to apply, declared by a `SeccompProfileConfig` document
{{< /highlight >}}</details> | |
|`readOnlyRootFS` |bool |Mounts the container's root filesystem read-only.<br><br>Defaults to `true` with `profile: restricted`, and to `false` with `profile: privileged`.<br>Paths the workload writes to need a `tmpfs` or volume mount when the root filesystem is<br>read-only.<br><br>This only affects the root filesystem: sysfs stays read-only unless `profile` is<br>`privileged`, regardless of this setting. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
readOnlyRootFS: false
{{< /highlight >}}</details> | |




### capabilities {#ContainerConfig.security.capabilities}

ContainerCapabilities adjusts the container's Linux capabilities.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`add` |[]string |Capabilities to grant, without the `CAP_` prefix. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
add:
    - NET_ADMIN
{{< /highlight >}}</details> | |
|`drop` |[]string |Capabilities to remove, without the `CAP_` prefix. `ALL` removes every capability. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
drop:
    - ALL
{{< /highlight >}}</details> | |






### seccompProfile {#ContainerConfig.security.seccompProfile}

ContainerSeccomp selects the seccomp filter applied to the container.

For compatibility, a bare profile type (e.g. `seccompProfile: unconfined`) is accepted as a
shorthand for `seccompProfile: {type: unconfined}`.




{{< highlight yaml >}}
security:
    seccompProfile:
        type: localhost # Seccomp profile type.
        localhostProfile: audit.json # Name of the seccomp profile to apply, declared by a `SeccompProfileConfig` document
{{< /highlight >}}


| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`type` |ContainerSeccompProfile |Seccomp profile type.<br><br>`default` applies the containerd default seccomp profile. `unconfined` applies no<br>seccomp filter at all, which some workloads need, e.g. a nested container runtime<br>creating session keyrings. `localhost` applies the profile named by `localhostProfile`.  |`default`<br />`unconfined`<br />`localhost`<br /> |
|`localhostProfile` |string |Name of the seccomp profile to apply, declared by a `SeccompProfileConfig` document<br>(or the deprecated `.machine.seccompProfiles` field).<br><br>Required with, and only allowed with, `type: localhost`. Updating the referenced<br>profile restarts the container with the new profile. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
localhostProfile: audit.json
{{< /highlight >}}</details> | |








## network {#ContainerConfig.network}

ContainerNetwork configures the container's network namespace.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`mode` |ContainerNetworkMode |Network mode.<br><br>`none` gives the container its own empty network namespace with no host access.<br>`host` shares the host network namespace, so the container sees every interface and<br>can bind any port.<br>`bridge` gives the container its own network namespace, with `interfaces` connected to<br>host bridges.  |`none`<br />`host`<br />`bridge`<br /> |
|`interfaces` |<a href="#ContainerConfig.network.interfaces.">[]ContainerNetworkInterface</a> |Interfaces of the container's network namespace, required with the `bridge` mode.<br><br>Each interface is a veth pair: one end is inside the container, the other is a port<br>of the host bridge `link`.  | |




### interfaces[] {#ContainerConfig.network.interfaces.}

ContainerNetworkInterface is a container interface connected to a host bridge.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`name` |string |Name of the interface inside the container.<br><br>Must not be one the kernel creates in every network namespace: `lo`, or a tunnel fallback<br>device such as `sit0`, `tunl0` or `gre0`. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
name: eth0
{{< /highlight >}}</details> | |
|`link` |string |Name of the host bridge to connect the interface to. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
link: br0
{{< /highlight >}}</details> | |
|`addressing` |<a href="#ContainerConfig.network.interfaces..addressing">ContainerAddressing</a> |Addressing of the interface.  | |




#### addressing {#ContainerConfig.network.interfaces..addressing}

ContainerAddressing configures the addressing of a container interface.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`static` |<a href="#ContainerConfig.network.interfaces..addressing.static">ContainerStaticAddressing</a> |Static addresses and routes.  | |




##### static {#ContainerConfig.network.interfaces..addressing.static}

ContainerStaticAddressing configures static addresses and routes.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`addresses` |[]Prefix |Addresses with their prefix length. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
addresses:
    - 10.5.0.10/24
{{< /highlight >}}</details> | |
|`routes` |<a href="#ContainerConfig.network.interfaces..addressing.static.routes.">[]ContainerRoute</a> |Routes via the interface, added in order.<br><br>No two routes of the container may share a destination, nor share one with the prefix route<br>the kernel adds for an IPv4 address of an earlier or the same interface.  | |




###### routes[] {#ContainerConfig.network.interfaces..addressing.static.routes.}

ContainerRoute is a route via a container interface.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`destination` |Prefix |Destination prefix; the default route for the gateway's address family if empty. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
destination: 10.0.0.0/8
{{< /highlight >}}</details> | |
|`gateway` |Addr |Gateway address; an on-link route if empty.<br><br>Must be on-link: covered by an address of the interface or by an earlier route without a<br>gateway, unless it is an IPv6 link-local address. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
gateway: 10.5.0.1
{{< /highlight >}}</details> | |














## resources {#ContainerConfig.resources}

ContainerResources configures cgroup v2 resource limits.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`limits` |<a href="#ContainerConfig.resources.limits">ContainerResourceLimits</a> |Hard ceilings the container cannot exceed.  | |




### limits {#ContainerConfig.resources.limits}

ContainerResourceLimits are hard ceilings.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`cpu` |string |CPU ceiling in millicores, mapped onto cgroup v2 `cpu.max`.<br><br>`1000m` is one core. The ceiling also sets the container's `cpu.weight`, as the kubelet<br>weighs a pod by its CPU request: under contention the container gets a share<br>proportional to its ceiling, and the containers root weighs as the sum of the ceilings of<br>the running containers, never less than one core. A container without a CPU ceiling gets the minimum weight: it<br>only gets CPU time the other workloads leave idle. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
cpu: 1500m
{{< /highlight >}}</details> | |
|`memory` |string |Memory ceiling, mapped onto cgroup v2 `memory.max`.<br><br>Exceeding it OOM-kills the container. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
memory: 512MiB
{{< /highlight >}}</details> | |
|`swap` |string |Swap ceiling, mapped onto cgroup v2 `memory.swap.max`.<br><br>`0` keeps the container's memory out of swap entirely, so its memory ceiling is enforced<br>by the OOM killer rather than by swapping. Unset leaves the container free to use the<br>node's swap. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
swap: "0"
{{< /highlight >}}</details> | |








## lifecycle {#ContainerConfig.lifecycle}

ContainerLifecycle configures how Talos starts, runs and stops the container.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`dependsOn` |<a href="#ContainerConfig.lifecycle.dependsOn">ContainerDependsOn</a> |Conditions which must be satisfied before the container is started.  | |
|`healthCheck` |<a href="#ContainerConfig.lifecycle.healthCheck">ContainerHealthCheck</a> |Probe deciding whether the running container is healthy.<br><br>Without a health check, a running container is healthy. With one, it is reported as<br>pending until the first check passes, and as degraded once `failureThreshold` consecutive<br>checks fail. A failing check never restarts the container. Health gates other containers<br>which list this one in `lifecycle.dependsOn.containers`.<br><br>The probe connects to `127.0.0.1` inside the container's network namespace. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
healthCheck:
    # Probe by sending an HTTP GET request to the port.
    http:
        port: 8080 # Port to connect to on the container's loopback address.
        path: /healthz # Request path.
    interval: 10s # Interval between checks.
    timeout: 1s # Time after which a single check is considered failed.
{{< /highlight >}}</details> | |
|`stopTimeout` |Duration |Time the container gets to exit after SIGTERM before it is killed with SIGKILL.<br><br>It applies whenever Talos stops the container: on shutdown, reboot and upgrade, when it is<br>replaced after a change or restarted with `talosctl restart`, and when it is removed.<br>Defaults to 10s. Must be greater than 0 and at most 4m.<br>Changing it replaces the running container, which is still stopped with its previous timeout. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
stopTimeout: 30s
{{< /highlight >}}</details> | |
|`restart` |<a href="#ContainerConfig.lifecycle.restart">ContainerRestart</a> |How the container is restarted after it exits.  | |




### dependsOn {#ContainerConfig.lifecycle.dependsOn}

ContainerDependsOn gates container startup on external conditions.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`paths` |[]string |Host paths which must exist before the container starts.<br><br>Polled, so a path that never appears leaves the container waiting indefinitely. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
paths:
    - /var/mnt/web-content
{{< /highlight >}}</details> | |
|`network` |[]string |Network readiness conditions which must be satisfied.  |`addresses`<br />`connectivity`<br />`hostname`<br />`etcfiles`<br /> |
|`time` |bool |Whether the clock must be synchronized before the container starts.  | |
|`containers` |<a href="#ContainerConfig.lifecycle.dependsOn.containers.">[]ContainerDependency</a> |Other containers, by document name, which must be running first, or have succeeded.<br><br>An entry is either the name of a container which must be running and healthy, or a name with<br>a condition.<br><br>On shutdown, reboot and upgrade, the container is stopped before them, as long as that fits<br>into the time the shutdown gives the containers. The order applies to the containers on the<br>same node only.<br><br>Cycles are rejected when the machine configuration is applied. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
containers:
    - name: migrate
      condition: succeeded
    - db
{{< /highlight >}}</details> | |




#### containers[] {#ContainerConfig.lifecycle.dependsOn.containers.}

ContainerDependency is a container which must be running, or have succeeded, first.



{{< highlight yaml >}}
lifecycle:
    dependsOn:
        containers:
            - name: migrate
              condition: succeeded
            - db
{{< /highlight >}}


| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`name` |string |Name of the ContainerConfig document.  | |
|`condition` |ContainerDependencyCondition |`running` (the default) waits for the container to be running and healthy, `succeeded` for<br>it to have exited with code 0 and not to be restarted, e.g. a container preparing what this one<br>needs. It is checked again on every boot, as the containers run again.  |`running`<br />`succeeded`<br /> |








### healthCheck {#ContainerConfig.lifecycle.healthCheck}

ContainerHealthCheck configures a probe which decides whether a running container is healthy.

Exactly one of tcp, http or grpc must be set.




{{< highlight yaml >}}
lifecycle:
    healthCheck:
        # Probe by sending an HTTP GET request to the port.
        http:
            port: 8080 # Port to connect to on the container's loopback address.
            path: /healthz # Request path.
        interval: 10s # Interval between checks.
        timeout: 1s # Time after which a single check is considered failed.
{{< /highlight >}}


| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`tcp` |<a href="#ContainerConfig.lifecycle.healthCheck.tcp">ContainerTCPHealthCheck</a> |Probe by opening a TCP connection to the port.<br><br>The check passes if the connection is established.  | |
|`http` |<a href="#ContainerConfig.lifecycle.healthCheck.http">ContainerHTTPHealthCheck</a> |Probe by sending an HTTP GET request to the port.<br><br>The check passes if the response status is in the 200-399 range.  | |
|`grpc` |<a href="#ContainerConfig.lifecycle.healthCheck.grpc">ContainerGRPCHealthCheck</a> |Probe by calling the gRPC health checking protocol (`grpc.health.v1.Health/Check`) on the port.<br><br>The check passes if the reported status is `SERVING`.  | |
|`initialDelay` |Duration |Delay after the container starts before the first check runs.<br><br>Defaults to `0s`.  | |
|`interval` |Duration |Interval between checks.<br><br>Defaults to `10s`.  | |
|`timeout` |Duration |Time after which a single check is considered failed.<br><br>Defaults to `1s`, and may not exceed the interval.  | |
|`failureThreshold` |uint32 |Number of consecutive failed checks after which the container is reported degraded.<br><br>Defaults to `3`.  | |




#### tcp {#ContainerConfig.lifecycle.healthCheck.tcp}

ContainerTCPHealthCheck probes a TCP port.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`port` |uint16 |Port to connect to on the container's loopback address.  | |






#### http {#ContainerConfig.lifecycle.healthCheck.http}

ContainerHTTPHealthCheck probes an HTTP endpoint.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`port` |uint16 |Port to connect to on the container's loopback address.  | |
|`path` |string |Request path.<br><br>Defaults to `/`. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
path: /healthz
{{< /highlight >}}</details> | |






#### grpc {#ContainerConfig.lifecycle.healthCheck.grpc}

ContainerGRPCHealthCheck probes a gRPC health service.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`port` |uint16 |Port to connect to on the container's loopback address.  | |
|`service` |string |Service name to pass in the health check request.<br><br>Empty asks for the overall health of the server.  | |








### restart {#ContainerConfig.lifecycle.restart}

ContainerRestart configures how the container is restarted after it exits.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`policy` |ContainerRestartPolicy |When the container is restarted after it exits.<br><br>`always` restarts it after every exit, `on-failure` after it failed (a non-zero exit code<br>or a failure to start), and `never` runs it once.<br>A container which is not restarted keeps its outcome until its configuration changes or it<br>is removed, and runs again after a reboot or a restart of machined.<br>`talosctl restart` only signals the container, so it doesn't run such a container again.  |`always`<br />`on-failure`<br />`never`<br /> |
|`maxRetries` |int |How many times a failed container is restarted at most, with the `on-failure` policy.<br><br>Unset restarts it until it succeeds.  | |
|`delay` |Duration |Time to wait after the container exited before it is restarted.<br>Defaults to 5s. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
delay: 5s
{{< /highlight >}}</details> | |
|`maxDelay` |Duration |Longest time to wait before a restart.<br><br>The delay doubles with each restart of a container which ran for a shorter time than this,<br>up to this. Defaults to the delay, so the delay doesn't grow. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
maxDelay: 1m0s
{{< /highlight >}}</details> | |










