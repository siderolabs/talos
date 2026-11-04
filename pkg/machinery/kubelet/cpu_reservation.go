// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package kubelet

import (
	"errors"
	"fmt"
	"slices"
)

// CPU manager policies and policy options (see k8s.io/kubernetes/pkg/kubelet/cm/cpumanager).
const (
	CPUManagerPolicyNone = "none"
	// CPUManagerPolicyStatic is the CPU manager policy Talos sets while kubepods is bounded.
	CPUManagerPolicyStatic = "static"

	CPUManagerPolicyOptionStrictCPUReservation = "strict-cpu-reservation"
)

// ValidateCPUReservationConfiguration rejects kubelet settings which conflict with the static CPU
// manager policy and reserved CPUs Talos derives from a CPU partition policy bounding kubepods.
func ValidateCPUReservationConfiguration(extraConfig map[string]any, extraArgs map[string][]string) error {
	var errs error

	if _, ok := extraConfig["reservedSystemCPUs"]; ok {
		errs = errors.Join(errs, errors.New(`"reservedSystemCPUs" is derived from the CPU partition kubepods root and can't be set`))
	}

	if policy, ok := extraConfig["cpuManagerPolicy"]; ok && policy != CPUManagerPolicyStatic {
		errs = errors.Join(errs, fmt.Errorf(`"cpuManagerPolicy" %v conflicts with the CPU partition kubepods root, which requires %q`, policy, CPUManagerPolicyStatic))
	}

	// The kubelet refuses to start with reservedSystemCPUs and either reserved cgroup.
	for _, field := range []string{"systemReservedCgroup", "kubeReservedCgroup"} {
		if _, ok := extraConfig[field]; ok {
			errs = errors.Join(errs, fmt.Errorf(`%q can't be used with the reserved CPUs derived from the CPU partition kubepods root`, field))
		}
	}

	return errors.Join(errs, validateCPUReservationArgs(extraArgs))
}

func validateCPUReservationArgs(extraArgs map[string][]string) error {
	var errs error

	for flag, values := range extraArgs {
		switch normalized := normalizeFlag(flag); normalized {
		case "reserved-cpus":
			errs = errors.Join(errs, errors.New(`"reserved-cpus" is derived from the CPU partition kubepods root and can't be set`))
		case "system-reserved-cgroup", "kube-reserved-cgroup":
			errs = errors.Join(errs, fmt.Errorf(`%q can't be used with the reserved CPUs derived from the CPU partition kubepods root`, normalized))
		case "cpu-manager-policy":
			if slices.ContainsFunc(values, func(v string) bool { return v != CPUManagerPolicyStatic }) {
				errs = errors.Join(errs, fmt.Errorf(`"cpu-manager-policy" conflicts with the CPU partition kubepods root, which requires %q`, CPUManagerPolicyStatic))
			}
		}
	}

	return errs
}
