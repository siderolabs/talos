// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package k8s_test

import (
	"testing"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	corev1 "k8s.io/api/core/v1"

	k8sadapter "github.com/siderolabs/talos/internal/app/machined/pkg/adapters/k8s"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	k8sctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
)

type APIServerStatusControllerSuite struct {
	ctest.DefaultSuite
}

func (suite *APIServerStatusControllerSuite) setPodReady(id resource.ID, ready bool) {
	status := corev1.ConditionFalse
	if ready {
		status = corev1.ConditionTrue
	}

	suite.Require().NoError(safe.StateModify(suite.Ctx(), suite.State(), k8s.NewStaticPodStatus(k8s.NamespaceName, id), func(r *k8s.StaticPodStatus) error {
		return k8sadapter.StaticPodStatus(r).SetStatus(&corev1.PodStatus{
			Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: status}},
		})
	}))
}

func (suite *APIServerStatusControllerSuite) assertReady(ready bool) {
	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), k8s.APIServerStatusID,
		func(status *k8s.APIServerStatus, asrt *assert.Assertions) {
			asrt.Equal(ready, status.TypedSpec().Ready)
		})
}

func (suite *APIServerStatusControllerSuite) TestReconcile() {
	const apiServer = "kube-system/kube-apiserver-node"

	// other static pods are ignored
	suite.setPodReady("kube-system/kube-scheduler-node", true)
	rtestutils.AssertNoResource[*k8s.APIServerStatus](suite.Ctx(), suite.T(), suite.State(), k8s.APIServerStatusID)

	suite.setPodReady(apiServer, false)
	suite.assertReady(false)

	suite.setPodReady(apiServer, true)
	suite.assertReady(true)

	suite.setPodReady(apiServer, false)
	suite.assertReady(false)

	suite.Require().NoError(suite.State().Destroy(suite.Ctx(), k8s.NewStaticPodStatus(k8s.NamespaceName, apiServer).Metadata()))
	rtestutils.AssertNoResource[*k8s.APIServerStatus](suite.Ctx(), suite.T(), suite.State(), k8s.APIServerStatusID)
}

func TestAPIServerStatusControllerSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &APIServerStatusControllerSuite{
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&k8sctrl.APIServerStatusController{}))
		},
	})
}
