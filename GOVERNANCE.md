# How we decide what goes into Talos Linux

Talos is open source, and people outside the core team change it every month.
In 2026, about 80 of them wrote around 150 of the almost 1,500 changes on the main branch, and about 60 of those were features.

We also decline features, sometimes when the code already works.
This page explains who decides, what we look at, and what it costs to keep a feature.

## Who decides

Talos is developed by a team of maintainers who work at Sidero Labs.
They plan each release, review every change and decide what is merged.
There is no outside board and no vote.

The discussion is public.
When we decline a feature, we give the reason in the issue or the pull request.
The one exception is a contribution closed under the [AI policy](AI_POLICY.md), which may be closed without a detailed explanation.

When maintainers disagree, we keep discussing until we reach consensus.
That can take a proof of concept, an experiment or more discussion, and sometimes we postpone the decision.

## How we choose what to work on

We plan in cycles of about four months, one for each [minor release](RELEASE.md).
The plan for a cycle is a pinned issue in the [Talos repository](https://github.com/siderolabs/talos/issues), and the rest stays in the backlog.

Bugs always come before features.
We strive for a zero-bug policy, and that includes security issues.
We fix a bug as soon as possible when there is a clear way to fix it, the fix doesn't require a redesign, and it can be backported.

These things move a request up:

- **Security and bugs:** problems that affect running clusters.
- **Kubernetes and Linux:** each Talos release follows a Kubernetes release, so that work has a fixed date.
- **Dependencies:** we try to ship the latest versions of everything Talos bundles, so keeping dependencies up to date is an important part of each development cycle.
- **Demand:** when only one person has asked for a feature, we may put it on hold to see whether others need it too.
- **Order of work:** some features need another one first. Moving a virtual machine between hosts, for example, needs a cluster-wide view of virtual machines.

Requests from paying Sidero Labs customers get more weight when we set priorities.
Their demand can move up a feature that we would have built anyway.
It never changes whether we accept one: a feature that doesn't fit the design and direction of Talos is declined, no matter who asks for it.

"Not now" is a real answer.
It means that we may want the feature, but we are working on something else.

Sometimes a request, or a group of related requests, needs a larger redesign of the Talos code first.
We may then put a one-off feature on hold until the redesign is ready, because the new design can support it better, along with other features.

The rewrite of the block device subsystem is an example.
We had many requests about managing local storage that we couldn't fulfill with the old design.
The rewrite took almost a year to land, and it let us add user volumes, raw volumes, swap and more.

## What we look at in a feature

A good idea with good code can still fail one of these questions.

| Question | What we look for | Example |
| -------- | ---------------- | ------- |
| Does it belong in the operating system? | Talos is minimal and manages a node. If something runs well as a pod, a container, an extension or a script that uses the Talos API, we prefer that. | A routing daemon was proposed as an extension. Its author found that a static pod was simpler ([extensions #977](https://github.com/siderolabs/extensions/pull/977)). |
| Does it fit the design? | Talos is driven by its machine configuration and keeps no other state. The image is fixed and measured at build time. We add an API action only when a controller can't do the job. | A command to repair RAID arrays that Talos didn't create was declined ([talos #14834](https://github.com/siderolabs/talos/pull/14834)). |
| What problem does it solve, and for how many people? | We ask about the problem before the solution. A feature for one setup is hard to justify. | We can't support every way to drain a node in `talosctl`, but the API lets you build your own ([talos #13643](https://github.com/siderolabs/talos/pull/13643)). |
| Is it secure? | New code on the host is new attack surface. | Loading custom SELinux policy at run time was declined. The author came back with a design that uses predefined options ([talos #14810](https://github.com/siderolabs/talos/pull/14810)). |
| Can we maintain it? | It needs integration tests where they are possible, and we have to understand it well enough to fix it without the author. | See [what it costs to keep a feature](#what-it-costs-to-keep-a-feature). |

## Before you write code

1. **Describe the problem in an issue.** Say what you are trying to do and why today's options don't work.
2. **Agree on the design with a maintainer.** A large pull request with no design discussion may be declined for its design, even if the code is good.
3. **Plan the tests.** A feature that can be integration-tested should come with an integration test, or with a way to add one. If that isn't possible, unit tests should cover most of the code, and the documentation should say clearly that the integration test is missing. Regressions are then fixed by people who have access to that environment. The OpenStack platform is an example: we don't run automated integration tests on it, so community members who can run it fix and test regressions.
4. **Open the pull request.** Follow the [contributing guide](CONTRIBUTING.md) and the [AI policy](AI_POLICY.md), sign off your commits, and include tests and documentation.
5. **Work through the review.** A maintainer may rework the change to get it merged. You stay its author.

Small fixes can skip the first two steps.

New features go into the next minor release.
Patch releases get bug fixes, security updates and new hardware support through kernel options.

We answer on a best-effort basis, with no promised response time.
An issue with no activity for 180 days is marked stale and then closed, unless someone comments.

If a feature pull request arrives without an agreed design, we move the discussion to an issue and close the pull request after 30 days without agreement.
It can be reopened once the design is settled.

## What it costs to keep a feature

Merging a feature is a decision to maintain it.
The author writes it once, and the maintainers carry it through every release after that.

- **Releases:** we support two minor releases at a time, each for eight months. In 2026 we shipped almost 40 stable releases.
- **Updates underneath:** in 2026, the main branch took more than 30 Linux kernel updates and more than 15 Kubernetes updates, pre-releases included. Any of them can break a feature.
- **Compatibility:** newer versions of Talos read older machine configurations, so a field we add stays with us for years.
- **Tests:** at the end of 2026 we had about 30 integration test workflows, and new features add to them.
- **Support:** questions, bug reports, security reports and documentation come to the maintainers.

Two features from outside contributors show what this looks like.
We were glad to merge both.

- **Secure time sync (NTS):** merged in March 2026. In June 2026 we had to fix the first boot of machines whose clock is badly wrong, because the certificate check failed there.
- **Network probes:** merged in January 2026. By December 2026, maintainers had changed that code seven more times, for new features, a fix, refactoring and lint updates.

Most contributors move on after their change is merged, and that's fine.
It's also why we ask whether we can maintain a feature ourselves.

## When the answer is no

A no is about the change and not about the person.
It usually means one of three things: not in Talos, not with this design, or not now.

You may still be able to do what you need:

- **On top of Talos:** run it as a pod or a Talos container, or build it on the Talos API.
- **As a system extension:** see [the next section](#system-extensions).
- **In your own image:** build a custom Talos image with your changes.

You can raise a declined feature again when something has changed, such as more people needing it or a simpler design.

## System extensions

Extensions are the easier way in, because each one is optional and stays out of the base system.
At the end of 2026, people outside Sidero Labs looked after about half of the extensions in our maintainers list.

- **Core:** fully supported and tested by Sidero Labs.
- **Extra:** supported on a best-effort basis.
- **Contrib:** supported by the community. We disable a contrib extension if it stops building.

We ask why the software has to be an extension and can't run as a pod.
We also want it built from source, and as small as possible, because extensions become part of the boot image.

To take over an extension that needs a maintainer, open an issue in the [extensions repository](https://github.com/siderolabs/extensions).

## Source code and license

The Talos source code is licensed under the [Mozilla Public License 2.0](LICENSE) (MPL-2.0), and it will stay under that license.
Software that we bundle, such as the Linux kernel, keeps its own license.

Any feature that is available in the Talos source code will stay available there.
The only exception is a feature that we remove from Talos altogether, as [the next section](#how-features-are-removed) describes.

Our builds are reproducible.
Anyone can build a Talos image from the source code and get the same image, byte for byte, as the one Sidero Labs distributes.
The exceptions are the VHD and VMDK images for Azure and VMware, because the tools that create those formats don't give the same result each time.
To verify one of those, build the raw image, compare its checksum and convert it.

## How features are removed

We deprecate a feature before we remove it, so that people have time to move.
The interactive installer, for example, was deprecated in Talos 1.12 and removed in 1.13.

We may also remove a feature when nobody can maintain it or it blocks other work.
We announce that in the release notes at least one minor release ahead.
