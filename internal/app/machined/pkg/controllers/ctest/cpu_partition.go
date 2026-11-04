// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package ctest

import (
	"github.com/cosi-project/runtime/pkg/safe"

	runtimeres "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// SetCPUPartition publishes the CPU partition status of the boot, which containers, the kubelet and
// virtual machines wait for.
func SetCPUPartition(s Suite, spec runtimeres.CPUPartitionStatusSpec) {
	s.Require().NoError(safe.StateModify(s.Ctx(), s.State(), runtimeres.NewCPUPartitionStatus(), func(res *runtimeres.CPUPartitionStatus) error {
		*res.TypedSpec() = spec

		return nil
	}))
}

// CPUPartitionReady publishes the status of a boot without a CPU partition policy.
func CPUPartitionReady(s Suite) {
	SetCPUPartition(s, runtimeres.CPUPartitionStatusSpec{Ready: true})
}
