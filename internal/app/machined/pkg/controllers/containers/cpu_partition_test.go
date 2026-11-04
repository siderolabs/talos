// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers_test

import (
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	"github.com/siderolabs/talos/pkg/machinery/resources/containers"
	"github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

func (suite *RuntimeSuite) assertWaiting(id string) {
	ctest.AssertNoResource[*containers.ContainerInstanceStatus](suite, id)

	runner := suite.runner

	suite.Require().Never(func() bool { return runner.wasStarted(id) }, 200*time.Millisecond, 10*time.Millisecond)
}

func (suite *RuntimeSuite) assertStarted(id string) {
	ctest.AssertResource(suite, id, func(status *containers.ContainerInstanceStatus, asrt *assert.Assertions) {
		asrt.Equal(containers.ContainerInstancePhaseRunning, status.TypedSpec().Phase)
		asrt.Empty(status.TypedSpec().Error)
	})
}

func (suite *RuntimeSuite) TestCPUPartitionGatesFirstStart() {
	markCRIUp(suite)
	suite.createLifecycle()
	ctest.SetCPUPartition(suite, runtime.CPUPartitionStatusSpec{Ready: false})

	const id = "pinned-0"

	suite.createInstanceSpec(id)
	suite.assertWaiting(id)

	ctest.SetCPUPartition(suite, runtime.CPUPartitionStatusSpec{Ready: true})
	suite.assertStarted(id)
}

func (suite *RuntimeSuite) TestNoCPUPartitionStatusGatesStart() {
	markCRIUp(suite)
	suite.createLifecycle()
	suite.Destroy(runtime.NewCPUPartitionStatus())

	const id = "pinned-1"

	suite.createInstanceSpec(id)
	suite.assertWaiting(id)
}
