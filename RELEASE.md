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
