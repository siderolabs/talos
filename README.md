<!-- markdownlint-disable MD041 -->

<p align="center">
  <h1 align="center">Talos Linux</h1>
  <p align="center">A modern OS for Kubernetes, virtual machines, and containers.</p>
  <p align="center">
    <a href="https://github.com/siderolabs/talos/releases/latest"><img alt="Release" src="https://img.shields.io/github/release/siderolabs/talos.svg?logo=github&logoColor=white"></a>
    <a href="https://github.com/siderolabs/talos/releases?q=prerelease%3Atrue"><img alt="Pre-release" src="https://img.shields.io/github/v/tag/siderolabs/talos.svg?include_prereleases&sort=semver&filter=v*-*&label=pre-release&logo=github&logoColor=white"></a>
    <a href="https://www.bestpractices.dev/projects/7340"><img src="https://www.bestpractices.dev/projects/7340/badge" alt="OpenSSF badge"></a>
  </p>
</p>

---

**Talos** is a modern OS for running Kubernetes, virtual machines, and containers: secure, immutable, and minimal.
Talos is fully open source, production-ready, and supported by the people at [Sidero Labs](https://www.SideroLabs.com/).
All system management is done via an API - there is no shell or interactive console.

All three are managed through the Talos API:

- **Kubernetes**: Talos runs each node of a Kubernetes cluster, control plane or worker, and manages the kubelet.
  Control plane nodes also run etcd.
- **Virtual machines**, with [Talos Hypervisor](https://docs.siderolabs.com/hypervisor/overview/what-is-talos-hypervisor): each virtual machine is declared in the machine configuration, and Talos runs it with KVM through libvirt and QEMU.
  Kubernetes is optional on a hypervisor host.
- **Containers**, with [Talos Containers](https://docs.siderolabs.com/talos/v1.15/reference/configuration/container/containerconfig): OCI containers are declared in the machine configuration and run by Talos directly, outside Kubernetes.
  They can run on a Kubernetes node or on a machine with Kubernetes turned off.

Benefits include:

- **Security**: Talos reduces your attack surface: It's minimal, hardened, and immutable.
  All API access is secured with mutual TLS (mTLS) authentication.
- **Predictability**: Talos eliminates configuration drift, reduces unknown factors by employing immutable infrastructure ideology, and delivers atomic updates.
- **Evolvability**: Talos simplifies your architecture, increases your agility, and always delivers current stable Kubernetes and Linux versions.

## Documentation

For instructions on deploying and managing Talos, see the [Documentation](https://docs.siderolabs.com/talos).
To run virtual machines, see the [Talos Hypervisor documentation](https://docs.siderolabs.com/hypervisor/overview/what-is-talos-hypervisor).

## Community

- Support: Questions, bugs, feature requests [GitHub Discussions](https://github.com/siderolabs/talos/discussions)
- Slack: Join our [slack channel](https://taloscommunity.slack.com/). Request access via [inviter.co](https://inviter.co/sidero-labs-community).
- Twitter: [@SideroLabs](https://twitter.com/SideroLabs)

If you're interested in this project and would like to help in engineering efforts or have general usage questions, we are happy to have you!
We hold a monthly meeting that all audiences are welcome to attend.

We would appreciate your feedback so that we can make Talos even better!
To do so, you can take our [survey](https://docs.google.com/forms/d/1TUna5YTYGCKot68Y9YN_CLobY6z9JzLVCq1G7DoyNjA/viewform).

### Office Hours

- When: Second Monday of every month at 16:30 UTC.
- Where: [Google Meet](https://meet.google.com/ivb-kjfm-jfc).

> Note: You can convert the meeting hours to your [local time](https://everytimezone.com/s/599e61d6).

## Contributing

Contributions are welcomed and appreciated!
See [Contributing](CONTRIBUTING.md) for our guidelines.

## License

<a href="https://github.com/siderolabs/talos/blob/main/LICENSE">
  <img alt="GitHub" src="https://img.shields.io/github/license/siderolabs/talos">
</a>

Some software we distribute is under the General Public License family of licenses or other licenses that require we provide you with the source code.
If you would like a copy of the source code for this software, please contact us via email: info at SideroLabs.com.
