// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package k8stemplates

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
)

// FlannelClusterRoleTemplate returns the template of the ClusterRole
// for the flannel CNI plugin.
func FlannelClusterRoleTemplate(spec *k8s.BootstrapManifestsConfigSpec) runtime.Object {
	rules := []rbacv1.PolicyRule{
		{
			APIGroups: []string{""},
			Resources: []string{"pods", "nodes"},
			Verbs:     []string{"get", "list", "watch"},
		},
		{
			APIGroups: []string{""},
			Resources: []string{"nodes/status"},
			Verbs:     []string{"patch"},
		},
	}

	if spec.FlannelKubeNetworkPoliciesEnabled {
		rules = append(rules, []rbacv1.PolicyRule{
			{
				// flanneld itself doesn't need namespaces, only kube-network-policies does
				APIGroups: []string{""},
				Resources: []string{"namespaces"},
				Verbs:     []string{"get", "list", "watch"},
			},
			{
				APIGroups: []string{"networking.k8s.io"},
				Resources: []string{"networkpolicies"},
				Verbs:     []string{"list", "watch"},
			},
			{
				APIGroups: []string{"policy.networking.k8s.io"},
				Resources: []string{"adminnetworkpolicies", "baselineadminnetworkpolicies"},
				Verbs:     []string{"list", "watch"},
			},
		}...)
	}

	return &rbacv1.ClusterRole{
		APIVersion: rbacv1.SchemeGroupVersion.String(),
		Kind:       "ClusterRole",
		Name:       "flannel",
		Labels: map[string]string{
			"k8s-app": "flannel",
		},
		Rules: rules,
	}
}

// FlannelClusterRoleBindingTemplate returns the template of the
// ClusterRoleBinding for the flannel CNI plugin.
func FlannelClusterRoleBindingTemplate() runtime.Object {
	return &rbacv1.ClusterRoleBinding{
		APIVersion: rbacv1.SchemeGroupVersion.String(),
		Kind:       "ClusterRoleBinding",
		Name:       "flannel",
		Labels: map[string]string{
			"k8s-app": "flannel",
		},
		RoleRef: rbacv1.RoleRef{
			APIGroup: rbacv1.SchemeGroupVersion.Group,
			Kind:     "ClusterRole",
			Name:     "flannel",
		},
		Subjects: []rbacv1.Subject{
			{
				Kind:      "ServiceAccount",
				Name:      "flannel",
				Namespace: "kube-system",
			},
		},
	}
}

// FlannelServiceAccountTemplate returns the template of the
// ServiceAccount for the flannel CNI plugin.
func FlannelServiceAccountTemplate() runtime.Object {
	return &corev1.ServiceAccount{
		APIVersion: corev1.SchemeGroupVersion.String(),
		Kind:       "ServiceAccount",
		Name:       "flannel",
		Namespace:  "kube-system",
		Labels: map[string]string{
			"k8s-app": "flannel",
		},
	}
}

// FlannelConfigMapTemplate returns the template of the ConfigMap
// for the flannel CNI plugin.
func FlannelConfigMapTemplate(spec *k8s.BootstrapManifestsConfigSpec) runtime.Object {
	data := map[string]string{
		"cni-conf.json": `{
  "name": "cbr0",
  "cniVersion": "1.0.0",
  "plugins": [
    {
      "type": "flannel",
      "delegate": {
        "hairpinMode": true,
        "isDefaultGateway": true
      }
    },
    {
      "type": "portmap",
      "capabilities": {
        "portMappings": true
      }
    }
  ]
}`,
	}

	var netConf struct {
		Network        string         `json:"Network,omitempty"`
		IPv6Network    string         `json:"IPv6Network,omitempty"`
		EnableIPv6     *bool          `json:"EnableIPv6,omitempty"`
		EnableIPv4     *bool          `json:"EnableIPv4,omitempty"`
		EnableNFTables *bool          `json:"EnableNFTables,omitempty"`
		Backend        map[string]any `json:"Backend"`
	}

	netConf.EnableNFTables = new(true)
	netConf.Backend = make(map[string]any)
	netConf.Backend["Type"] = spec.FlannelBackendType

	if spec.FlannelBackendPort != 0 {
		netConf.Backend["Port"] = spec.FlannelBackendPort
	}

	if spec.FlannelBackendMTU != 0 {
		netConf.Backend["MTU"] = spec.FlannelBackendMTU
	}

	// merge in user overrides
	maps.Copy(netConf.Backend, spec.FlannelBackendExtraConfig)

	hasIPv4 := false

	for _, cidr := range spec.PodCIDRs {
		if strings.Contains(cidr, ".") {
			netConf.Network = cidr
			hasIPv4 = true
		} else {
			netConf.IPv6Network = cidr
			netConf.EnableIPv6 = new(true)
		}
	}

	if !hasIPv4 {
		netConf.EnableIPv4 = new(false)
	}

	netConfJSON, err := json.MarshalIndent(netConf, "", "  ")
	if err != nil {
		// should never happen
		panic(fmt.Sprintf("failed to marshal net-conf.json: %s", err))
	}

	data["net-conf.json"] = string(netConfJSON)

	return &corev1.ConfigMap{
		APIVersion: corev1.SchemeGroupVersion.String(),
		Kind:       "ConfigMap",
		Name:       "kube-flannel-cfg",
		Namespace:  "kube-system",
		Labels: map[string]string{
			"k8s-app": "flannel",
			"tier":    "node",
		},
		Data: data,
	}
}

// defaultKubeNetworkPoliciesArgs are used when no kube-network-policies arguments are configured.
var defaultKubeNetworkPoliciesArgs = []string{
	"--hostname-override=$(MY_NODE_NAME)",
	"--v=2",
}

// FlannelDaemonSetTemplate returns the template of the DaemonSet
// for the flannel CNI plugin.
func FlannelDaemonSetTemplate(spec *k8s.BootstrapManifestsConfigSpec) (runtime.Object, error) {
	envVars := []corev1.EnvVar{
		{
			Name: "POD_NAME",
			ValueFrom: &corev1.EnvVarSource{
				FieldRef: &corev1.ObjectFieldSelector{
					FieldPath: "metadata.name",
				},
			},
		},
		{
			Name: "POD_NAMESPACE",
			ValueFrom: &corev1.EnvVarSource{
				FieldRef: &corev1.ObjectFieldSelector{
					FieldPath: "metadata.namespace",
				},
			},
		},
		{
			Name:  "EVENT_QUEUE_DEPTH",
			Value: "5000",
		},
		{
			Name:  "CONT_WHEN_CACHE_NOT_READY",
			Value: "false",
		},
	}

	if spec.FlannelKubeServiceHost != "" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "KUBERNETES_SERVICE_HOST",
			Value: spec.FlannelKubeServiceHost,
		})
	}

	if spec.FlannelKubeServicePort != "" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "KUBERNETES_SERVICE_PORT",
			Value: spec.FlannelKubeServicePort,
		})
	}

	volumes := []corev1.Volume{
		{Name: "run", HostPath: &corev1.HostPathVolumeSource{Path: "/run/flannel"}},
		{Name: "cni", HostPath: &corev1.HostPathVolumeSource{Path: "/etc/cni/net.d"}},
		{
			Name: "flannel-cfg",
			ConfigMap: &corev1.ConfigMapVolumeSource{
				Name: "kube-flannel-cfg",
			},
		},
	}

	if spec.FlannelKubeNetworkPoliciesEnabled {
		volumes = append(volumes, corev1.Volume{
			Name:     "lib-modules",
			HostPath: &corev1.HostPathVolumeSource{Path: "/usr/lib/modules"},
		}, corev1.Volume{
			// NRI lets kube-network-policies learn pod IPs from the runtime
			// as soon as the pod sandbox is started, without waiting for the API server.
			Name:     "nri-plugin",
			HostPath: &corev1.HostPathVolumeSource{Path: "/var/run/nri"},
		}, corev1.Volume{
			// kube-network-policies ignores pods whose network namespace it can't see.
			Name:     "netns",
			HostPath: &corev1.HostPathVolumeSource{Path: "/var/run/netns"},
		})
	}

	flanneldContainer := corev1.Container{
		Name:    "kube-flannel",
		Image:   spec.FlannelImage,
		Command: []string{"/opt/bin/flanneld"},
		Args: slices.Concat(
			[]string{
				"--ip-masq",
				"--kube-subnet-mgr",
			},
			spec.FlannelExtraArgs,
		),
		Env: envVars,
		SecurityContext: &corev1.SecurityContext{
			Capabilities: &corev1.Capabilities{
				Add: []corev1.Capability{"NET_ADMIN", "NET_RAW"},
			},
			Privileged: new(false),
		},
		VolumeMounts: []corev1.VolumeMount{
			{
				Name:      "run",
				MountPath: "/run/flannel",
			},
			{
				Name:      "flannel-cfg",
				MountPath: "/etc/kube-flannel/",
			},
		},
	}

	if spec.FlannelHealthzPort != 0 {
		// listen on the loopback only: the pod uses the host network, so the
		// probes (run by the kubelet in the host network namespace) can reach it there
		flanneldContainer.Args = append(flanneldContainer.Args,
			"--healthz-ip=127.0.0.1",
			fmt.Sprintf("--healthz-port=%d", spec.FlannelHealthzPort),
		)

		healthzProbe := func(path string, initialDelaySeconds, periodSeconds int32) *corev1.Probe {
			return &corev1.Probe{
				HTTPGet: &corev1.HTTPGetAction{
					Host: "127.0.0.1",
					Path: path,
					Port: intstr.FromInt32(int32(spec.FlannelHealthzPort)),
				},
				InitialDelaySeconds: initialDelaySeconds,
				PeriodSeconds:       periodSeconds,
			}
		}

		// /healthz reports that flanneld is running
		flanneldContainer.LivenessProbe = healthzProbe("/healthz", 10, 30)
		// /readyz reports that flanneld has set up the node subnet and the traffic rules
		flanneldContainer.ReadinessProbe = healthzProbe("/readyz", 5, 10)
	}

	var err error

	flanneldContainer.Resources, err = Resources(spec.FlannelResources, "100m", "50Mi")
	if err != nil {
		return nil, fmt.Errorf("invalid flannel resource requirements: %w", err)
	}

	if gcEnv := GoGCEnvFromResources(flanneldContainer.Resources); gcEnv.Name != "" {
		flanneldContainer.Env = append(flanneldContainer.Env, gcEnv)
	}

	containers := []corev1.Container{
		flanneldContainer,
	}

	if spec.FlannelKubeNetworkPoliciesEnabled {
		netpolArgs := spec.FlannelKubeNetworkPoliciesArgs
		if len(netpolArgs) == 0 {
			netpolArgs = defaultKubeNetworkPoliciesArgs
		}

		containers = append(containers, corev1.Container{
			Name:    "kube-network-policies",
			Image:   spec.FlannelKubeNetworkPoliciesImage,
			Command: append([]string{"/bin/netpol"}, netpolArgs...),
			Env: []corev1.EnvVar{
				{
					Name: "MY_NODE_NAME",
					ValueFrom: &corev1.EnvVarSource{
						FieldRef: &corev1.ObjectFieldSelector{
							FieldPath: "spec.nodeName",
						},
					},
				},
			},
			Resources: corev1.ResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse("100m"),
					corev1.ResourceMemory: resource.MustParse("50Mi"),
				},
			},
			SecurityContext: &corev1.SecurityContext{
				Capabilities: &corev1.Capabilities{
					Add: []corev1.Capability{"NET_ADMIN"},
				},
				Privileged: new(true),
			},
			VolumeMounts: []corev1.VolumeMount{
				{
					Name:      "lib-modules",
					MountPath: "/lib/modules",
					ReadOnly:  true,
				},
				{
					Name:      "nri-plugin",
					MountPath: "/var/run/nri",
				},
				{
					Name:             "netns",
					MountPath:        "/var/run/netns",
					MountPropagation: new(corev1.MountPropagationHostToContainer),
				},
			},
		})
	}

	return &appsv1.DaemonSet{
		APIVersion: appsv1.SchemeGroupVersion.String(),
		Kind:       "DaemonSet",
		Name:       "kube-flannel",
		Namespace:  "kube-system",
		Labels: map[string]string{
			"k8s-app": "flannel",
			"tier":    "node",
		},
		Spec: appsv1.DaemonSetSpec{
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"k8s-app": "flannel",
					"tier":    "node",
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"k8s-app": "flannel",
						"tier":    "node",
					},
				},
				Spec: corev1.PodSpec{
					Affinity: &corev1.Affinity{
						NodeAffinity: nodeAffinity,
					},
					Containers: containers,
					InitContainers: []corev1.Container{
						// install-conf writes the file atomically, so the CRI never sees a partially written config
						{
							Name:    "install-config",
							Image:   spec.FlannelImage,
							Command: []string{"/opt/bin/install-conf"},
							Args:    []string{"/etc/kube-flannel/cni-conf.json", "/etc/cni/net.d/10-flannel.conflist"},
							VolumeMounts: []corev1.VolumeMount{
								{Name: "cni", MountPath: "/etc/cni/net.d"},
								{Name: "flannel-cfg", MountPath: "/etc/kube-flannel/"},
							},
						},
					},
					HostNetwork:        true,
					PriorityClassName:  "system-node-critical",
					ServiceAccountName: "flannel",
					Tolerations: []corev1.Toleration{
						{Effect: corev1.TaintEffectNoSchedule, Operator: corev1.TolerationOpExists},
						{Effect: corev1.TaintEffectNoExecute, Operator: corev1.TolerationOpExists},
					},
					Volumes: volumes,
				},
			},
		},
	}, nil
}
