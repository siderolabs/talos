---
description: |
    AnycastVIPConfig is a config document to configure an anycast virtual IP for the Kubernetes API server.
    Anycast virtual IP can be used to back the KubeAPI with an anycast IP.
    Use it only on controlplane nodes, in routed (Layer 3) networks.
    The virtual IP is assigned to the link on every controlplane node at once, while the local Kubernetes API server is ready.
    It is assigned as a host address (/32 or /128) and is never used as the node address.
    To announce it, advertise the link with a routing protocol, e.g. in the `BGPInstanceConfig` `advertise` field.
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






