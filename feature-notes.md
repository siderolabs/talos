**Problem**

Currently the kube-api-server can be backed by a L2 VIP,
which works by having one machine anounce itself after winning the etcd leader election.

problem: a single machine holds the whole traffic.

**BGP anycast address**

Multiple machines can announce the same IP address and the BGP
routes will balance the traffic between members.

Missing part: currently there's no way to know if the API server is up.
So if the api server goes down the traffic will still flow to the dead machine machine.

**Solution**

Use the logic from the L2 VIP logic to determine if the api server is healthy or not.
When the kube-server is up, the machine should automatically attach the address to the
configured interface to announce that it's available to serve traffic.
When the server goes down, the machine should remove the address.

A new document to enable the feature:
```yaml
apiVersion: v1alpha1
kind: AnycastVIPConfig # good name?
name: 10.3.4.5/32
link: lo
```

**Implementation**

A new anycast virtual ip operator should be added.

**Testing**

Probably can be tested as Noel added the full bgp test framework.
Use the talosctl cluster create with the virtual bgp router.
Some anycast tests probably already exist and can be used as reference.

**Manual testing (darwin, `--with-bgp`)**

`--with-bgp` works on darwin: it starts an embedded gobgp fabric peer (`talosctl bgp-launch`) on the host,
listening on :179 and accepting dynamic neighbors from the cluster CIDR, nodes peer with it at `10.5.0.1`.
Log: `~/.talos/clusters/talos-default/bgp.log` (or `/var/root/.talos/...` if sudo resets HOME).

Limitations on darwin:

- the host doesn't install BGP-learned routes into its FIB (zebra is linux-only, bgp_launch_other.go,
  and plain `--with-bgp` doesn't use it anyway), so a worker sending to the VIP via its default gw (the mac) goes nowhere
- a worker can't learn the VIP over BGP either: the fabric peer group requires peer ASN 65001 for all nodes,
  and the VIP route re-advertised to a worker already has 65001 in AS_PATH -> rejected as an AS loop
- so darwin tests the control plane side (health gating, address on `lo`, BGP announce/withdraw),
  plus "the VIP answers" from a worker with a manual route. Real fabric ECMP/failover needs `--with-bgp-clos` on Linux
  (it already sets up a static anycast VIP on `lo` in qemu.go `closNodeConfig`, could be switched to `AnycastVIPConfig`).

Gotcha found: `routerID` must be set explicitly. Without it the router ID is derived from the IPv4 addresses
on the advertised links (bgp/runtime.go:312-330); with `advertise: [lo]` that's only the VIP, so
all CPs get the same router ID, and when the VIP is removed there are no candidates left,
the controller logs "router-id could not be determined, preserving the running instance" (bgp.go:242)
and skips reconciling -> the VIP stays advertised. TODO: see "BGP router ID" under node address exclusion.

The VIP must be outside the node CIDR, otherwise the worker ARPs for it and CPs answer (Linux answers ARP for `lo` addresses),
which bypasses BGP.

Patch `anycast-cp.yaml` (single CP, routerID = CP IP):

```yaml
apiVersion: v1alpha1
kind: BGPInstanceConfig
name: fabric
localASN: 65001
routerID: 10.5.0.2
advertise:
  - lo
neighbors:
  - address: 10.5.0.1
    peerASN: 65000
---
apiVersion: v1alpha1
kind: AnycastVIPConfig
name: 10.250.0.1
link: lo
```

Create (needs `dt` + `_out` kernel/initramfs from this branch, `--with-bootloader=false` boots them directly):

```sh
sudo dt cluster create dev --provisioner qemu --memory 4096 --cpus 4 --memory-workers 2100 --cpus-workers 2 --workers 1 --controlplanes 1 \
  --cidr 10.5.0.0/24 \
  --registry-mirror docker.io=http://10.5.0.1:4999 \
  --registry-mirror registry.k8s.io=http://10.5.0.1:5001 \
  --registry-mirror k8s.gcr.io=http://10.5.0.1:5002 \
  --registry-mirror gcr.io=http://10.5.0.1:5003 \
  --registry-mirror ghcr.io=http://10.5.0.1:5004 \
  --registry-mirror 10.5.0.1:5005=http://10.5.0.1:5005 \
  --with-bootloader=false --install-image=my-image \
  --with-bgp \
  --config-patch-control-plane @anycast-cp.yaml
```

With 3 CPs (`10.5.0.2-.4`, worker `.5`): drop `--config-patch-control-plane`, set `routerID: ROUTER_ID` in the patch and apply per node:

```sh
for ip in 10.5.0.2 10.5.0.3 10.5.0.4; do
  talosctl -n $ip patch mc --patch @<(sed "s/ROUTER_ID/$ip/" anycast-cp.yaml)
done
```

Check the CP side:

```sh
talosctl -n 10.5.0.2 get operatorspecs                    # anycast-vip/lo operator
talosctl -n 10.5.0.2 get addresses | grep 10.250          # lo/10.250.0.1/32 once apiserver is Ready
talosctl -n 10.5.0.2 get bgppeerstatuses                  # Established, advertised 1
talosctl -n 10.5.0.2 logs controller-runtime | grep -i anycast
```

Health gating: watch addresses + `bgppeerstatuses --watch` and run `talosctl -n 10.5.0.2 service kubelet restart`.
The StaticPodStatus is torn down when the kubelet stops -> address removed, advertised 1 -> 0, back after the pod is Ready.

From the worker (`10.5.0.3` with 1 CP), `talosctl debug` runs in the host netns with all caps:

```sh
talosctl -n 10.5.0.3 debug docker.io/nicolaka/netshoot --args /bin/bash
# inside:
ip route get 10.250.0.1                       # via 10.5.0.1 (the mac) -> no route there
ip route add 10.250.0.1/32 via 10.5.0.2       # 3 CPs: nexthop via 10.5.0.2 nexthop via 10.5.0.3 nexthop via 10.5.0.4
ip route get 10.250.0.1                       # which CP this flow hashes to
ping -c3 10.250.0.1
curl -sk https://10.250.0.1:6443/version      # -k: VIP isn't in the apiserver cert SANs
```

The manual route doesn't follow BGP, so failover can't be tested from the worker on darwin, only on the CP side.
Remove with `ip route del 10.250.0.1/32` (or reboot the worker).

**Node address exclusion**

L2 VIP and the new anycast VIP should not appear as node's addresses
as the address is not unique for that node.
Anything that uses a node address to mean "this node" ends up reaching a random controlplane node instead.
With health gating the address also comes and goes, which would churn the node addresses and discovery.

Reported in the issue:

- jaymzmac: VIP on a `DummyLinkConfig` showed up in `talosctl get members` addresses,
  and etcd + other control plane components used it instead of the node IP.
  Workaround: `cluster.etcd.advertisedSubnets` + `KubeNodeConfig.nodeIP.validSubnets`.
  Asks to always exclude `AnycastVIPConfig` addresses.
- onedr0p: ran it for a week, reverted. Even with the subnet workarounds the VIP leaked into:
  1. default `NodeAddress`: boot race, `dummy0` has its static IP before `bond0` gets DHCP,
     and the default is never replaced while the address stays on the host
  2. `/etc/hosts`: the hostname mapped to the VIP (it uses the default address)
  3. discovery: with `resolveMemberNames: true` the node name resolved to the VIP,
     apid dials nodes by name -> request for one node can land on another. Workaround: `resolveMemberNames: false`.
  Asks to exclude from: NodeAddress election, discovery, `/etc/hosts`, etcd, kubelet.
  Also confirms health gating matters (bootstrap needed a `/readyz` gate).
- pehlert: same problem with routed /31 uplink addresses published to discovery,
  KubePrism on other nodes uses them as upstreams and they fail ~half the time (#15176).
  Suggests a general subnet filter on what a node publishes -> separate feature, out of scope here.

Current code:

- `NodeAddressController` (node_address.go:132-176) keeps every global scope address on an up link.
  `lo` and dummy links count as up (`OperStateUnknown`), so the VIP ends up in default/current/routed/accumulative.
- L2 VIP is only excluded explicitly from etcd (etcd/config.go:56-77) and kubelet nodeIP (k8s/nodeip_config.go:74-86),
  both via `NetworkVirtualIPConfigs()`. It gets away without the rest because only one node holds it
  and it shows up after the default address is already picked.
- `AnycastVIPConfig` intentionally doesn't implement `NetworkVirtualIPConfig` (otherwise the L2 VIP operator would pick it up),
  so it gets none of the etcd/kubelet exclusions automatically.
- Consumers: discovery (cluster/local_affiliate.go, routed/current with the NoK8s filter),
  `/etc/hosts` (network/etcfile.go, default), etcd, kubelet nodeIP, cert SANs (accumulative), and more.

Fix: make sure the addresses are dropped in the `NodeAddressController`, before default/current/routed are computed.
That covers etcd, kubelet, discovery and `/etc/hosts` in one place.

To keep the certs working after the VIP is dropped from the node addresses
it needs to be added back for api and kubernetes (api_cert_sans.go:105, kubernetes_cert_sans.go:105),
either by keeping it in the accumulative addresses or by adding the VIPs to the SANs explicitly.
If the VIP is the cluster endpoint host, it's already in the kube-apiserver SANs.

BGP router ID: same problem, different place. Without an explicit `routerID` the BGP controller derives it from the lowest IPv4
address on the advertised links (bgp/runtime.go:312-330, reads `AddressStatus` directly, not node addresses,
so the `NodeAddressController` fix doesn't cover it). With the VIP on an advertised link it becomes the router ID:
duplicate on every CP, and since the VIP comes and goes, the ID changes (session reset) or disappears
(controller skips the instance and the VIP stays advertised, see manual testing).
Fix: exclude anycast VIP addresses from the router ID candidates, but keep advertising them.
If no candidates are left the instance should fail clearly (or require `routerID`), at minimum document it on the doc.

**Manual testing notes**

talosctl -n 10.5.0.2 get bgppeerstatuses doesn't chance even when the kubeapi server is restarted.
lo/10.250.0.1/32 address disappears as expected when the api server goes down.


```
NODE       *   NAMESPACE   TYPE            ID                VERSION   INSTANCE   PEER       PEER AS   STATE         SINCE                    RECEIVED
10.5.0.2   +   network     BGPPeerStatus   fabric/10.5.0.1   4         fabric     10.5.0.1   65000     ESTABLISHED   "2026-12-16T11:26:19Z"   1
```