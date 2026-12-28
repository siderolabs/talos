// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package cgroup provides cgroup utilities to handle nested cgroups.
//
// When Talos runs in a container, it might either share or not share the host cgroup namespace.
// If the cgroup namespace is not shared, PID 1 will appear in cgroup '/', otherwise it will be
// part of some pre-existing cgroup hierarchy.
//
// When Talos is running in a non-container mode, it is always at the root of the cgroup hierarchy.
//
// This package provides a transparent way to handle nested cgroups by providing a Path() function
// which returns the correct cgroup path based on the cgroup hierarchy available.
package cgroup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/containerd/cgroups/v3"
	"github.com/containerd/cgroups/v3/cgroup1"
	"github.com/containerd/cgroups/v3/cgroup2"
	"github.com/opencontainers/runtime-spec/specs-go"
	"github.com/siderolabs/go-debug"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/internal/pkg/containermode"
	"github.com/siderolabs/talos/pkg/machinery/constants"
)

// CommonCgroup interface presents a cgroup manager, be it v1 or v2
// It can be further extended once new methods are required.
type CommonCgroup interface {
	Delete() error
}

var root = "/"

// InitRoot initializes the root cgroup path.
//
// This function should be called once at the beginning of the program, after the cgroup
// filesystem is mounted.
//
// This function only supports cgroupv2 nesting.
func InitRoot() error {
	if cgroups.Mode() != cgroups.Unified {
		return nil
	}

	var err error

	root, err = cgroup2.NestedGroupPath("/")

	return err
}

// Root returns the root cgroup path.
func Root() string {
	return root
}

// Path returns the path to the
//
// This function handles the case when the cgroups are nested.
func Path(cgroupPath string) string {
	if cgroups.Mode() != cgroups.Unified {
		return cgroupPath
	}

	return filepath.Join(root, cgroupPath)
}

func zeroIfRace[T any](v T) T {
	if debug.RaceEnabled {
		var zeroT T

		return zeroT
	}

	return v
}

//nolint:gocyclo
func getCgroupV2Resources(name string) *cgroup2.Resources {
	switch name {
	case constants.CgroupInit:
		return &cgroup2.Resources{
			Memory: &cgroup2.Memory{
				Min:  new(int64(constants.CgroupInitReservedMemory)),
				Low:  new(int64(constants.CgroupInitReservedMemory * 2)),
				Swap: new(int64(0)),
			},
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupInitMillicores))),
			},
		}
	case constants.CgroupSystem:
		return &cgroup2.Resources{
			Memory: &cgroup2.Memory{
				Min: new(int64(constants.CgroupSystemReservedMemory)),
				Low: new(int64(constants.CgroupSystemReservedMemory * 2)),
			},
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupSystemMillicores))),
			},
		}
	case constants.CgroupSystemDebug:
		// no memory limits for the debug cgroup, only a CPU weight against the other system services
		return &cgroup2.Resources{
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupSystemDebugMillicores))),
			},
		}
	case constants.CgroupExtensions:
		return &cgroup2.Resources{
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupExtensionsMillicores))),
			},
			Pids: workloadRootPids(),
		}
	case constants.CgroupInstaller:
		return &cgroup2.Resources{
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupInstallerMillicores))),
			},
		}
	case constants.CgroupSystemRuntime:
		return &cgroup2.Resources{
			Memory: &cgroup2.Memory{
				Min:  new(int64(constants.CgroupSystemRuntimeReservedMemory)),
				Low:  new(int64(constants.CgroupSystemRuntimeReservedMemory * 2)),
				Swap: new(int64(0)),
			},
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupSystemRuntimeMillicores))),
			},
		}
	case constants.CgroupUdevd:
		return &cgroup2.Resources{
			Memory: &cgroup2.Memory{
				Min:  new(int64(constants.CgroupUdevdReservedMemory)),
				Low:  new(int64(constants.CgroupUdevdReservedMemory * 2)),
				Swap: new(int64(0)),
			},
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupUdevdMillicores))),
			},
		}
	case constants.CgroupUsermodeHelper:
		return &cgroup2.Resources{
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupUsermodeHelperMillicores))),
			},
		}
	case constants.CgroupPodRuntimeRoot:
		return &cgroup2.Resources{
			Memory: &cgroup2.Memory{
				Min: new(int64(constants.CgroupPodRuntimeRootReservedMemory)),
				Low: new(int64(constants.CgroupPodRuntimeRootSoftReservedMemory)),
			},
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupPodRuntimeRootMillicores))),
			},
		}
	case constants.CgroupPodRuntime:
		return &cgroup2.Resources{
			Memory: &cgroup2.Memory{
				Min:  new(int64(constants.CgroupPodRuntimeReservedMemory)),
				Low:  new(int64(constants.CgroupPodRuntimeReservedMemory * 2)),
				Swap: new(int64(0)),
			},
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupPodRuntimeMillicores))),
			},
		}
	case constants.CgroupPodRuntimeShim:
		return &cgroup2.Resources{
			Memory: &cgroup2.Memory{
				Min:  new(int64(constants.CgroupPodRuntimeShimReservedMemory)),
				Low:  new(int64(constants.CgroupPodRuntimeShimReservedMemory * 2)),
				Swap: new(int64(0)),
			},
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupPodRuntimeShimMillicores))),
			},
		}
	case constants.CgroupKubelet:
		return &cgroup2.Resources{
			Memory: &cgroup2.Memory{
				Min:  new(int64(constants.CgroupKubeletReservedMemory)),
				Low:  new(int64(constants.CgroupKubeletReservedMemory * 2)),
				Swap: new(int64(0)),
			},
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupKubeletMillicores))),
			},
		}
	case constants.CgroupEtcd:
		return &cgroup2.Resources{
			Memory: &cgroup2.Memory{
				Low:  new(int64(constants.CgroupEtcdReservedMemory)),
				Swap: new(int64(0)),
			},
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupEtcdMillicores))),
			},
		}
	case constants.CgroupDashboard:
		return &cgroup2.Resources{
			Memory: &cgroup2.Memory{
				Max: zeroIfRace(new(int64(constants.CgroupDashboardMaxMemory))),
			},
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupDashboardMillicores))),
			},
		}
	case constants.CgroupApid:
		return &cgroup2.Resources{
			Memory: &cgroup2.Memory{
				Min:  new(int64(constants.CgroupApidReservedMemory)),
				Low:  new(int64(constants.CgroupApidReservedMemory * 2)),
				Max:  zeroIfRace(new(int64(constants.CgroupApidMaxMemory))),
				Swap: new(int64(0)),
			},
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupApidMillicores))),
			},
		}
	case constants.CgroupTrustd:
		return &cgroup2.Resources{
			Memory: &cgroup2.Memory{
				Min:  new(int64(constants.CgroupTrustdReservedMemory)),
				Low:  new(int64(constants.CgroupTrustdReservedMemory * 2)),
				Max:  zeroIfRace(new(int64(constants.CgroupTrustdMaxMemory))),
				Swap: new(int64(0)),
			},
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupTrustdMillicores))),
			},
		}
	case constants.CgroupSystemSandbox:
		return &cgroup2.Resources{
			Memory: &cgroup2.Memory{
				Min:  new(int64(constants.CgroupSystemSandboxReservedMemory)),
				Low:  new(int64(constants.CgroupSystemSandboxReservedMemory * 2)),
				Swap: new(int64(0)),
			},
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupSystemSandboxMillicores))),
			},
		}
	case constants.CgroupTalosContainersRoot:
		// No memory reservation at the root: these are user workloads, not a reserved system
		// component. Per-container limits are applied directly by the container runtime controller.
		return &cgroup2.Resources{
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupTalosContainersMillicores))),
			},
			Pids: workloadRootPids(),
		}
	case constants.CgroupVirtualMachines:
		// Same reasoning as taloscontainers: guest workloads, so a weight against the other roots but no
		// reservation. libvirt creates the per-domain consumer cgroups below this partition itself.
		return &cgroup2.Resources{
			CPU: &cgroup2.CPU{
				Weight: new(MillicoresToCPUWeight(MilliCores(constants.CgroupVirtualMachinesMillicores))),
			},
			Pids: workloadRootPids(),
		}
	}

	return &cgroup2.Resources{}
}

// workloadRootPids enables the pids controller on a workload root without setting a limit.
//
// The cgroup2 manager only enables the controllers whose resources are set, and nothing else enables
// pids at boot, so without this the root would have no pids.max for WorkloadPidsController to own.
// A zero Max writes nothing: pids.max of the new cgroup stays "max" until the controller reconciles it.
func workloadRootPids() *cgroup2.Pids {
	return &cgroup2.Pids{}
}

// CreateCgroup creates a cgroup, with resources limits if configured and supported.
func CreateCgroup(name string) (CommonCgroup, error) {
	resources := getCgroupV2Resources(name)
	scaleMemoryProtection(resources, memoryProtectionScale())

	return CreateCgroupWithResources(name, resources)
}

// CreateCgroupWithResources creates a cgroup with the given resource limits, if supported.
func CreateCgroupWithResources(name string, resources *cgroup2.Resources) (CommonCgroup, error) {
	if containermode.InContainer() {
		// don't attempt to set resources in container mode, as they might conflict with the parent cgroup tree
		resources = &cgroup2.Resources{}
	}

	if cgroups.Mode() == cgroups.Unified {
		cg, err := cgroup2.NewManager(constants.CgroupMountPath, Path(name), resources)
		if err != nil {
			return nil, fmt.Errorf("failed to create cgroup: %w", err)
		}

		if name == constants.CgroupInit {
			if err := cg.AddProc(uint64(os.Getpid())); err != nil {
				return nil, fmt.Errorf("failed to move init process to cgroup: %w", err)
			}
		}

		return cg, nil
	}

	cg, err := cgroup1.New(cgroup1.StaticPath(name), &specs.LinuxResources{})
	if err != nil {
		return nil, fmt.Errorf("failed to create cgroup: %w", err)
	}

	if name == constants.CgroupInit {
		if err := cg.Add(cgroup1.Process{
			Pid: os.Getpid(),
		}); err != nil {
			return nil, fmt.Errorf("failed to move init process to cgroup: %w", err)
		}
	}

	return cg, nil
}

// KillCgroup kills all processes in the cgroup and deletes it.
//
// This method is only supported for cgroupv2, as cgroupv1 is legacy and only in container mode.
func KillCgroup(log *zap.Logger, name string) error {
	if cgroups.Mode() != cgroups.Unified {
		return nil
	}

	cg, err := cgroup2.Load(Path(name), cgroup2.WithMountpoint(constants.CgroupMountPath))
	if err != nil {
		return fmt.Errorf("failed to load cgroup: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), killCgroupTimeout)
	defer cancel()

	killed, err := KillCgroupProcesses(ctx, name)

	for _, process := range killed {
		log.Info("killed process in cgroup", zap.String("cgroup", name), zap.Stringer("process", process))
	}

	if err != nil {
		return fmt.Errorf("failed to kill processes in cgroup: %w", err)
	}

	if err = cg.Delete(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// killCgroupTimeout is how long KillCgroup waits for the killed processes to exit.
const killCgroupTimeout = 10 * time.Second

// KillCgroupProcesses kills all processes in the named cgroup and its descendants, and waits for them to exit.
//
// Unlike KillCgroup, the cgroup is kept. See KillProcesses for the details.
//
// This method is only supported for cgroupv2, as cgroupv1 is legacy and only in container mode.
func KillCgroupProcesses(ctx context.Context, name string) ([]Process, error) {
	if cgroups.Mode() != cgroups.Unified {
		return nil, nil
	}

	return KillProcesses(ctx, filepath.Join(constants.CgroupMountPath, Path(name)))
}
