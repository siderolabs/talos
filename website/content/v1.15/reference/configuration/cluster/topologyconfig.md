---
description: |
    TopologyConfig is a config document to configure node topology.
    TopologyConfig is a config document to configure node topology.
title: TopologyConfig
---

<!-- markdownlint-disable -->









{{< highlight yaml >}}
apiVersion: v1alpha1
kind: TopologyConfig
labelKubernetesNode: true # Label the Kubernetes node with the resolved region and zone
# Sources are used to configure the topology of the node.
source:
    - # Platform topology source is used to configure the topology of the node using platform configuration.
      platform: {}
    - # Network topology source is used to configure the topology of the node based on network configuration.
      network:
        172.20.0.0/16:
            provider: talos-director
            region: us-lax-1
            zone: us-lax-1a
        172.21.0.0/16:
            provider: talos-director
            region: us-lax-1
            zone: us-lax-1b
    - # Static topology source is used to configure the topology of the node using static configuration.
      static:
        provider: baremetal # Provider defines the cloud provider for the cluster.
        region: rack-2 # Region defines the cloud region for the cluster.
        zone: dell-sled-4 # Zone defines the cloud zone for the cluster.
{{< /highlight >}}


| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`labelKubernetesNode` |bool |Label the Kubernetes node with the resolved region and zone<br>(`topology.kubernetes.io/region` and `topology.kubernetes.io/zone`).<br><br>Disabled by default. Empty values are not applied, and labels set in the machine<br>configuration take precedence.<br><br>Do not enable it if a cloud controller manager also manages these labels:<br>both would update the same labels and may keep overwriting each other.  | |
|`source` |<a href="#TopologyConfig.source.">[]TopologySourceConfig</a> |Sources are used to configure the topology of the node.<br><br>Sources are evaluated in order, and the first source that resolves a topology is used.<br>A config patch replaces the whole list, as appending would change the precedence.  | |




## source[] {#TopologyConfig.source.}

TopologySourceConfig defines a source of topology configuration for a node.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`network` |TopologyNetworkConfig |Network topology source is used to configure the topology of the node based on network configuration.  | |
|`platform` |<a href="#TopologyConfig.source..platform">PlatformTopologySourceConfig</a> |Platform topology source is used to configure the topology of the node using platform configuration.  | |
|`static` |<a href="#TopologyConfig.source..static">StaticTopologySourceConfig</a> |Static topology source is used to configure the topology of the node using static configuration.  | |




### platform {#TopologyConfig.source..platform}

PlatformTopologySourceConfig defines a source of topology configuration using platform configuration.
Must remain empty - it's a marker, the actual configuration is provided by the platform.










### static {#TopologyConfig.source..static}

StaticTopologySourceConfig defines a source of topology configuration using static configuration.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`provider` |string |Provider defines the cloud provider for the cluster.  | |
|`region` |string |Region defines the cloud region for the cluster.  | |
|`zone` |string |Zone defines the cloud zone for the cluster.  | |










