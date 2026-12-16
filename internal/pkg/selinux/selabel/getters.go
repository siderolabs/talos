// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package selabel

// The tests of the package fail on a field without a getter, and on a getter which returns another field.
// These getters are an intentional tradeoff to keep calling simple, while not needing to copy the entire struct
// and keeping the underlying data immutable.

// Process domains.

// Init returns the label of machined.
func Init() string { return labels.Init.String() }

// Sandboxd returns the label of sandboxd, PID 1 of the service namespace.
func Sandboxd() string { return labels.Sandboxd.String() }

// Udev returns the label of udevd.
func Udev() string { return labels.Udev.String() }

// Dashboard returns the label of the dashboard.
func Dashboard() string { return labels.Dashboard.String() }

// SysContainerd returns the label of the system containerd.
func SysContainerd() string { return labels.SysContainerd.String() }

// PodContainerd returns the label of the CRI containerd.
func PodContainerd() string { return labels.PodContainerd.String() }

// Apid returns the label of apid.
func Apid() string { return labels.Apid.String() }

// Trustd returns the label of trustd.
func Trustd() string { return labels.Trustd.String() }

// Installer returns the label of the installer.
func Installer() string { return labels.Installer.String() }

// Etcd returns the label of etcd.
func Etcd() string { return labels.Etcd.String() }

// Kubelet returns the label of the kubelet.
func Kubelet() string { return labels.Kubelet.String() }

// TalosContainer returns the label of a container declared via ContainerConfig.
func TalosContainer() string { return labels.TalosContainer.String() }

// TalosContainerMachined returns the label of a container declared via ContainerConfig which asked for access to the
// machined socket.
func TalosContainerMachined() string { return labels.TalosContainerMachined.String() }

// UnconfinedContainer returns the label of a system container without a label of its own (normally an extension).
func UnconfinedContainer() string { return labels.UnconfinedContainer.String() }

// UnconfinedService returns the label of a process without a label of its own (normally should not occur).
func UnconfinedService() string { return labels.UnconfinedService.String() }

// Files, directories, mounts, sockets and devices.

// System returns the label of /system and of the runtime files Talos keeps there.
func System() string { return labels.System.String() }

// SystemState returns the label of the STATE partition.
func SystemState() string { return labels.SystemState.String() }

// SystemVar returns the label of /system/var.
func SystemVar() string { return labels.SystemVar.String() }

// SystemRun returns the label of /system/run.
func SystemRun() string { return labels.SystemRun.String() }

// SysContainerdRun returns the label of the runtime directory of the system containerd.
func SysContainerdRun() string { return labels.SysContainerdRun.String() }

// Run returns the label of /run.
func Run() string { return labels.Run.String() }

// PodContainerdRun returns the label of the runtime directory of the CRI containerd.
func PodContainerdRun() string { return labels.PodContainerdRun.String() }

// VarLock returns the label of /run/lock.
func VarLock() string { return labels.VarLock.String() }

// Etc returns the label of /etc and /system/etc.
func Etc() string { return labels.Etc.String() }

// Usr returns the label of the read-only files under /usr.
func Usr() string { return labels.Usr.String() }

// Opt returns the label of the /opt overlay.
func Opt() string { return labels.Opt.String() }

// Ephemeral returns the label of the EPHEMERAL partition, mounted on /var.
func Ephemeral() string { return labels.Ephemeral.String() }

// MachineSocket returns the label of the socket of the machine API.
func MachineSocket() string { return labels.MachineSocket.String() }

// ApidRuntimeSocket returns the label of the runtime socket of apid.
func ApidRuntimeSocket() string { return labels.ApidRuntimeSocket.String() }

// TrustdRuntimeSocket returns the label of the runtime socket of trustd.
func TrustdRuntimeSocket() string { return labels.TrustdRuntimeSocket.String() }

// DBusServiceSocket returns the label of the D-Bus socket services connect to.
func DBusServiceSocket() string { return labels.DBusServiceSocket.String() }

// DBusClientSocket returns the label of the D-Bus socket clients connect to.
func DBusClientSocket() string { return labels.DBusClientSocket.String() }

// UdevRules returns the label of the udev rules.
func UdevRules() string { return labels.UdevRules.String() }

// UdevHWDB returns the label of the udev hardware database.
func UdevHWDB() string { return labels.UdevHWDB.String() }

// VarLog returns the label of /var/log.
func VarLog() string { return labels.VarLog.String() }

// AuditLog returns the label of /var/log/audit.
func AuditLog() string { return labels.AuditLog.String() }

// KubeLog returns the label of the directory with the audit log of the kube-apiserver.
func KubeLog() string { return labels.KubeLog.String() }

// ContainersLog returns the label of /var/log/containers.
func ContainersLog() string { return labels.ContainersLog.String() }

// PodsLog returns the label of /var/log/pods.
func PodsLog() string { return labels.PodsLog.String() }

// ContainerdState returns the label of the data directory of the CRI containerd.
func ContainerdState() string { return labels.ContainerdState.String() }

// ContainerdPlugin returns the label of /opt/containerd.
func ContainerdPlugin() string { return labels.ContainerdPlugin.String() }

// PodFile returns the label of the files of a pod.
func PodFile() string { return labels.PodFile.String() }

// CNIConf returns the label of /etc/cni.
func CNIConf() string { return labels.CNIConf.String() }

// CNIPlugin returns the label of /opt/cni.
func CNIPlugin() string { return labels.CNIPlugin.String() }

// CNIState returns the label of /var/lib/cni.
func CNIState() string { return labels.CNIState.String() }

// KubeletState returns the label of the data directory of the kubelet.
func KubeletState() string { return labels.KubeletState.String() }

// SeccompProfile returns the label of the directories with the seccomp profiles.
func SeccompProfile() string { return labels.SeccompProfile.String() }

// K8sConf returns the label of the /etc/kubernetes overlay.
func K8sConf() string { return labels.K8sConf.String() }

// KubeAPIServerConfig returns the label of the directory with the configuration of the kube-apiserver.
func KubeAPIServerConfig() string { return labels.KubeAPIServerConfig.String() }

// KubeAPIServerSecret returns the label of the directory with the secrets of the kube-apiserver.
func KubeAPIServerSecret() string { return labels.KubeAPIServerSecret.String() }

// KubeControllerManagerSecret returns the label of the directory with the secrets of the kube-controller-manager.
func KubeControllerManagerSecret() string { return labels.KubeControllerManagerSecret.String() }

// KubeSchedulerConfig returns the label of the directory with the configuration of the kube-scheduler.
func KubeSchedulerConfig() string { return labels.KubeSchedulerConfig.String() }

// KubeSchedulerSecret returns the label of the directory with the secrets of the kube-scheduler.
func KubeSchedulerSecret() string { return labels.KubeSchedulerSecret.String() }

// EtcdPKI returns the label of the PKI directory of etcd.
func EtcdPKI() string { return labels.EtcdPKI.String() }

// EtcdData returns the label of the data directory of etcd.
func EtcdData() string { return labels.EtcdData.String() }

// NullDevice returns the label of /dev/null and /dev/zero.
func NullDevice() string { return labels.NullDevice.String() }

// RTCDevice returns the label of the real-time clock devices.
func RTCDevice() string { return labels.RTCDevice.String() }

// TPMDevice returns the label of the TPM devices.
func TPMDevice() string { return labels.TPMDevice.String() }

// WDTDevice returns the label of the watchdog devices.
func WDTDevice() string { return labels.WDTDevice.String() }

// KVMDevice returns the label of /dev/kvm.
func KVMDevice() string { return labels.KVMDevice.String() }
