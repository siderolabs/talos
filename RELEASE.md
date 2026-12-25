# Release Policy

## Release Cadence

Talos Linux ships three minor releases (`vX.Y.0`) per year, roughly every 4 months, aligned with the Kubernetes release cycle:

| Release window | Typical GA date |
| -------------- | --------------- |
| Spring         | late April      |
| Summer         | late August     |
| Winter         | late December   |

Each minor release goes through several pre-releases before general availability (GA):

1. **Alpha** (`vX.Y.0-alpha.N`): published shortly after the previous minor release; development snapshots.
2. **Beta** (`vX.Y.0-beta.N`): two beta versions are published before the release candidate.
3. **Release candidate** (`vX.Y.0-rc.N`): published about two weeks before GA.
4. **GA** (`vX.Y.0`).

A detailed schedule for the upcoming release can be found in the [GitHub repository issues](https://github.com/siderolabs/talos/issues), where the relevant issue is pinned.

## Support Lifecycle

Every minor release is supported with patch releases for **8 months** after its GA date:

| Phase       | Duration                   | Patch release cadence |
| ----------- | -------------------------- | --------------------- |
| Active      | first 4 months after GA    | every 2 weeks         |
| Maintenance | next 4 months (months 5–8) | every 4 weeks         |
| End of life | after 8 months             | none                  |

Because a new minor release ships every 4 months, at any point in time exactly two minor releases are supported:
the latest one is in the active phase, and the previous one is in the maintenance phase.
A minor release reaches end of life at about the time the second minor release after it ships.
For example, if the latest release is `vX.Y.Z`, the supported releases are `vX.Y.x` and `vX.Y-1.x`.

In case of a critical issue (for example, a security vulnerability), an out-of-band patch release may be made available for both supported minor releases.

Security updates are provided only for supported releases.
See [Security](SECURITY.md) for more information on how to report security issues.
Users running an end-of-life release should upgrade to a supported minor release to keep receiving bug and security fixes.

## Release Schedule

For released versions, the GA date is the actual date and the support dates follow from it (4 and 8 months after GA).
Dates for future releases are planned and may shift.
The status changes when a new minor release ships, which may be a few days off the calculated dates.

| Release | GA date            | Active support until | End of support (security fixes) | Status      |
| ------- | ------------------ | -------------------- | ------------------------------- | ----------- |
| v1.10   | 2025-04-30         | 2025-08-30           | 2025-12-30                      | End of life |
| v1.11   | 2025-09-01         | 2026-01-01           | 2026-05-01                      | End of life |
| v1.12   | 2025-12-22         | 2026-04-22           | 2026-08-22                      | End of life |
| v1.13   | 2026-04-27         | 2026-08-27           | 2026-12-27                      | End of life |
| v1.14   | 2026-09-03         | 2027-01-03           | 2027-05-03                      | Maintenance |
| v1.15   | 2026-12-23         | 2027-04-23           | 2027-08-23                      | Active      |
| v1.16   | late April 2027    | late August 2027     | late December 2027              | Planned     |
| v1.17   | late August 2027   | late December 2027   | late April 2028                 | Planned     |
| v1.18   | late December 2027 | late April 2028      | late August 2028                | Planned     |

## Timeline

```mermaid
gantt
    title Talos Linux support timeline
    dateFormat YYYY-MM-DD
    axisFormat %b %Y
    tickInterval 4month

    section v1.12
    Active (patches every 2 weeks)      :done,   2025-12-22, 2026-04-22
    Maintenance (patches every 4 weeks) :done,   2026-04-22, 2026-08-22

    section v1.13
    Active (patches every 2 weeks)      :done,   2026-04-27, 2026-08-27
    Maintenance (patches every 4 weeks) :done,   2026-08-27, 2026-12-27

    section v1.14
    Active (patches every 2 weeks)      :done,   2026-09-03, 2027-01-03
    Maintenance (patches every 4 weeks) :        2027-01-03, 2027-05-03

    section v1.15
    Active (patches every 2 weeks)      :active, 2026-12-23, 2027-04-23
    Maintenance (patches every 4 weeks) :        2027-04-23, 2027-08-23

    section v1.16
    Active (patches every 2 weeks)      :active, 2027-04-27, 2027-08-27
    Maintenance (patches every 4 weeks) :        2027-08-27, 2027-12-27

    section v1.17
    Active (patches every 2 weeks)      :active, 2027-08-27, 2027-12-27
    Maintenance (patches every 4 weeks) :        2027-12-27, 2028-04-27

    section v1.18
    Active (patches every 2 weeks)      :active, 2027-12-21, 2028-04-21
    Maintenance (patches every 4 weeks) :        2028-04-21, 2028-08-21
```

In the diagram, gray bars are phases that have ended, highlighted bars are active phases (patches every 2 weeks), and the remaining bars are maintenance phases (patches every 4 weeks).
The vertical line marks today; dates of future releases are approximate.

## Components

Talos Linux is built from many upstream projects, each with its own release schedule and support policy.
A component is pinned to one upstream release line per Talos minor release, following these rules:

- The upstream release line should be supported for the whole 8-month lifetime of the Talos release.
  If it is not, Talos moves to a newer upstream line in a patch release before upstream support ends.
  QEMU is the exception, as its upstream support is always shorter than that (see below).
- New upstream release lines are picked up until the Talos release candidate, about two weeks before GA.
  Kubernetes and Go are the exceptions: Talos GA waits for the matching Kubernetes release, and the summer Talos release waits for the August Go release.
- After GA, Talos patch releases only pick up patch releases of the same upstream line, except when the first rule applies.

### Component Policy

| Component     | Upstream releases                                          | Upstream support                                                      | Talos policy                                                                                |
| ------------- | ---------------------------------------------------------- | --------------------------------------------------------------------- | ------------------------------------------------------------------------------------------- |
| [Kubernetes]  | every 4 months: April, August, December                    | 14 months                                                             | the latest minor release by default; the latest and 5 previous minor releases are supported |
| [Linux]       | every 9–10 weeks; one LTS a year, in October–December      | LTS: at least 2 years                                                 | the new LTS in each December release, kept until the next December release                  |
| [Go]          | every 6 months: February, August                           | until the second next release, about 12 months                        | the latest release; summer releases always ship the August one                              |
| [containerd]  | every 4 months: April, August, December; one LTS a year    | regular: 8 months; LTS: at least 2 years                              | the latest LTS                                                                              |
| [runc]        | every 6 months: planned for April and October, often later | three latest minor releases; the oldest gets high severity fixes only | the latest release                                                                          |
| [etcd]        | no fixed schedule, more than a year between minor releases | three latest minor releases                                           | the latest release                                                                          |
| [QEMU]        | every 4 months: April, August, December                    | stable updates usually only until the next release, about 4 months    | the latest release                                                                          |
| [libvirt]     | monthly, 11 releases a year                                | no fixed term; maintenance branches exist if a distribution needs one | the latest release                                                                          |
| [systemd]     | about every 3 months                                       | stable branches, maintained as needed                                 | the latest release (`systemd-udevd`, `systemd-boot`, `systemd-stub`)                        |
| [OpenSSL]     | every 6 months: April, October; LTS in April of odd years  | regular: 13 months; LTS: at least 5 years                             | the latest release                                                                          |
| [CNI plugins] | no fixed schedule                                          | not defined                                                           | the latest release                                                                          |
| [Flannel]     | no fixed schedule                                          | not defined                                                           | the latest release                                                                          |
| [CoreDNS]     | no fixed schedule                                          | not defined                                                           | the version used by the matching Kubernetes release, or newer                               |

"The latest" means the latest at the time of the Talos release candidate.

QEMU and libvirt are shipped as [system extensions](https://github.com/siderolabs/extensions) for Talos Hypervisor.

Out-of-tree kernel modules limit when Talos can move to a new Linux LTS, as they have to support it first:

- [OpenZFS] declares the maximum supported kernel version in each release.
- [NVIDIA drivers] have LTS branches (supported for 3 years) and production branches (supported for 1 year); Talos provides both.
  A production branch can reach end of life during the lifetime of a Talos release, so use the LTS branch to avoid switching branches in a patch release.
- [DRBD] has no fixed release schedule.

### Alignment with Upstream Schedules

This table shows which upstream release line is expected in each Talos release, if the upstream projects keep to their schedules:

| Component  | Spring (late April)   | Summer (late August)  | Winter (late December) |
| ---------- | --------------------- | --------------------- | ---------------------- |
| Kubernetes | April release         | August release        | December release       |
| Linux      | same LTS as in winter | same LTS as in winter | new LTS                |
| Go         | February release      | August release        | August release         |
| containerd | latest LTS            | latest LTS            | latest LTS             |
| runc       | October release       | April release         | October release        |
| QEMU       | December release      | August release        | August release         |
| OpenSSL    | April release         | April release         | October release        |

- **Go**: the summer Talos release must ship with the August Go release, even though it comes out only one to three weeks before Talos GA.
  Upstream support for the February Go release ends the next February, about two months before the summer Talos release reaches end of life.
  To be ready for it, Talos switches to the Go release candidate, available from mid-June, no later than the first Talos beta.
- **containerd**: a regular release is supported for 8 months, the same as a Talos release, so it would reach end of life
  before the Talos release which ships it. This is why Talos uses only LTS releases.
- **QEMU**: the April and December releases usually come out after the Talos release candidate, so the next Talos release picks them up or a newer one.
  Upstream stable updates end before the Talos release does, but Talos keeps the same QEMU release line for its whole lifetime.

### Component Versions

Release lines shipped in the supported Talos releases (see the release notes for the exact versions):

| Component  | v1.14     | v1.15     |
| ---------- | --------- | --------- |
| Kubernetes | 1.32–1.37 | 1.33–1.38 |
| Linux      | 6.18 LTS  | 7.3 LTS   |
| Go         | 1.26      | 1.27      |
| containerd | 2.3 LTS   | 2.3 LTS   |
| runc       | 1.5       | 1.6       |
| etcd       | 3.7       | 3.7       |
| QEMU       | 11.1      | 11.1      |
| libvirt    | 12.7      | 12.10     |
| systemd    | 261       | 262       |
| OpenSSL    | 3.6       | 4.1       |

Talos v1.14 was released before this policy was adopted, so its Go and OpenSSL release lines do not follow it.

[Kubernetes]: https://kubernetes.io/releases/
[Linux]: https://www.kernel.org/category/releases.html
[Go]: https://go.dev/doc/devel/release
[containerd]: https://github.com/containerd/containerd/blob/main/RELEASES.md
[runc]: https://github.com/opencontainers/runc/blob/main/RELEASES.md
[etcd]: https://etcd.io/docs/latest/op-guide/versioning/
[QEMU]: https://www.qemu.org/docs/master/devel/stable-process.html
[libvirt]: https://libvirt.org/downloads.html
[systemd]: https://github.com/systemd/systemd/blob/main/docs/BACKPORTS.md
[OpenSSL]: https://openssl-library.org/policies/releasestrat/
[CNI plugins]: https://github.com/containernetworking/plugins/releases
[Flannel]: https://github.com/flannel-io/flannel/releases
[CoreDNS]: https://github.com/coredns/coredns/releases
[OpenZFS]: https://github.com/openzfs/zfs/releases
[NVIDIA drivers]: https://docs.nvidia.com/datacenter/tesla/drivers/supported-drivers-and-cuda-toolkit-versions.html
[DRBD]: https://github.com/LINBIT/drbd
