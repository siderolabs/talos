// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package selabel is the directory of the SELinux labels Talos applies at runtime.
//
// Every label Talos sets on a process, a file, a mount or a socket is an entry of Labels, and the code builds the label
// from the entry instead of writing it out. The directory has the shape of a manifest of the policy:
//
//		system_state:
//		  user: system_u
//		  role: object_r
//		  type: system_state_t
//		  level: s0
//
//	    ...
//
// For now the entries are written in the package. Once the manifest is generated from the policy, Labels is to be read
// from it, and the callers do not change. The tests of the package check the directory against the policy source, and
// fail on a label written out anywhere else in the code.
package selabel

const (
	// User is the SELinux user of every label: the policy defines a single one.
	User = "system_u"
	// ProcessRole is the SELinux role of the labels of processes.
	ProcessRole = "system_r"
	// FileRole is the SELinux role of the labels of anything which is not a process.
	FileRole = "object_r"
	// Level is the default MLS/MCS level of a label, without categories.
	Level = "s0"
)

// Label is a SELinux context, in its four parts.
type Label struct {
	User  string `yaml:"user"`
	Role  string `yaml:"role"`
	Type  string `yaml:"type"`
	Level string `yaml:"level"`
}

// String builds the label, user:role:type:level.
func (l Label) String() string {
	return l.User + ":" + l.Role + ":" + l.Type + ":" + l.Level
}

// LabelDirectory holds a label per policy type Talos uses.
type LabelDirectory struct {
	// Process domains.

	// Init is the label of machined.
	Init Label `yaml:"init"`
	// Sandboxd is the label of sandboxd, PID 1 of the service namespace.
	Sandboxd Label `yaml:"sandboxd"`
	// Udev is the label of udevd.
	Udev Label `yaml:"udev"`
	// Dashboard is the label of the dashboard.
	Dashboard Label `yaml:"dashboard"`
	// SysContainerd is the label of the system containerd.
	SysContainerd Label `yaml:"sys_containerd"`
	// PodContainerd is the label of the CRI containerd.
	PodContainerd Label `yaml:"pod_containerd"`
	// Apid is the label of apid.
	Apid Label `yaml:"apid"`
	// Trustd is the label of trustd.
	Trustd Label `yaml:"trustd"`
	// Installer is the label of the installer.
	Installer Label `yaml:"installer"`
	// Etcd is the label of etcd.
	Etcd Label `yaml:"etcd"`
	// Kubelet is the label of the kubelet.
	Kubelet Label `yaml:"kubelet"`
	// TalosContainer is the label of a container declared via ContainerConfig.
	TalosContainer Label `yaml:"taloscontainer"`
	// TalosContainerMachined is the label of a container declared via ContainerConfig which asked for access to the
	// machined socket.
	TalosContainerMachined Label `yaml:"taloscontainer_machined"`
	// UnconfinedContainer is the label of a system container without a label of its own (normally an extension).
	UnconfinedContainer Label `yaml:"unconfined_container"`
	// UnconfinedService is the label of a process without a label of its own (normally should not occur).
	UnconfinedService Label `yaml:"unconfined_service"`

	// Files, directories, mounts, sockets and devices.

	// System is the label of /system and of the runtime files Talos keeps there.
	System Label `yaml:"system"`
	// SystemState is the label of the STATE partition.
	SystemState Label `yaml:"system_state"`
	// SystemVar is the label of /system/var.
	SystemVar Label `yaml:"system_var"`
	// SystemRun is the label of /system/run.
	SystemRun Label `yaml:"system_run"`
	// SysContainerdRun is the label of the runtime directory of the system containerd.
	SysContainerdRun Label `yaml:"sys_containerd_run"`
	// Run is the label of /run.
	Run Label `yaml:"run"`
	// PodContainerdRun is the label of the runtime directory of the CRI containerd.
	PodContainerdRun Label `yaml:"pod_containerd_run"`
	// VarLock is the label of /run/lock.
	VarLock Label `yaml:"var_lock"`
	// Etc is the label of /etc and /system/etc.
	Etc Label `yaml:"etc"`
	// Usr is the label of the read-only files under /usr.
	Usr Label `yaml:"usr"`
	// Opt is the label of the /opt overlay.
	Opt Label `yaml:"opt"`
	// Ephemeral is the label of the EPHEMERAL partition, mounted on /var.
	Ephemeral Label `yaml:"ephemeral"`

	// MachineSocket is the label of the socket of the machine API.
	MachineSocket Label `yaml:"machine_socket"`
	// ApidRuntimeSocket is the label of the runtime socket of apid.
	ApidRuntimeSocket Label `yaml:"apid_runtime_socket"`
	// TrustdRuntimeSocket is the label of the runtime socket of trustd.
	TrustdRuntimeSocket Label `yaml:"trustd_runtime_socket"`
	// DBusServiceSocket is the label of the D-Bus socket services connect to.
	DBusServiceSocket Label `yaml:"dbus_service_socket"`
	// DBusClientSocket is the label of the D-Bus socket clients connect to.
	DBusClientSocket Label `yaml:"dbus_client_socket"`

	// UdevRules is the label of the udev rules.
	UdevRules Label `yaml:"udev_rules"`
	// UdevHWDB is the label of the udev hardware database.
	UdevHWDB Label `yaml:"udev_hwdb"`

	// VarLog is the label of /var/log.
	VarLog Label `yaml:"var_log"`
	// AuditLog is the label of /var/log/audit.
	AuditLog Label `yaml:"audit_log"`
	// KubeLog is the label of the directory with the audit log of the kube-apiserver.
	KubeLog Label `yaml:"kube_log"`
	// ContainersLog is the label of /var/log/containers.
	ContainersLog Label `yaml:"containers_log"`
	// PodsLog is the label of /var/log/pods.
	PodsLog Label `yaml:"pods_log"`

	// ContainerdState is the label of the data directory of the CRI containerd.
	ContainerdState Label `yaml:"containerd_state"`
	// ContainerdPlugin is the label of /opt/containerd.
	ContainerdPlugin Label `yaml:"containerd_plugin"`
	// PodFile is the label of the files of a pod.
	PodFile Label `yaml:"pod_file"`
	// CNIConf is the label of /etc/cni.
	CNIConf Label `yaml:"cni_conf"`
	// CNIPlugin is the label of /opt/cni.
	CNIPlugin Label `yaml:"cni_plugin"`
	// CNIState is the label of /var/lib/cni.
	CNIState Label `yaml:"cni_state"`

	// KubeletState is the label of the data directory of the kubelet.
	KubeletState Label `yaml:"kubelet_state"`
	// SeccompProfile is the label of the directories with the seccomp profiles.
	SeccompProfile Label `yaml:"seccomp_profile"`
	// K8sConf is the label of the /etc/kubernetes overlay.
	K8sConf Label `yaml:"k8s_conf"`
	// KubeAPIServerConfig is the label of the directory with the configuration of the kube-apiserver.
	KubeAPIServerConfig Label `yaml:"kube_apiserver_config"`
	// KubeAPIServerSecret is the label of the directory with the secrets of the kube-apiserver.
	KubeAPIServerSecret Label `yaml:"kube_apiserver_secret"`
	// KubeControllerManagerSecret is the label of the directory with the secrets of the kube-controller-manager.
	KubeControllerManagerSecret Label `yaml:"kube_controller_manager_secret"`
	// KubeSchedulerConfig is the label of the directory with the configuration of the kube-scheduler.
	KubeSchedulerConfig Label `yaml:"kube_scheduler_config"`
	// KubeSchedulerSecret is the label of the directory with the secrets of the kube-scheduler.
	KubeSchedulerSecret Label `yaml:"kube_scheduler_secret"`

	// EtcdPKI is the label of the PKI directory of etcd.
	EtcdPKI Label `yaml:"etcd_pki"`
	// EtcdData is the label of the data directory of etcd.
	EtcdData Label `yaml:"etcd_data"`

	// NullDevice is the label of /dev/null and /dev/zero.
	NullDevice Label `yaml:"null_device"`
	// RTCDevice is the label of the real-time clock devices.
	RTCDevice Label `yaml:"rtc_device"`
	// TPMDevice is the label of the TPM devices.
	TPMDevice Label `yaml:"tpm_device"`
	// WDTDevice is the label of the watchdog devices.
	WDTDevice Label `yaml:"wdt_device"`
	// KVMDevice is the label of /dev/kvm.
	KVMDevice Label `yaml:"kvm_device"`
}

// process returns the label of a process domain.
func process(typ string) Label {
	return Label{User: User, Role: ProcessRole, Type: typ, Level: Level}
}

// file returns the label of anything which is not a process.
func file(typ string) Label {
	return Label{User: User, Role: FileRole, Type: typ, Level: Level}
}

// Labels returns the directory of the labels of Talos.
func Labels() LabelDirectory {
	return labels
}

var labels = LabelDirectory{
	Init:                   process("init_t"),
	Sandboxd:               process("sandboxd_t"),
	Udev:                   process("udev_t"),
	Dashboard:              process("dashboard_t"),
	SysContainerd:          process("sys_containerd_t"),
	PodContainerd:          process("pod_containerd_t"),
	Apid:                   process("apid_t"),
	Trustd:                 process("trustd_t"),
	Installer:              process("installer_t"),
	Etcd:                   process("etcd_t"),
	Kubelet:                process("kubelet_t"),
	TalosContainer:         process("taloscontainer_t"),
	TalosContainerMachined: process("taloscontainer_machined_t"),
	UnconfinedContainer:    process("unconfined_container_t"),
	UnconfinedService:      process("unconfined_service_t"),

	System:           file("system_t"),
	SystemState:      file("system_state_t"),
	SystemVar:        file("system_var_t"),
	SystemRun:        file("system_run_t"),
	SysContainerdRun: file("sys_containerd_run_t"),
	Run:              file("run_t"),
	PodContainerdRun: file("pod_containerd_run_t"),
	VarLock:          file("var_lock_t"),
	Etc:              file("etc_t"),
	Usr:              file("usr_t"),
	Opt:              file("opt_t"),
	Ephemeral:        file("ephemeral_t"),

	MachineSocket:       file("machine_socket_t"),
	ApidRuntimeSocket:   file("apid_runtime_socket_t"),
	TrustdRuntimeSocket: file("trustd_runtime_socket_t"),
	DBusServiceSocket:   file("dbus_service_socket_t"),
	DBusClientSocket:    file("dbus_client_socket_t"),

	UdevRules: file("udev_rules_t"),
	UdevHWDB:  file("udev_hwdb_t"),

	VarLog:        file("var_log_t"),
	AuditLog:      file("audit_log_t"),
	KubeLog:       file("kube_log_t"),
	ContainersLog: file("containers_log_t"),
	PodsLog:       file("pods_log_t"),

	ContainerdState:  file("containerd_state_t"),
	ContainerdPlugin: file("containerd_plugin_t"),
	PodFile:          file("pod_file_t"),
	CNIConf:          file("cni_conf_t"),
	CNIPlugin:        file("cni_plugin_t"),
	CNIState:         file("cni_state_t"),

	KubeletState:                file("kubelet_state_t"),
	SeccompProfile:              file("seccomp_profile_t"),
	K8sConf:                     file("k8s_conf_t"),
	KubeAPIServerConfig:         file("kube_apiserver_config_t"),
	KubeAPIServerSecret:         file("kube_apiserver_secret_t"),
	KubeControllerManagerSecret: file("kube_controller_manager_secret_t"),
	KubeSchedulerConfig:         file("kube_scheduler_config_t"),
	KubeSchedulerSecret:         file("kube_scheduler_secret_t"),

	EtcdPKI:  file("etcd_pki_t"),
	EtcdData: file("etcd_data_t"),

	NullDevice: file("null_device_t"),
	RTCDevice:  file("rtc_device_t"),
	TPMDevice:  file("tpm_device_t"),
	WDTDevice:  file("wdt_device_t"),
	KVMDevice:  file("kvm_device_t"),
}

// LabeledPath describes an overlay mount, labeled on creation.
type LabeledPath struct {
	Path  string
	Label string
	// Secure applies the nosuid+nodev+noexec triplet to the overlay. Set
	// for config-only overlays (e.g. /etc/cni, /etc/kubernetes); leave
	// false for overlays that host plugin/helper binaries (e.g. /opt).
	Secure bool
}

// Overlays is the set of paths to create overlay mounts for.
var Overlays = []LabeledPath{
	{Path: "/opt", Label: labels.Opt.String()},
}
