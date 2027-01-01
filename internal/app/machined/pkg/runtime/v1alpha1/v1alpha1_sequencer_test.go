// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

//nolint:testpackage
package v1alpha1

import (
	"context"
	"log"
	"reflect"
	"slices"
	"testing"

	"github.com/siderolabs/gen/xslices"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime"
	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime/logging"
	"github.com/siderolabs/talos/internal/app/machined/pkg/runtime/v1alpha1/platform/metal"
	machineapi "github.com/siderolabs/talos/pkg/machinery/api/machine"
)

func TestNewSequencer(t *testing.T) {
	tests := []struct {
		name string
		want *Sequencer
	}{
		{
			name: "test",
			want: &Sequencer{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewSequencer(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("NewSequencer() = %v, want %v", got, tt.want)
			}
		})
	}
}

type resetOptions struct {
	mode    machineapi.ResetRequest_WipeMode
	targets []runtime.PartitionTarget
}

func (resetOptions) GetGraceful() bool {
	return false
}

func (resetOptions) GetReboot() bool {
	return true
}

func (o resetOptions) GetMode() machineapi.ResetRequest_WipeMode {
	return o.mode
}

func (resetOptions) GetUserDisksToWipe() []string {
	return nil
}

func (o resetOptions) GetSystemDiskTargets() []runtime.PartitionTarget {
	return o.targets
}

func (resetOptions) GetSystemDiskPaths() []string {
	return nil
}

func TestPreShutdownPhaseOrdering(t *testing.T) {
	t.Setenv("PLATFORM", "container")

	state, err := NewState()
	require.NoError(t, err)

	metalPlatform := &metal.Metal{}
	state.platform = metalPlatform
	state.machine.platform = metalPlatform

	rt := NewRuntime(
		state,
		NewEvents(1000, 10),
		logging.NewCircularBufferLoggingManager(log.New(t.Output(), "fallback logger: ", log.Flags())),
	)
	sequencer := NewSequencer()

	for _, tt := range []struct {
		name     string
		phases   []runtime.Phase
		expected bool
	}{
		{
			name:     "reboot",
			phases:   sequencer.Reboot(rt, &machineapi.RebootRequest{}),
			expected: true,
		},
		{
			name:     "reset",
			phases:   sequencer.Reset(rt, resetOptions{}),
			expected: true,
		},
		{
			name:     "shutdown",
			phases:   sequencer.Shutdown(rt, &machineapi.ShutdownRequest{}),
			expected: true,
		},
		{
			name:     "stage upgrade",
			phases:   sequencer.StageUpgrade(rt, &machineapi.UpgradeRequest{}),
			expected: true,
		},
		{
			name:     "upgrade",
			phases:   sequencer.Upgrade(rt, &machineapi.UpgradeRequest{}),
			expected: true,
		},
		{
			name: "forced reboot",
			phases: sequencer.Reboot(rt, &machineapi.RebootRequest{
				Mode: machineapi.RebootRequest_FORCE,
			}),
		},
		{
			name:   "maintenance upgrade",
			phases: sequencer.MaintenanceUpgrade(rt, &machineapi.UpgradeRequest{}),
		},
		{
			name:   "emergency cleanup",
			phases: sequencer.EmergencyVolumeCleanup(rt),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			names := make([]string, 0, len(tt.phases))
			for _, phase := range tt.phases {
				names = append(names, phase.Name)
			}

			preShutdown := slices.Index(names, "preShutdown")
			if !tt.expected {
				assert.Equal(t, -1, preShutdown)

				return
			}

			require.NotEqual(t, -1, preShutdown)
			require.Less(t, preShutdown+1, len(names))
			assert.Equal(t, "dbus", names[preShutdown+1])
		})
	}
}

func TestPhaseList_Append(t *testing.T) {
	t.Skip("temporarily disabling until reflect.DeepEqual responds as expected")

	type args struct {
		name  string
		tasks []runtime.TaskSetupFunc
	}

	tests := []struct {
		name string
		p    PhaseList
		args args
		want PhaseList
	}{
		{
			name: "test",
			p:    PhaseList{},
			args: args{
				name:  "mount",
				tasks: []runtime.TaskSetupFunc{KexecPrepare},
			},
			want: PhaseList{runtime.Phase{Name: "mount", Tasks: []runtime.TaskSetupFunc{KexecPrepare}}},
		},
	}

	cmp := func(a, b runtime.Phase) bool { return a.Name == b.Name }

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.p = tt.p.Append(tt.args.name, tt.args.tasks...); !slices.EqualFunc(tt.p, tt.want, cmp) {
				t.Errorf("PhaseList.Append() = %v, want %v", tt.p, tt.want)
			}
		})
	}
}

func TestPhaseList_AppendWhen(t *testing.T) {
	t.Skip("temporarily disabling until reflect.DeepEqual responds as expected")

	type args struct {
		when  bool
		name  string
		tasks []runtime.TaskSetupFunc
	}

	tests := []struct {
		name string
		p    PhaseList
		args args
		want PhaseList
	}{
		{
			name: "true",
			p:    PhaseList{},
			args: args{
				when:  true,
				name:  "mount",
				tasks: []runtime.TaskSetupFunc{KexecPrepare},
			},
			want: PhaseList{runtime.Phase{Name: "mount", Tasks: []runtime.TaskSetupFunc{KexecPrepare}}},
		},
		{
			name: "false",
			p:    PhaseList{},
			args: args{
				when:  false,
				tasks: []runtime.TaskSetupFunc{KexecPrepare},
			},
			want: PhaseList{},
		},
	}

	cmp := func(a, b runtime.Phase) bool { return a.Name == b.Name }

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.p = tt.p.AppendWhen(tt.args.when, tt.args.name, tt.args.tasks...); !slices.EqualFunc(tt.p, tt.want, cmp) {
				t.Errorf("PhaseList.AppendWhen() = %v, want %v", tt.p, tt.want)
			}
		})
	}
}

func TestKillWorkloadsPhaseOrdering(t *testing.T) {
	t.Setenv("PLATFORM", "container")

	state, err := NewState()
	require.NoError(t, err)

	metalPlatform := &metal.Metal{}
	state.platform = metalPlatform
	state.machine.platform = metalPlatform

	rt := NewRuntime(
		state,
		NewEvents(1000, 10),
		logging.NewCircularBufferLoggingManager(log.New(t.Output(), "fallback logger: ", log.Flags())),
	)
	sequencer := NewSequencer()

	for _, tt := range []struct {
		name   string
		phases []runtime.Phase
	}{
		{
			name:   "reboot",
			phases: sequencer.Reboot(rt, &machineapi.RebootRequest{}),
		},
		{
			name:   "reset",
			phases: sequencer.Reset(rt, resetOptions{}),
		},
		{
			name:   "shutdown",
			phases: sequencer.Shutdown(rt, &machineapi.ShutdownRequest{}),
		},
		{
			name:   "stage upgrade",
			phases: sequencer.StageUpgrade(rt, &machineapi.UpgradeRequest{}),
		},
		{
			name:   "upgrade",
			phases: sequencer.Upgrade(rt, &machineapi.UpgradeRequest{}),
		},
		{
			name:   "emergency cleanup",
			phases: sequencer.EmergencyVolumeCleanup(rt),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			names := make([]string, 0, len(tt.phases))
			for _, phase := range tt.phases {
				names = append(names, phase.Name)
			}

			killWorkloads := slices.Index(names, "killWorkloads")
			require.NotEqual(t, -1, killWorkloads, "phases: %v", names)

			// the workloads are killed after their runtimes are stopped...
			if stopServices := slices.Index(names, "stopServices"); stopServices != -1 {
				assert.Less(t, stopServices, killWorkloads, "phases: %v", names)
			}

			// ...and right before the mounts they leave behind are unmounted
			require.Less(t, killWorkloads+1, len(names))
			assert.Contains(t, []string{"umount", "unmount"}, names[killWorkloads+1], "phases: %v", names)
		})
	}
}

func TestIsPodMount(t *testing.T) {
	t.Parallel()

	// the volumes mounted by the block controllers
	managed := map[string]struct{}{
		"/var":                {},
		"/var/lib/containerd": {},
		"/var/log":            {},
		"/var/mnt/data":       {},
	}

	for mountpoint, expected := range map[string]bool{
		"/var":                     false,
		"/var/lib/kubelet/pods/x":  true,
		"/var/lib/containerd":      false, // promotable partition, unmounted by its controller
		"/var/lib/containerd/io.x": true,
		"/var/log":                 false,
		"/var/mnt/data":            false, // user volume, unmounted by its controller
		"/var/mnt/data/pod-mount":  true,  // e.g. a mount propagated from a pod
		"/var/mnt/unmanaged":       true,
		"/run/containerd/io.containerd.runtime.v2.task/k8s.io/d8e14569/rootfs": true,
		"/run/containerd/io.containerd.grpc.v1.cri/sandboxes/d8e14569/shm":     false,
		"/run/containerd": false,
		"/system/run/containerd/io.containerd.runtime.v2.task/system/apid/rootfs": false,
	} {
		assert.Equal(t, expected, isPodMount(mountpoint, managed), mountpoint)
	}
}

type stateTarget struct{}

func (stateTarget) Wipe(context.Context, func(string, ...any)) error { return nil }

func (stateTarget) GetLabel() string { return "STATE" }

func TestResetClearsTPMOnlyOnFullSystemDiskWipe(t *testing.T) {
	t.Setenv("PLATFORM", "container")

	state, err := NewState()
	require.NoError(t, err)

	metalPlatform := &metal.Metal{}
	state.platform = metalPlatform
	state.machine.platform = metalPlatform

	rt := NewRuntime(
		state,
		NewEvents(1000, 10),
		logging.NewCircularBufferLoggingManager(log.New(t.Output(), "fallback logger: ", log.Flags())),
	)
	sequencer := NewSequencer()

	for _, tt := range []struct {
		name     string
		in       resetOptions
		expected bool
	}{
		{
			name:     "all",
			in:       resetOptions{mode: machineapi.ResetRequest_ALL},
			expected: true,
		},
		{
			name:     "system disk",
			in:       resetOptions{mode: machineapi.ResetRequest_SYSTEM_DISK},
			expected: true,
		},
		{
			name: "user disks",
			in:   resetOptions{mode: machineapi.ResetRequest_USER_DISKS},
		},
		{
			name: "system disk partitions",
			in:   resetOptions{mode: machineapi.ResetRequest_SYSTEM_DISK, targets: []runtime.PartitionTarget{stateTarget{}}},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			names := xslices.Map(sequencer.Reset(rt, tt.in), func(p runtime.Phase) string { return p.Name })

			clearTPM := slices.Index(names, "clearTPM")

			if !tt.expected {
				assert.Equal(t, -1, clearTPM, "phases: %v", names)

				return
			}

			require.NotEqual(t, -1, clearTPM, "phases: %v", names)

			// the TPM is cleared after the system disk is wiped, and before the reboot
			assert.Less(t, slices.Index(names, "reset"), clearTPM, "phases: %v", names)
			assert.Equal(t, "reboot", names[clearTPM+1], "phases: %v", names)
		})
	}
}
