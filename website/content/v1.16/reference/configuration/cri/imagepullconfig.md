---
description: |
    ImagePullConfig configures image pulls done by Talos.
    ImagePullConfig applies to the images pulled by Talos itself (e.g. etcd, kubelet, installer,
    Talos containers, and images pulled via the Talos API), and to image signature verification.

    It doesn't apply to the images pulled by CRI (Kubernetes pods).
title: ImagePullConfig
---

<!-- markdownlint-disable -->









{{< highlight yaml >}}
apiVersion: v1alpha1
kind: ImagePullConfig
enforceDestinationPolicy: false # Enforce the destination policy on the requests sent during image pulls.
{{< /highlight >}}


| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`enforceDestinationPolicy` |bool |Enforce the destination policy on the requests sent during image pulls.<br><br>The policy restricts where a registry can send Talos to with redirects, token realms and<br>layer URLs: only public IPs, and IPs of the same class (e.g. private) as the registry<br>endpoint itself are allowed, and HTTPS can't be downgraded to HTTP.<br><br>If set to `false`, the requests which violate the policy are allowed, and a warning is logged.<br><br>Defaults to `true`.  | |






