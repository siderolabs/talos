// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hypervisor_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	hypervisorctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/hypervisor"
	"github.com/siderolabs/talos/internal/pkg/cgroup"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/hypervisorhelpers"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

var (
	cpuWeightSharedPool = constants.CgroupVirtualMachines + "/shared.partition"
	cpuWeightSlicePool  = constants.CgroupVirtualMachines + "/db.partition"
)

type VirtualMachineCPUWeightSuite struct {
	ctest.DefaultSuite

	cgroupRoot string
}

func TestVirtualMachineCPUWeightSuite(t *testing.T) {
	t.Parallel()

	s := &VirtualMachineCPUWeightSuite{}

	s.DefaultSuite = ctest.DefaultSuite{
		Timeout: 15 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			s.cgroupRoot = suite.T().TempDir()

			for _, name := range []string{constants.CgroupVirtualMachines, cpuWeightSharedPool, cpuWeightSlicePool} {
				dir := filepath.Join(s.cgroupRoot, name)
				suite.Require().NoError(os.MkdirAll(dir, 0o755))
				suite.Require().NoError(os.WriteFile(filepath.Join(dir, cgroup.CPUWeightFile), []byte("100\n"), 0o644))
			}

			suite.Require().NoError(suite.Runtime().RegisterController(&hypervisorctrl.VirtualMachineCPUWeightController{
				CgroupRoot: s.cgroupRoot,
			}))
		},
	}

	suite.Run(t, s)
}

// createVM creates the observation of a running virtual machine with one vCPU.
func (suite *VirtualMachineCPUWeightSuite) createVM(name, pool string, cpuLimit uint64) *hypervisor.VirtualMachineDomainStatus {
	return suite.createVMInState(name, pool, cpuLimit, hypervisorhelpers.VirtualMachinePowerStateRunning)
}

func (suite *VirtualMachineCPUWeightSuite) createVMInState(
	name, pool string, cpuLimit uint64, powerState hypervisorhelpers.VirtualMachinePowerState,
) *hypervisor.VirtualMachineDomainStatus {
	status := hypervisor.NewVirtualMachineDomainStatus(hypervisor.NamespaceName, name)
	status.TypedSpec().PowerState = powerState
	status.TypedSpec().VCPUs = 1
	status.TypedSpec().CPULimit = cpuLimit
	status.TypedSpec().Partition = "/" + pool
	suite.Create(status)

	return status
}

func (suite *VirtualMachineCPUWeightSuite) assertWeight(name string, expected uint64) {
	path := filepath.Join(suite.cgroupRoot, name, cgroup.CPUWeightFile)

	suite.EventuallyWithT(func(collect *assert.CollectT) {
		contents, err := os.ReadFile(path)
		if !assert.NoError(collect, err) {
			return
		}

		assert.Equal(collect, strconv.FormatUint(expected, 10), strings.TrimSpace(string(contents)), name)
	}, 10*time.Second, 10*time.Millisecond)
}

func (suite *VirtualMachineCPUWeightSuite) TestWeightFollowsLimits() {
	// root sums up to 2500m keep the results independent of a test host with at least three CPUs
	// without a limit a virtual machine weighs as a core per vCPU
	suite.createVM("unlimited", cpuWeightSharedPool, 0)
	suite.createVM("web", cpuWeightSharedPool, 200)
	db := suite.createVM("db", cpuWeightSlicePool, 300)
	// a stopped virtual machine claims nothing
	suite.createVMInState("stopped", cpuWeightSlicePool, 4000, hypervisorhelpers.VirtualMachinePowerStateStopped)
	// nor does a domain outside the root
	suite.createVM("foreign", "machine", 4000)

	// the root weighs as all virtual machines; the pools are left alone until the partition is ready
	suite.assertWeight(constants.CgroupVirtualMachines, cgroup.MillicoresToCPUWeight(1500))
	suite.assertWeight(cpuWeightSharedPool, 100)
	suite.assertWeight(cpuWeightSlicePool, 100)

	status := runtime.NewCPUPartitionStatus()
	status.TypedSpec().Ready = true
	status.TypedSpec().VirtualMachinePools = []runtime.CPUPartitionPoolSpec{
		{Name: "shared", CPUs: "0-1", Partition: "/" + cpuWeightSharedPool},
		{Name: "db", CPUs: "2-3", Partition: "/" + cpuWeightSlicePool},
	}
	suite.Create(status)

	// each pool weighs as its own virtual machines, never below the boot-time root weight
	suite.assertWeight(cpuWeightSharedPool, cgroup.WorkloadCPUWeight(1200))
	suite.assertWeight(cpuWeightSlicePool, 39)

	suite.createVM("db-replica", cpuWeightSlicePool, 900)
	suite.assertWeight(cpuWeightSlicePool, cgroup.WorkloadCPUWeight(1200))
	suite.assertWeight(constants.CgroupVirtualMachines, cgroup.MillicoresToCPUWeight(2400))

	// an unknown power state, as while libvirt is unreachable, keeps the share of a running guest
	db.TypedSpec().PowerState = hypervisorhelpers.VirtualMachinePowerStateUnknown
	suite.Update(db)
	// (the probe's root change shows the controller has seen the unknown state)
	suite.createVM("probe", cpuWeightSharedPool, 100)
	suite.assertWeight(constants.CgroupVirtualMachines, cgroup.MillicoresToCPUWeight(2500))
	suite.assertWeight(cpuWeightSlicePool, cgroup.WorkloadCPUWeight(1200))

	db.TypedSpec().PowerState = hypervisorhelpers.VirtualMachinePowerStateStopped
	suite.Update(db)
	suite.assertWeight(cpuWeightSlicePool, 39)
	suite.assertWeight(constants.CgroupVirtualMachines, cgroup.MillicoresToCPUWeight(2200))

	// a pool is not capped at the host: oversubscribed pools keep their ratio
	suite.createVM("batch", cpuWeightSlicePool, 64000)
	suite.assertWeight(cpuWeightSlicePool, cgroup.WorkloadCPUWeight(64900))
}
