---
description: |
    KubeFlannelCNIConfig deploys Flannel CNI to the cluster.
    Flannel CNI is a simple and easy way to configure a layer 3 network fabric designed for Kubernetes.
    Delete this document to disable Flannel CNI in the cluster.
title: KubeFlannelCNIConfig
---

<!-- markdownlint-disable -->









{{< highlight yaml >}}
apiVersion: v1alpha1
kind: KubeFlannelCNIConfig
backendType: vxlan # Type of the Flannel backend to use.
backendPort: 4789 # UDP port used by Flannel for encapsulating traffic (if the backend type requires encapsulation).
backendMTU: 1420 # Transport MTU to be used for the pod network.
# Extra arguments for 'flanneld'.
extraArgs:
    - --iface-can-reach=192.168.1.1
kubeNetworkPoliciesEnabled: true # Deploys kube-network-policies along with Flannel.
# Command-line arguments for kube-network-policies.
kubeNetworkPoliciesArgs:
    - --hostname-override=$(MY_NODE_NAME)
    - --v=2
    - --metrics-bind-address=127.0.0.1:9080
healthzPort: 8081 # Port of the flanneld health check server.
{{< /highlight >}}


| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`backendType` |string |Type of the Flannel backend to use.<br><br>See Flannel documentation for supported backend types.<br>The default value in generated machine configuration is "vxlan".  | |
|`backendPort` |uint16 |UDP port used by Flannel for encapsulating traffic (if the backend type requires encapsulation).<br><br>The default value in generated machine configuration is 4789.  | |
|`backendMTU` |uint32 |Transport MTU to be used for the pod network.<br><br>Flannel will subtract encapsulation overhead from this MTU to calculate<br>the MTU of the pod interface.<br>If not set, the default is auto-detection of MTU by Flannel.<br>If KubeSpan is enabled, and the value is not set, defaults to KubeSpan MTU.  | |
|`backendExtraConfig` |Unstructured |Extra configuration for Flannel backend.<br><br>The content of this field depends on the backend type used.<br>The value of this field will be patched into Flannel configuration 'Backend' section as-is.  | |
|`resources` |<a href="#KubeFlannelCNIConfig.resources">ResourcesConfig</a> |Resources configuration for Flannel main container.  | |
|`extraArgs` |[]string |Extra arguments for 'flanneld'.<br><br>Argument values are not treated as secrets: the command line of every process can be<br>read with the `os:reader` role (`talosctl processes`). Pass secrets in files instead. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
extraArgs:
    - --iface-can-reach=192.168.1.1
{{< /highlight >}}</details> | |
|`kubeNetworkPoliciesEnabled` |bool |Deploys kube-network-policies along with Flannel.<br><br>This enables Kubernetes Network Policies support in the cluster.  | |
|`kubeNetworkPoliciesArgs` |[]string |Command-line arguments for kube-network-policies.<br><br>If set to a non-empty list, the arguments are passed to kube-network-policies exactly as specified,<br>replacing the default arguments completely.<br>If not set or set to an empty list, the default arguments are used: "--hostname-override=$(MY_NODE_NAME)" and "--v=2".<br><br>The environment variable MY_NODE_NAME is set to the name of the node,<br>so "--hostname-override=$(MY_NODE_NAME)" should always be included.<br>kube-network-policies always starts a metrics server, by default on ":9080" (all addresses),<br>use "--metrics-bind-address=127.0.0.1:9080" to restrict it to the host loopback interface. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
kubeNetworkPoliciesArgs:
    - --hostname-override=$(MY_NODE_NAME)
    - --v=2
    - --metrics-bind-address=127.0.0.1:9080
{{< /highlight >}}</details> | |
|`healthzPort` |uint16 |Port of the flanneld health check server.<br><br>When set, flanneld serves `/healthz` and `/readyz` on this port on the host loopback interface (127.0.0.1),<br>and the Flannel pods get liveness and readiness probes, so that a rolling update of the<br>Flannel DaemonSet waits for Flannel to be ready on each node before proceeding to the next one.<br>The port must not be used by any other process on the host network: flanneld fails to start otherwise.<br><br>If not set, the health check server and the probes are disabled.<br>The default value in generated machine configuration is 8081. <details><summary>Show example(s)</summary>{{< highlight yaml >}}
healthzPort: 8081
{{< /highlight >}}</details> | |




## resources {#KubeFlannelCNIConfig.resources}

ResourcesConfig represents the pod resources.




| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`requests` |Unstructured |Requests configures the reserved cpu/memory resources. <details><summary>Show example(s)</summary>resources requests.:{{< highlight yaml >}}
requests:
    cpu: 1
    memory: 1Gi
{{< /highlight >}}</details> | |
|`limits` |Unstructured |Limits configures the maximum cpu/memory limits a pod can use. <details><summary>Show example(s)</summary>resources limits.:{{< highlight yaml >}}
limits:
    cpu: 2
    memory: 2500Mi
{{< /highlight >}}</details> | |








