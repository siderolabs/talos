// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"

	containersctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/containers"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	"github.com/siderolabs/talos/internal/pkg/cgroup"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
)

type CPUWeightSuite struct {
	ctest.DefaultSuite

	cgroupRoot string
}

func TestCPUWeightSuite(t *testing.T) {
	t.Parallel()

	s := &CPUWeightSuite{}

	s.DefaultSuite = ctest.DefaultSuite{
		Timeout: 15 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			s.cgroupRoot = suite.T().TempDir()

			dir := filepath.Join(s.cgroupRoot, constants.CgroupTalosContainersRoot)
			suite.Require().NoError(os.MkdirAll(dir, 0o755))
			suite.Require().NoError(os.WriteFile(filepath.Join(dir, cgroup.CPUWeightFile), []byte("100\n"), 0o644))

			suite.Require().NoError(suite.Runtime().RegisterController(&containersctrl.CPUWeightController{
				CgroupRoot: s.cgroupRoot,
			}))
		},
	}

	suite.Run(t, s)
}

// createInstance creates the first instance of a container and its status in the given phase.
func (suite *CPUWeightSuite) createInstance(
	name string, cpuLimit uint64, phase containers.ContainerInstancePhase,
) (*containers.ContainerInstanceSpec, *containers.ContainerInstanceStatus) {
	const generation = 1

	id := containers.InstanceID(name, generation)

	spec := containers.NewContainerInstanceSpec(containers.NamespaceName, id)
	spec.TypedSpec().ContainerID = name
	spec.TypedSpec().Generation = generation
	spec.TypedSpec().Resources.CPULimit = cpuLimit
	suite.Create(spec)

	status := containers.NewContainerInstanceStatus(containers.NamespaceName, id)
	status.TypedSpec().Phase = phase
	suite.Create(status)

	return spec, status
}

func (suite *CPUWeightSuite) assertWeight(expected uint64) {
	path := filepath.Join(suite.cgroupRoot, constants.CgroupTalosContainersRoot, cgroup.CPUWeightFile)

	suite.EventuallyWithT(func(collect *assert.CollectT) {
		contents, err := os.ReadFile(path)
		if !assert.NoError(collect, err) {
			return
		}

		assert.Equal(collect, strconv.FormatUint(expected, 10), strings.TrimSpace(string(contents)))
	}, 10*time.Second, 10*time.Millisecond)
}

func (suite *CPUWeightSuite) TestWeightFollowsLimits() {
	// limits up to the boot-time 1000m give the boot-time weight
	suite.createInstance("unlimited", 0, containers.ContainerInstancePhaseRunning)
	suite.createInstance("small", 500, containers.ContainerInstancePhaseRunning)
	suite.assertWeight(39)

	// an instance whose task is not running claims nothing
	_, large := suite.createInstance("large", 1000, containers.ContainerInstancePhaseCreated)
	suite.createInstance("done", 4000, containers.ContainerInstancePhaseTerminated)
	suite.assertWeight(39)

	// 500m + 1000m = 1500m; needs at least two CPUs on the test host
	large.TypedSpec().Phase = containers.ContainerInstancePhaseRunning
	suite.Update(large)
	suite.assertWeight(cgroup.MillicoresToCPUWeight(1500))

	large.TypedSpec().Phase = containers.ContainerInstancePhaseTerminated
	suite.Update(large)
	suite.assertWeight(39)
}

func (suite *CPUWeightSuite) TestWeightFollowsRunningInstance() {
	// the spec of a container may already ask for another limit; the running instance holds the old one
	spec, _ := suite.createInstance("web", 1500, containers.ContainerInstancePhaseRunning)
	suite.assertWeight(cgroup.MillicoresToCPUWeight(1500))

	// an instance being torn down still runs its task until the stop timeout
	suite.AddFinalizer(spec.Metadata(), "test")

	_, err := suite.State().Teardown(suite.Ctx(), spec.Metadata())
	suite.Require().NoError(err)

	// 1500m + 500m = 2000m; needs at least two CPUs on the test host
	suite.createInstance("other", 500, containers.ContainerInstancePhaseRunning)
	suite.assertWeight(cgroup.MillicoresToCPUWeight(2000))

	// the instance spec goes away only once its task is gone
	suite.RemoveFinalizer(spec.Metadata(), "test")
	suite.Destroy(spec)
	suite.assertWeight(39)
}
