// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package v1alpha1

import (
	"strconv"

	"github.com/siderolabs/go-pointer"
	"github.com/siderolabs/go-procfs/procfs"

	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	machineapi "github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/config/machine"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/imager/imageropts"
	"github.com/siderolabs/talos/pkg/machinery/meta"
)

// Sequencer implements the sequencer interface.
type Sequencer struct{}

// NewSequencer initializes and returns a sequencer.
func NewSequencer() *Sequencer {
	return &Sequencer{}
}

// PhaseList represents a list of phases.
type PhaseList []runtime.Phase

// Append appends a task to the phase list.
func (p PhaseList) Append(name string, tasks ...runtime.TaskSetupFunc) PhaseList {
	p = append(p, runtime.Phase{
		Name:  name,
		Tasks: tasks,
	})

	return p
}

// AppendWhen appends a task to the phase list when `when` is `true`.
func (p PhaseList) AppendWhen(when bool, name string, tasks ...runtime.TaskSetupFunc) PhaseList {
	if when {
		p = p.Append(name, tasks...)
	}

	return p
}

// AppendWithDeferredCheck appends a task to the phase list but skips the sequence if `check func()` returns `false` during execution.
func (p PhaseList) AppendWithDeferredCheck(check func() bool, name string, tasks ...runtime.TaskSetupFunc) PhaseList {
	p = append(p, runtime.Phase{
		Name:      name,
		Tasks:     tasks,
		CheckFunc: check,
	})

	return p
}

// AppendList appends an additional PhaseList to the existing one.
func (p PhaseList) AppendList(list PhaseList) PhaseList {
	return append(p, list...)
}

// Initialize is the initialize sequence. The primary goals of this sequence is
// to load the config and enforce kernel security requirements.
func (*Sequencer) Initialize(r runtime.Runtime) []runtime.Phase {
	mode := r.State().Platform().Mode()
	phases := PhaseList{}

	switch mode { //nolint:exhaustive
	case runtime.ModeContainer:
		phases = phases.Append(
			"machined",
			StartApid,
			StartMachined,
			StartContainerd,
		).Append(
			"config",
			LoadConfig,
		)
	default:
		phases = phases.Append(
			"systemRequirements",
			EnforceKSPPRequirements,
		).Append(
			"earlyServices",
			StartMachined,
			WaitForUdevd,
			StartApid,
			StartAuditd,
			StartSyslogd,
			StartContainerd,
			StartSandboxd,
		).Append(
			"meta",
			ReloadMeta,
		).AppendWithDeferredCheck(
			func() bool {
				val, ok := r.State().Machine().Meta().ReadTag(meta.DiskImageBootloader)
				if !ok {
					return false
				}

				return r.State().Machine().Installed() && val == imageropts.BootLoaderKindDualBoot.String()
			},
			"cleanupBootloader",
			CleanupBootloader,
		).AppendWithDeferredCheck(
			func() bool {
				if mode == runtime.ModeMetalAgent {
					return false
				}

				disabledStr := procfs.ProcCmdline().Get(constants.KernelParamDashboardDisabled).First()
				disabled, _ := strconv.ParseBool(pointer.SafeDeref(disabledStr)) //nolint:errcheck

				return !disabled
			},
			"dashboard",
			StartDashboard,
		).AppendWithDeferredCheck(
			func() bool {
				wipe := procfs.ProcCmdline().Get(constants.KernelParamWipe).First()

				return pointer.SafeDeref(wipe) != ""
			},
			"wipeDisks",
			ResetSystemDiskPartitions,
		).AppendWithDeferredCheck(
			func() bool {
				haltIfInstalledStr := procfs.ProcCmdline().Get(constants.KernelParamHaltIfInstalled).First()
				haltIfInstalled, _ := strconv.ParseBool(pointer.SafeDeref(haltIfInstalledStr)) //nolint:errcheck

				return r.State().Machine().Installed() && haltIfInstalled
			},
			"haltIfInstalled",
			haltIfInstalled,
		).Append(
			"config",
			LoadConfig,
		)
	}

	return phases
}

// Install is the install sequence.
func (*Sequencer) Install(r runtime.Runtime) []runtime.Phase {
	phases := PhaseList{}

	switch r.State().Platform().Mode() { //nolint:exhaustive
	case runtime.ModeContainer:
		return nil
	default:
		// When the UnattendedInstallConfig multi-document config is present, install is driven by the
		// UnattendedInstallController instead of the install sequence (which also reboots). Skip the
		// sequence entirely so install/reboot is not performed here.
		if r.Config() != nil && r.Config().UnattendedInstallConfig() != nil {
			return nil
		}

		// If no Install config is present, skip the install sequence entirely.
		if r.Config() != nil &&
			(r.Config().Machine().Install() == nil && r.Config().UnattendedInstallConfig() == nil) {
			return nil
		}

		if !r.State().Machine().Installed() ||
			r.State().Machine().IsInstallStaged() {
			phases = phases.Append(
				"env",
				SetUserEnvVars,
			).Append(
				"install",
				Install,
			).Append(
				"meta",
				ReloadMeta,
			).Append(
				"saveMeta", // saving META here to merge in-memory changes with the on-disk ones from the installer
				FlushMeta,
			).Append(
				"denyNewServices",
				DenyNewServices,
			).Append(
				"stopVirtualMachines",
				TeardownVirtualMachineLifecycle,
			).Append(
				"stopContainers",
				TeardownContainerLifecycle,
			).Append(
				"volumeFinalize",
				TeardownVolumeLifecycle,
			).Append(
				"stopEverything",
				StopAllServices,
			).Append(
				"kexec",
				KexecPrepare,
			).Append(
				"reboot",
				Reboot,
			)
		}
	}

	return phases
}

// Boot is the boot sequence. This primary goal if this sequence is to apply
// user supplied settings and start the services for the specific machine type.
// Services are only started when the machine is already installed; otherwise the
// UnattendedInstallController handles the install and triggers the reboot.
func (*Sequencer) Boot(r runtime.Runtime) []runtime.Phase {
	phases := PhaseList{}

	phases = phases.Append(
		"memorySizeCheck",
		MemorySizeCheck,
	).Append(
		"diskSizeCheck",
		DiskSizeCheck,
	).Append(
		"env",
		SetUserEnvVars,
		WaitForCARoots,
	).Append(
		"dbus",
		StartDBus,
	).AppendWhen(
		r.State().Platform().Mode() == runtime.ModeContainer,
		"sharedFilesystems",
		SetupSharedFilesystems,
	).Append(
		"ephemeral",
		MountEphemeralPartition,
	).AppendWhen(
		r.State().Platform().Mode() != runtime.ModeContainer,
		"promotableVolumes",
		MountPromotableSystemPartitions,
	).AppendWhen(
		r.State().Platform().Mode() != runtime.ModeContainer,
		"userDisks",
		pauseOnFailure(MountUserDisks, constants.FailurePauseTimeout),
	).Append(
		"userSetup",
		pauseOnFailure(WriteUserFiles, constants.FailurePauseTimeout),
	).Append(
		"startEverything",
		StartAllServices,
	)

	return phases
}

// Reboot is the reboot sequence.
func (*Sequencer) Reboot(r runtime.Runtime, in *machineapi.RebootRequest) []runtime.Phase {
	phases := PhaseList{}

	if in.GetMode() != machineapi.RebootRequest_FORCE {
		phases = phases.
			Append(
				"cleanup",
				StopAllPods,
			).
			AppendList(preShutdownPhaselist()).
			AppendList(stopAllPhaselist(r, true))
	}

	return phases.Append("reboot", Reboot)
}

// Reset is the reset sequence.
//
//nolint:gocyclo
func (*Sequencer) Reset(r runtime.Runtime, in runtime.ResetOptions) []runtime.Phase {
	phases := PhaseList{}

	// Use kexec if we don't wipe the boot partition.
	withKexec := false
	if len(in.GetSystemDiskTargets()) > 0 {
		withKexec = !bootPartitionInTargets(in.GetSystemDiskTargets())
	}

	var (
		resetUserDisks  bool
		resetSystemDisk bool
	)

	switch in.GetMode() {
	case machineapi.ResetRequest_ALL:
		resetUserDisks = true
		resetSystemDisk = true
	case machineapi.ResetRequest_USER_DISKS:
		resetUserDisks = true
	case machineapi.ResetRequest_SYSTEM_DISK:
		resetSystemDisk = true
	}

	skipNodeRegistration := r.Config() != nil && r.Config().K8sNodeConfig() != nil && r.Config().K8sNodeConfig().SkipNodeRegistration()

	switch r.State().Platform().Mode() { //nolint:exhaustive
	case runtime.ModeContainer:
		phases = phases.AppendList(stopAllPhaselist(r, false)).
			Append(
				"shutdown",
				Shutdown,
			)
	default:
		phases = phases.AppendWhen(
			in.GetGraceful() && !skipNodeRegistration,
			"drain",
			taskErrorHandler(logError, CordonAndDrainNode),
		).AppendWhen(
			in.GetGraceful(),
			"cleanup",
			taskErrorHandler(logError, RemoveAllPods),
		).AppendWhen(
			!in.GetGraceful(),
			"cleanup",
			taskErrorHandler(logError, StopAllPods),
		).AppendList(
			preShutdownPhaselist(),
		).AppendWhen(
			in.GetGraceful() && (r.Config().Machine().Type() != machine.TypeWorker),
			"leave",
			LeaveEtcd,
		).Append(
			"preReset",
			SendResetSignal,
		).AppendList(
			phaseListErrorHandler(logError, stopAllPhaselist(r, withKexec)...),
		).Append(
			"forceCleanup",
			ForceCleanup,
		).AppendWhen(
			len(in.GetSystemDiskTargets()) == 0 && resetSystemDisk,
			"reset",
			ResetSystemDisk,
		).AppendWhen(
			len(in.GetSystemDiskTargets()) > 0 && resetSystemDisk,
			"resetSpec",
			ResetSystemDiskSpec,
		).AppendWhen(
			len(in.GetUserDisksToWipe()) > 0 && resetUserDisks,
			"resetUserDisks",
			ResetUserDisks,
		).AppendWhen(
			// a partial wipe keeps volumes sealed to the TPM, so only a full one clears it
			len(in.GetSystemDiskTargets()) == 0 && resetSystemDisk,
			"clearTPM",
			taskErrorHandler(logError, RequestTPMClear),
		).AppendWhen(
			in.GetReboot(),
			"reboot",
			Reboot,
		).AppendWhen(
			!in.GetReboot(),
			"shutdown",
			Shutdown,
		)
	}

	return phases
}

// Shutdown is the shutdown sequence.
func (*Sequencer) Shutdown(r runtime.Runtime, in *machineapi.ShutdownRequest) []runtime.Phase {
	skipNodeRegistration := r.Config() != nil && r.Config().K8sNodeConfig() != nil && r.Config().K8sNodeConfig().SkipNodeRegistration()

	phases := PhaseList{}.Append(
		"storeShutdown",
		StoreShutdownEmergency,
	).AppendWhen(
		!in.GetForce() && !skipNodeRegistration,
		"drain",
		CordonAndDrainNode,
	).Append(
		"cleanup",
		StopAllPods,
	).AppendList(
		preShutdownPhaselist(),
	).
		AppendList(stopAllPhaselist(r, false)).
		Append("shutdown", Shutdown)

	return phases
}

// StageUpgrade is the stage upgrade sequence.
func (*Sequencer) StageUpgrade(r runtime.Runtime, in *machineapi.UpgradeRequest) []runtime.Phase {
	phases := PhaseList{}

	switch r.State().Platform().Mode() { //nolint:exhaustive
	case runtime.ModeContainer:
		return nil
	default:
		phases = phases.Append(
			"cleanup",
			StopAllPods,
		).AppendList(
			preShutdownPhaselist(),
		).AppendList(
			stopAllPhaselist(r, in.GetRebootMode() == machineapi.UpgradeRequest_DEFAULT),
		).Append(
			"reboot",
			Reboot,
		)
	}

	return phases
}

// MaintenanceUpgrade is the upgrade sequence in maintenance mode.
func (*Sequencer) MaintenanceUpgrade(r runtime.Runtime, in *machineapi.UpgradeRequest) []runtime.Phase {
	phases := PhaseList{}

	switch r.State().Platform().Mode() { //nolint:exhaustive
	case runtime.ModeContainer:
		return nil
	default:
		phases = phases.Append(
			"upgrade",
			Upgrade,
		).Append(
			"meta",
			ReloadMeta,
		).AppendWhen(
			in.GetRebootMode() == machineapi.UpgradeRequest_DEFAULT,
			"kexec",
			KexecPrepare,
		).Append(
			"stopEverything",
			StopAllServices,
		).Append(
			"reboot",
			Reboot,
		)
	}

	return phases
}

// Upgrade is the upgrade sequence.
func (*Sequencer) Upgrade(r runtime.Runtime, in *machineapi.UpgradeRequest) []runtime.Phase {
	phases := PhaseList{}

	skipNodeRegistration := r.Config() != nil && r.Config().K8sNodeConfig() != nil && r.Config().K8sNodeConfig().SkipNodeRegistration()

	switch r.State().Platform().Mode() { //nolint:exhaustive
	case runtime.ModeContainer:
		return nil
	default:
		phases = phases.Append(
			"denyNewServices",
			DenyNewServices,
		).AppendWhen(
			!skipNodeRegistration,
			"drain",
			CordonAndDrainNode,
		).Append(
			"cleanup",
			StopAllPods,
		).AppendList(
			preShutdownPhaselist(),
		).Append(
			"stopVirtualMachines",
			TeardownVirtualMachineLifecycle,
		).Append(
			"stopContainers",
			TeardownContainerLifecycle,
		).Append(
			"stopServices",
			StopServicesEphemeral,
		).Append(
			"killWorkloads",
			KillWorkloads,
		).Append(
			"unmount",
			UnmountPodMounts,
		).Append(
			"unmountBind",
			UnmountSystemDiskBindMounts,
		).Append(
			"unmountPromotable",
			UnmountPromotableSystemPartitions,
		).Append(
			"unmountSystem",
			UnmountEphemeralPartition,
		).Append(
			"volumeFinalize",
			TeardownVolumeLifecycle,
		).Append(
			"upgrade",
			Upgrade,
		).Append(
			"meta",
			ReloadMeta,
		).AppendWhen(
			in.GetRebootMode() == machineapi.UpgradeRequest_DEFAULT,
			"kexec",
			KexecPrepare,
		).Append(
			"stopEverything",
			StopAllServices,
		).Append(
			"reboot",
			Reboot,
		)
	}

	return phases
}

func preShutdownPhaselist() PhaseList {
	return PhaseList{}.
		Append("preShutdown", PreShutdownServices).
		Append("dbus", StopDBus)
}

func stopAllPhaselist(r runtime.Runtime, enableKexec bool) PhaseList {
	phases := PhaseList{}

	switch r.State().Platform().Mode() { //nolint:exhaustive
	case runtime.ModeContainer:
		phases = phases.Append(
			"stopEverything",
			StopAllServices,
		)
	default:
		phases = phases.Append(
			"denyNewServices",
			DenyNewServices,
		).Append(
			"stopVirtualMachines",
			TeardownVirtualMachineLifecycle,
		).Append(
			"stopContainers",
			TeardownContainerLifecycle,
		).Append(
			"stopServices",
			StopServicesEphemeral,
		).Append(
			"killWorkloads",
			KillWorkloads,
		).Append(
			"umount",
			UnmountPodMounts,
		).Append(
			"unmountBind",
			UnmountSystemDiskBindMounts,
		).Append(
			"unmountPromotable",
			UnmountPromotableSystemPartitions,
		).Append(
			"unmountSystem",
			UnmountEphemeralPartition,
		).Append(
			"volumeFinalize",
			TeardownVolumeLifecycle,
		).Append(
			"stopEverything",
			StopAllServices,
		).AppendWhen(
			// kexec is prepared after all services are stopped, as `kexec_file_load` needs to allocate
			// memory for the kernel and the initramfs, and it might fail on low-memory machines while the
			// services are still running
			enableKexec,
			"kexec",
			KexecPrepare,
		)
	}

	return phases
}

// EmergencyVolumeCleanup is the emergency volume cleanup sequence.
//
// This sequence runs the essential volume cleanup phases with a short timeout
// to properly unmount and tear down volumes before an emergency reboot.
// It is invoked when a fatal error occurs during normal sequence execution.
func (*Sequencer) EmergencyVolumeCleanup(r runtime.Runtime) []runtime.Phase {
	phases := PhaseList{}

	switch r.State().Platform().Mode() { //nolint:exhaustive
	case runtime.ModeContainer:
		// no volume cleanup needed in container mode
	default:
		phases = phases.Append(
			"denyNewServices",
			DenyNewServices,
		).Append(
			// services are stopped by the time this sequence runs, kill any workloads left behind
			"killWorkloads",
			KillWorkloads,
		).Append(
			"umount",
			UnmountPodMounts,
		).Append(
			"unmountBind",
			UnmountSystemDiskBindMounts,
		).Append(
			"unmountPromotable",
			UnmountPromotableSystemPartitions,
		).Append(
			"unmountSystem",
			UnmountEphemeralPartition,
		).Append(
			"volumeFinalize",
			TeardownVolumeLifecycle,
		)
	}

	return phases
}

func bootPartitionInTargets(targets []runtime.PartitionTarget) bool {
	for _, target := range targets {
		if target.GetLabel() == constants.BootPartitionLabel {
			return true
		}
	}

	return false
}
