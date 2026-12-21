---
description: KubeExternalManifestConfig configures a Kubernetes manifest which is
    downloaded from a URL.
title: KubeExternalManifestConfig
---

<!-- markdownlint-disable -->









{{< highlight yaml >}}
apiVersion: v1alpha1
kind: KubeExternalManifestConfig
name: example-cni # Name of manifest.
url: https://www.example.com/manifest1.yaml # Kubernetes manifest definition, via the URL to download it from.
{{< /highlight >}}


| Field | Type | Description | Value(s) |
|-------|------|-------------|----------|
|`name` |string |Name of manifest.  | |
|`headers` |map[string]string |Optional HTTP headers to use when downloading the manifest.<br><br>Credentials for the download, such as an `Authorization` header, belong here rather than in the `url`.  | |
|`url` |URL |Kubernetes manifest definition, via the URL to download it from.<br>Please note that Talos does not watch URL contents, and might download<br>the manifest only once, during the boot.<br><br>Pass credentials for the download in `headers` instead of the URL. Credentials in the URL itself<br>(the user info or the query string) are redacted when read with the `os:reader` role, but a<br>secret in the URL path can't be told apart from the rest of the path and is not.  | |






