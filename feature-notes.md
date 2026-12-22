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

---

# Networking background (a primer)

This explains the concepts behind BGP anycast and the BGP integration tests, starting from the basics.
Each section builds on the previous ones; there's a glossary at the end.
The examples use the `--with-bgp` cluster from the manual testing notes above
(nodes in `10.5.0.0/24`, the host at `10.5.0.1`, VIP `10.250.0.1`).

## 1. Addresses, prefixes and subnets

- An IPv4 address is 32 bits, written as four numbers: `10.5.0.2`.
- A **prefix** (CIDR notation) is an address plus how many leading bits are fixed.
  `10.5.0.0/24` means "the first 24 bits are `10.5.0`, the last 8 can be anything", so 256 addresses, `10.5.0.0`–`10.5.0.255`.
- `/32` fixes all 32 bits, so it means exactly one address. VIPs and node loopbacks are advertised as `/32`s ("host routes").
- A **subnet** is a prefix used for one network segment. All qemu nodes of a `--with-bgp` cluster are in `10.5.0.0/24`.
- When several routes match a destination, the **most specific** (longest prefix) wins.
  A `/32` route for the VIP beats the `/24` for the subnet, which beats the default route `0.0.0.0/0`.

## 2. Two layers: switching (L2) and routing (L3)

**Layer 2 (Ethernet):** machines on the same segment (the same switch, or in the tests the same Linux bridge
on the host) talk directly using MAC addresses. To send to an IP in its own subnet, a machine broadcasts
"who has 10.5.0.3?" (**ARP**, Address Resolution Protocol), the owner replies with its MAC,
and the packet goes straight there. No router involved.

**Layer 3 (IP routing):** to reach an IP *outside* its own subnet, a machine hands the packet to a router
(its **gateway**), which forwards it on. Every hop decides where to send it next using its routing table.

That's why the VIP must be outside the node CIDR: if the VIP were in `10.5.0.0/24`, a worker would treat it
as local, ARP for it, and the control planes would answer (Linux answers ARP for any of its addresses,
including ones on `lo`). The traffic would go to whichever CP answered, bypassing BGP entirely.

## 3. Routing tables

Every Linux machine has a routing table (`ip route`, in Talos `talosctl get routes`).
Each entry has a destination prefix, a next hop and/or outgoing interface, and a metric:

```
default via 10.5.0.1 dev eth0        # anything not matched below: send to the host
10.5.0.0/24 dev eth0                 # the local subnet: deliver directly (ARP)
10.250.0.1 via 10.5.0.2 dev eth0     # the VIP: send to CP 10.5.0.2
```

- **Next hop / gateway:** the next router to hand the packet to. It must be directly reachable (in a local subnet).
- **Default route:** `0.0.0.0/0`, matches everything, used when nothing more specific does.
- **Metric (priority):** tie-breaker between routes to the same destination, lower wins.
  Talos installs BGP-learned routes with metric 20 (`BGPRouteMetric`).

Routes get into the table in three ways:

- **connected:** automatically, for the subnet of each address on an interface
- **static:** written by hand or in config
- **dynamic:** installed by a routing protocol such as BGP

## 4. Why a routing protocol

Static routes don't adapt. If `10.250.0.1 via 10.5.0.2` is hardcoded and that CP dies, traffic keeps going to it.
That's exactly the manual `ip route add` in the darwin notes, and why failover couldn't be tested that way.
A routing protocol lets machines tell each other what they can reach, and update or take that back as things change.

## 5. BGP basics

**BGP** (Border Gateway Protocol) is the routing protocol the internet runs on. It is also widely used inside data centers.

- Two BGP **speakers** configured to talk to each other form a **session** over TCP port 179.
  The other side is the **peer** or **neighbor**. The session state that matters is **Established**
  (up and exchanging routes), shown in `BGPPeerStatus`.
- Over the session they send updates: "I can reach prefix X, send it to me" (**advertise / announce**)
  and "I can no longer reach X" (**withdraw**).
- BGP doesn't discover what to announce by itself; each speaker is told. In Talos,
  `BGPInstanceConfig` `advertise: [lo]` means "announce the addresses on `lo`". The anycast operator adds and removes
  the VIP on `lo`, and the BGP controller turns that into announce and withdraw.
- The session stays Established while routes come and go. That's why only the `advertised` count
  in `BGPPeerStatus` changes when the VIP is withdrawn.
- **Router ID:** each speaker identifies itself with a 32-bit ID written like an IPv4 address.
  It must be unique among the speakers that talk to each other. If it isn't set, Talos picks the lowest IPv4
  address on the advertised links. With `advertise: [lo]` that's the VIP, the gotcha in the manual testing notes.

**RIB vs FIB:** routes a BGP speaker learns go into its **RIB** (Routing Information Base), BGP's own internal table.
Learning a route doesn't make packets go there: the route also has to be installed into the kernel routing table,
the **FIB** (Forwarding Information Base). Talos's BGP controller does both on the node: learned routes show up
as `RouteStatus` with protocol `bgp`. The gobgp fabric peer in the tests by default only keeps the RIB (see zebra, section 9).

## 6. Autonomous systems and ASNs

An **autonomous system (AS)** is a network under one administration; on the internet, an ISP or a company.
Each AS has a number, the **ASN**.

- Public ASNs are assigned by registries. Like private IP ranges, there are private ASN ranges for internal use:
  64512–65534 and 4200000000–4294967294. The tests use 65000 for the fabric and 65001+ for nodes.
- **eBGP** (external BGP) is a session between different ASNs, **iBGP** (internal) between the same ASN.
  They follow different rules (for example an iBGP speaker won't pass a route learned from one iBGP peer on to another),
  which is one reason data centers usually use eBGP everywhere. All the test setups are eBGP: fabric 65000, nodes 65001+.
- In a data center an AS doesn't mean an organization. Each switch, or even each server, commonly gets its own
  private ASN, purely so that BGP's rules work out (see the next section).

## 7. AS_PATH and loop prevention

Every route carries an **AS_PATH**: the list of ASNs it has passed through. When a speaker advertises a route
to an eBGP peer, it adds its own ASN to the front. (A shorter AS_PATH is also one of the ways BGP picks the best route.)

**Loop prevention:** a speaker that receives a route with its own ASN in the AS_PATH rejects it.
The route has already been through this AS, so accepting it could create a routing loop.

In the `--with-bgp` setup:

```
CP 10.5.0.2 (AS 65001) announces 10.250.0.1/32      AS_PATH: 65001
fabric (AS 65000) passes it on to the worker        AS_PATH: 65000 65001
worker (AS 65001) finds 65001 in the path        -> rejects the route
```

There's no real loop; the worker just shares the CP's ASN, because the fabric peer only accepts ASN 65001 from every node.
The CLOS setup gives each node its own ASN (65001, 65002, ...), so this doesn't happen there.
Routers often have an override to accept their own ASN (commonly called `allowas-in`); Talos's BGP config doesn't have one.

## 8. Next hop

**Who's involved.** A **speaker** is any machine running BGP. The VIP example has three:

- the CP `10.5.0.2` (Talos's BGP controller)
- the fabric `10.5.0.1` (gobgp on the host)
- the worker `10.5.0.5` (Talos's BGP controller)

The CP and the worker each have a session only with the fabric, not with each other.

**What a route is.** An advertised route is one BGP message saying "this prefix can be reached through here".
It has the prefix (`10.250.0.1/32`) plus attributes. Two attributes matter here:
the AS_PATH (section 7) and the **next hop**, the address to send packets for that prefix to.

**Why the next hop has to be set.** The receiver turns the route into a routing table entry,
`10.250.0.1/32 via <next hop>` (section 3). Without a next hop it would know the prefix exists
but not where to send packets. BGP carries the next hop explicitly in the message instead of
assuming "send it to whoever told you". The reason is the relay step below: there the
"whoever told you" choice isn't the only option, and not always the best one.

**Step by step:**

1. The CP has the VIP on `lo` and announces it to the fabric:
   "`10.250.0.1/32`, next hop `10.5.0.2`". The CP gives its own address because it *is* the destination.
2. The fabric learns "`10.250.0.1/32` via `10.5.0.2`". With zebra (section 9) it would also install that in the host kernel.
3. The fabric relays the route to the worker. It now has to pick a next hop for the worker, and it has two choices:
   - **its own address**, "via `10.5.0.1`" (**next-hop-self**). The worker sends VIP packets to the host,
     and the host forwards them to the CP. That only works if the host kernel has a route to the VIP (zebra).
   - **the original address**, "via `10.5.0.2`". The worker sends straight to the CP over the shared bridge,
     and the host isn't in the traffic path at all.

Over eBGP the default is next-hop-self. In a real network the worker usually can't reach the CP directly:
they're in different racks and subnets, and the worker can only reach its own switch. The relaying router is
a direct neighbor of the receiver, so pointing at itself always works. Keeping the original next hop only
works when all three are on one shared subnet, which happens to be the case in the `--with-bgp` cluster.

**What gobgp does (checked in its source, `internal/pkg/table/path.go`, `UpdatePathAttrs`):**
when it relays a route learned from one eBGP peer to another eBGP peer, it **always** sets the next hop to its own address.
So the worker would get "VIP via `10.5.0.1`", and without zebra the host would drop those packets.

A **route server** is a special BGP role (used at internet exchange points) that relays routes between its clients
*without* changing the next hop and without adding its own ASN. It's a matchmaker, not part of the traffic path.
In gobgp, a peer marked as a route-server client gets routes completely unchanged.
With that, the worker would get "VIP via `10.5.0.2`" and send traffic straight to the CP over the bridge.

## 9. Zebra

The name comes from GNU Zebra and its successors Quagga and FRR (the most common open-source routing suite).
They are split into protocol daemons (`bgpd`, `ospfd`, ...) that work out routes, and a daemon called `zebra`
that installs the chosen routes into the kernel routing table. "Zebra" is now often used loosely to mean
"the part that writes routes into the kernel", i.e. RIB to FIB.

In the tests, `talosctl bgp-launch --bgp-zebra` makes the gobgp fabric peer also install the routes it learns
into the **host's** routing table (your laptop or the CI runner). It uses Linux netlink, so it's Linux-only
(`bgp_launch_other.go` on macOS), and today it's only turned on in CLOS mode.

Without it, the host's gobgp knows the VIP route, but the host kernel has no route to it.
Packets for the VIP that arrive at the host (for example from a worker following its default route) go nowhere.
That's the first darwin limitation in the manual testing notes.

## 10. ECMP, BFD, graceful restart

- **ECMP** (Equal-Cost Multi-Path), or **multipath**: when several equally good routes to the same prefix exist,
  the kernel installs all their next hops and spreads traffic across them. It hashes each flow (addresses, ports)
  to one next hop, so a single TCP connection stays on one path while different connections spread out.
  This is what makes anycast load-balance. `BGPInstanceConfig` `multipath` turns it on.
  When a path disappears, the flows on it move to the remaining paths; existing TCP connections to a withdrawn CP break
  and the clients reconnect.
- **BFD** (Bidirectional Forwarding Detection): small hello packets exchanged every few hundred milliseconds.
  BGP's own keepalives take up to 90 seconds by default (the hold time) to notice a dead peer.
  BFD notices in under a second (300ms × 3 in the CLOS tests) and tells BGP to drop the session.
- **Graceful restart:** if a peer's BGP process restarts but its forwarding keeps working,
  its neighbors keep its routes for a while instead of withdrawing them immediately.

## 11. Anycast and the VIPs

- **Unicast:** one address, one machine. The normal case.
- **Anycast:** several machines announce the same address, and routing sends each client to one of them
  (the nearest, or with ECMP, spread across equally good ones). DNS root servers and CDNs work this way.

Talos's existing **L2 VIP** (`Layer2VIPConfig`): exactly one CP, the winner of an etcd election, holds the VIP
and tells the segment "this IP is at my MAC" with a gratuitous ARP. All traffic hits that one machine.
On failover another CP wins the election and sends its own ARP. It only works within a single L2 segment.

The **BGP anycast VIP** (this feature): every healthy CP puts the VIP on `lo` and BGP announces it,
so routers ECMP across all healthy CPs. Health gating withdraws the VIP when kube-apiserver isn't ready,
so routers stop sending traffic to that CP.

Why `lo`: the loopback interface is always up and not tied to a physical NIC. Linux accepts packets for any of
its addresses on any interface, so an address on `lo` is reachable through whichever uplink traffic arrives on.
In routed setups it's the standard place for a machine's own identity address and for anycast addresses.

## 12. Data center topologies: Clos / leaf-spine

A **Clos network** is named after Charles Clos, who described it in 1953 for telephone switching.
In modern data centers it's the **leaf-spine** layout:

```
       spine1          spine2
       /  |  \        /  |  \
   leaf1  leaf2  leaf3            (top-of-rack switches; each leaf connects to every spine)
   |  |   |  |   |  |
     servers ...
```

Every leaf connects to every spine, so any two servers are the same number of hops apart and there are several
equal paths between them (ECMP). These networks usually run BGP on every link (RFC 7938) instead of having
large L2 segments: each link is a small routed connection.

**BGP to the host:** the servers themselves run BGP to their top-of-rack switch(es) and announce their own addresses
(loopback `/32`s, anycast VIPs). That's the environment this feature is for.
The **fabric** is the switch network; the **fabric peer** in the tests is gobgp on the host playing the top-of-rack switch.

## 13. Numbered vs unnumbered BGP

- **Numbered:** each side of the link has a configured IP address (for example `10.5.0.2` and `10.5.0.1`),
  and the neighbor is configured by that address. "Numbered" means the interfaces have IP numbers.
- **Unnumbered:** the link has no IPv4 addresses at all. Both sides use the IPv6 link-local address
  (`fe80::...`) that every IPv6 interface gets automatically, find each other through IPv6 Router Advertisements,
  and the neighbor is configured by interface name (`NeighborLinkConfig`). IPv4 routes are carried with
  an IPv6 next hop (RFC 8950). It saves allocating and configuring an address pair for each of hundreds of links.

## 14. The two test topologies

### `--with-bgp` ("numbered" in the test suite)

```
             host (your mac / the CI runner)
     gobgp fabric peer, AS 65000, listening on 10.5.0.1
                          |
     -------------- bridge 10.5.0.0/24 --------------    (one shared L2 segment)
        |             |             |             |
   CP 10.5.0.2   CP 10.5.0.3   CP 10.5.0.4   worker 10.5.0.5
   AS 65001      AS 65001      AS 65001      AS 65001
```

- A normal cluster: every node has `net0` on the shared bridge and can reach the others directly over L2.
  BGP is an add-on: nodes have no BGP config at create time, and each test patches a `BGPInstanceConfig` live onto one node.
- The fabric accepts sessions from any address in the cluster CIDR (dynamic neighbors), but only with peer ASN 65001.
  It announces `10.200.0.0/24` to everyone.
- No zebra: the host kernel doesn't install the routes gobgp learns.
- Works on macOS.

For anycast VIP this means the CP side can be fully tested (address on `lo`, announce/withdraw, `advertised` count),
but the worker can't learn the VIP (AS_PATH, section 7). Even if it could, gobgp would set the next hop to the host,
which has no kernel route to the VIP (sections 8 and 9).

### `--with-bgp-clos` ("full CLOS")

```
              host: gobgp fabric peer + zebra (Linux only)
            /            |              |              \
        bridge         bridge         bridge          bridge      (one per node uplink)
          |              |              |               |
     CP1 AS 65001   CP2 AS 65002   CP3 AS 65003   worker AS 65004
     lo: own /32    lo: own /32    lo: own /32    lo: own /32
         + VIP          + VIP          + VIP
```

- No `net0` and no shared L2: each node only has point-to-point uplink(s) to the host, with unnumbered BGP over them.
  A node's only routable address is its loopback `/32` on `lo`, reachable only because BGP announces it.
  talosctl being able to reach the nodes at all proves BGP works.
- Every node has its own ASN and the fabric accepts any ASN, so nodes learn each other's routes.
- Zebra on the host: the host kernel has routes to all loopbacks and the VIP, with ECMP across the CPs.
- Node config is baked in at create time, because a node is unreachable until BGP is up.
- The CPs currently carry the k8s API VIP as a static address on `lo` (not health gated),
  a candidate to switch to `AnycastVIPConfig`.
- Linux only, because of zebra.

### Could the numbered setup test worker reachability?

Yes, with changes to the test fabric peer only (no Talos changes):

1. Fix the AS_PATH rejection: set the fabric's peer group to `PeerAsn: 0` (accept any ASN, as CLOS already does)
   and give each node a different `localASN` in the test.
2. Fix forwarding, either by:
   - enabling zebra in numbered mode (Linux CI only), or
   - making the fabric a route server for the nodes. The next hop stays the CP's own address, so the worker sends
     straight to the CP over the bridge and the host isn't involved; this also works on macOS.
     Catch: a route server normally passes each client only its best path, so the worker sees one CP at a time
     (no ECMP). That's still enough to test failover: when that CP withdraws, the worker's route moves to another CP.

The next-hop behavior is confirmed in gobgp's source (section 8). Still to try in a real cluster: `PeerAsn: 0` with
numbered dynamic neighbors, and re-running the existing numbered tests, since they share the same fabric peer.

## Glossary

| Term | Meaning |
|---|---|
| ARP | L2 protocol to find the MAC address for an IP in the local subnet |
| AS / ASN | Autonomous system, a network under one control / its number |
| AS_PATH | List of ASNs a route has passed through; used for loop prevention and path selection |
| BFD | Fast (sub-second) failure detection between BGP peers |
| BGP | Routing protocol for exchanging reachable prefixes between peers |
| Clos / leaf-spine | Data center layout where every leaf switch connects to every spine switch |
| eBGP / iBGP | BGP between different ASNs / within the same ASN |
| ECMP / multipath | Spreading traffic over several equally good next hops |
| Established | BGP session state meaning up and exchanging routes |
| Fabric | The switch network connecting the servers; in the tests, the host's gobgp |
| FIB | The kernel routing table that actually forwards packets |
| Graceful restart | Keep a restarting peer's routes for a while instead of withdrawing them |
| L2 / L3 | Ethernet switching by MAC address / IP routing between subnets |
| Next hop | Where to send packets for a route; must be directly reachable |
| Numbered / unnumbered | BGP over configured IP addresses / over IPv6 link-local by interface name |
| Prefix / CIDR | Address plus fixed-bit count, e.g. `10.5.0.0/24`; `/32` is one address |
| RIB | BGP's internal table of learned routes |
| Route server | BGP speaker that relays routes without changing next hop or AS_PATH |
| Router ID | Unique 32-bit ID of a BGP speaker, written like an IPv4 address |
| Zebra | The component that installs learned routes into the kernel (RIB to FIB) |
