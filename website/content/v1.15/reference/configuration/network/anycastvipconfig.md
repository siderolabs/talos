---
description: |
    AnycastVIPConfig is a config document to configure an anycast virtual IP for the Kubernetes API server.
    Anycast virtual IP configuration should be used only on controlplane nodes to provide a virtual IP for the Kubernetes API server.
    It requires the network to accept route announcements from the nodes (e.g. BGP peering with the upstream routers),
    and works on Layer 3 (routed) networks without a shared Layer 2 segment.
    Any other use cases are not supported and may lead to unexpected behavior.
    The virtual IP is assigned on every controlplane node at the same time (no leader election),
    but only while the local Kubernetes API server is healthy; it is removed when the API server becomes unhealthy.
    The address is assigned as a host address (/32 for IPv4, /128 for IPv6) to the specified link.
    To announce the virtual IP to the network, the link should be advertised with a routing protocol, e.g. via `BGPInstanceConfig` `advertise` field.
    The virtual IP is never used as the node address (e.g. for etcd, kubelet, or discovery).
title: AnycastVIPConfig
---

<!-- markdownlint-disable -->









{{< highlight yaml >}}
apiVersion: v1alpha1
kind: AnycastVIPConfig
name: 10.3.4.5 # IP address to be assigned as an anycast VIP.
link: lo # Name of the link to assign the VIP to.
{{< /highlight >}}


| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`name` |string |IP address to be assigned as an anycast VIP. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
name: 10.3.4.5
{{< /highlight >}}{{< highlight yaml >}}
name: fd00::5
{{< /highlight >}}</details> | |
|`link` |string |Name of the link to assign the VIP to.<br><br>Usually this is a loopback (`lo`) or a dummy link which is advertised by the routing protocol. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
link: lo
{{< /highlight >}}{{< highlight yaml >}}
link: dummy0
{{< /highlight >}}</details> | |






