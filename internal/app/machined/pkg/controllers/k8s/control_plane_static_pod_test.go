// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package k8s_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/rtestutils"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
	corev1 "k8s.io/api/core/v1"
	apiresource "k8s.io/apimachinery/pkg/api/resource"

	k8sadapter "github.com/siderolabs/talos/internal/app/machined/pkg/adapters/k8s"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/ctest"
	k8sctrl "github.com/siderolabs/talos/internal/app/machined/pkg/controllers/k8s"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/k8s/internal/k8stemplates"
	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/etcd"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/v1alpha1"
)

type ControlPlaneStaticPodSuite struct {
	ctest.DefaultSuite
}

func (suite *ControlPlaneStaticPodSuite) TestReconcileDefaults() {
	secretStatus := k8s.NewSecretsStatus(k8s.ControlPlaneNamespaceName, k8s.StaticPodSecretsStaticPodID)
	configStatus := k8s.NewConfigStatus(k8s.ControlPlaneNamespaceName, k8s.ConfigStatusStaticPodID)
	configAPIServer := k8s.NewAPIServerConfig(k8s.FinalAPIServerConfigID)
	configControllerManager := k8s.NewControllerManagerConfig(k8s.FinalControllerManagerConfigID)
	configControllerManager.TypedSpec().Enabled = true
	configScheduler := k8s.NewSchedulerConfig(k8s.FinalSchedulerConfigID)
	configScheduler.TypedSpec().Enabled = true

	suite.Require().NoError(suite.State().Create(suite.Ctx(), configStatus))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), secretStatus))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), configAPIServer))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), configControllerManager))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), configScheduler))

	rtestutils.AssertResources(
		suite.Ctx(),
		suite.T(),
		suite.State(),
		[]resource.ID{
			k8s.APIServerID,
			k8s.ControllerManagerID,
			k8s.SchedulerID,
		},
		func(staticPod *k8s.StaticPod, asrt *assert.Assertions) {
			_, err := k8sadapter.StaticPod(staticPod).Pod()
			suite.Require().NoError(err)
		},
	)
}

func (suite *ControlPlaneStaticPodSuite) TestControlPlaneStaticPodsExceptScheduler() {
	configStatus := k8s.NewConfigStatus(k8s.ControlPlaneNamespaceName, k8s.ConfigStatusStaticPodID)
	secretStatus := k8s.NewSecretsStatus(k8s.ControlPlaneNamespaceName, k8s.StaticPodSecretsStaticPodID)
	configAPIServer := k8s.NewAPIServerConfig(k8s.FinalAPIServerConfigID)
	configControllerManager := k8s.NewControllerManagerConfig(k8s.FinalControllerManagerConfigID)
	configControllerManager.TypedSpec().Enabled = true
	configScheduler := k8s.NewSchedulerConfig(k8s.FinalSchedulerConfigID)
	configScheduler.TypedSpec().Enabled = true

	suite.Require().NoError(suite.State().Create(suite.Ctx(), configStatus))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), secretStatus))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), configAPIServer))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), configControllerManager))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), configScheduler))

	rtestutils.AssertResources(
		suite.Ctx(),
		suite.T(),
		suite.State(),
		[]resource.ID{
			k8s.APIServerID,
			k8s.ControllerManagerID,
			k8s.SchedulerID,
		},
		func(*k8s.StaticPod, *assert.Assertions) {},
	)

	configScheduler.TypedSpec().Enabled = false
	suite.Require().NoError(suite.State().Update(suite.Ctx(), configScheduler))

	rtestutils.AssertResources(
		suite.Ctx(),
		suite.T(),
		suite.State(),
		[]resource.ID{
			k8s.APIServerID,
			k8s.ControllerManagerID,
		},
		func(*k8s.StaticPod, *assert.Assertions) {},
	)
}

func (suite *ControlPlaneStaticPodSuite) TestReconcileStaticPodResources() {
	configStatus := k8s.NewConfigStatus(k8s.ControlPlaneNamespaceName, k8s.ConfigStatusStaticPodID)
	secretStatus := k8s.NewSecretsStatus(k8s.ControlPlaneNamespaceName, k8s.StaticPodSecretsStaticPodID)

	configAPIServer := k8s.NewAPIServerConfig(k8s.FinalAPIServerConfigID)
	configControllerManager := k8s.NewControllerManagerConfig(k8s.FinalControllerManagerConfigID)
	configControllerManager.TypedSpec().Enabled = true
	configScheduler := k8s.NewSchedulerConfig(k8s.FinalSchedulerConfigID)
	configScheduler.TypedSpec().Enabled = true

	suite.Require().NoError(suite.State().Create(suite.Ctx(), configStatus))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), secretStatus))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), configAPIServer))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), configControllerManager))
	suite.Require().NoError(suite.State().Create(suite.Ctx(), configScheduler))

	tests := []struct {
		resources   k8s.Resources
		expected    corev1.ResourceRequirements
		expectedEnv corev1.EnvVar
	}{
		{
			resources: k8s.Resources{
				Requests: map[string]string{
					string(corev1.ResourceCPU):    "100m",
					string(corev1.ResourceMemory): "256Mi",
				},
			},
			expected: corev1.ResourceRequirements{
				Requests: map[corev1.ResourceName]apiresource.Quantity{
					corev1.ResourceCPU:    apiresource.MustParse("100m"),
					corev1.ResourceMemory: apiresource.MustParse("256Mi"),
				},
			},
		},
		{
			resources: k8s.Resources{
				Requests: map[string]string{
					string(corev1.ResourceCPU):    "100m",
					string(corev1.ResourceMemory): "256Mi",
				},
				Limits: map[string]string{
					string(corev1.ResourceCPU):    "1",
					string(corev1.ResourceMemory): "1Gi",
				},
			},
			expected: corev1.ResourceRequirements{
				Requests: map[corev1.ResourceName]apiresource.Quantity{
					corev1.ResourceCPU:    apiresource.MustParse("100m"),
					corev1.ResourceMemory: apiresource.MustParse("256Mi"),
				},
				Limits: map[corev1.ResourceName]apiresource.Quantity{
					corev1.ResourceCPU:    apiresource.MustParse("1"),
					corev1.ResourceMemory: apiresource.MustParse("1Gi"),
				},
			},
			expectedEnv: corev1.EnvVar{
				Name:  "GOMEMLIMIT",
				Value: strconv.FormatInt(1024*1024*1024*k8stemplates.GoGCMemLimitPercentage/100, 10),
			},
		},
	}
	for _, test := range tests {
		configAPIServer.TypedSpec().Resources = test.resources
		configControllerManager.TypedSpec().Resources = test.resources
		configScheduler.TypedSpec().Resources = test.resources

		suite.Require().NoError(suite.State().Update(suite.Ctx(), configAPIServer))
		suite.Require().NoError(suite.State().Update(suite.Ctx(), configControllerManager))
		suite.Require().NoError(suite.State().Update(suite.Ctx(), configScheduler))

		rtestutils.AssertResources(
			suite.Ctx(),
			suite.T(),
			suite.State(),
			[]resource.ID{
				k8s.APIServerID,
				k8s.ControllerManagerID,
				k8s.SchedulerID,
			},
			func(staticPod *k8s.StaticPod, assert *assert.Assertions) {
				pod, err := k8sadapter.StaticPod(staticPod).Pod()
				suite.Require().NoError(err)

				assert.NotEmpty(pod.Spec.Containers)

				assert.Equal(test.expected, pod.Spec.Containers[0].Resources)

				if test.expectedEnv.Name != "" {
					assert.Contains(pod.Spec.Containers[0].Env, test.expectedEnv)
				}
			},
		)
	}
}

// etcdGracePeriod is the grace period used in the tests.
const etcdGracePeriod = 2 * time.Second

var controlPlaneStaticPodIDs = []resource.ID{
	k8s.APIServerID,
	k8s.ControllerManagerID,
	k8s.SchedulerID,
}

// startControlPlane brings up the control plane static pods with etcd running.
func (suite *ControlPlaneStaticPodSuite) startControlPlane() {
	configControllerManager := k8s.NewControllerManagerConfig(k8s.FinalControllerManagerConfigID)
	configControllerManager.TypedSpec().Enabled = true
	configScheduler := k8s.NewSchedulerConfig(k8s.FinalSchedulerConfigID)
	configScheduler.TypedSpec().Enabled = true

	suite.Create(etcd.NewServiceSpec())
	suite.Create(k8s.NewConfigStatus(k8s.ControlPlaneNamespaceName, k8s.ConfigStatusStaticPodID))
	suite.Create(k8s.NewSecretsStatus(k8s.ControlPlaneNamespaceName, k8s.StaticPodSecretsStaticPodID))
	suite.Create(k8s.NewAPIServerConfig(k8s.FinalAPIServerConfigID))
	suite.Create(configControllerManager)
	suite.Create(configScheduler)

	rtestutils.AssertResources(suite.Ctx(), suite.T(), suite.State(), controlPlaneStaticPodIDs, func(*k8s.StaticPod, *assert.Assertions) {})
}

func (suite *ControlPlaneStaticPodSuite) setEtcdHealthy(healthy bool) {
	ctest.UpdateWithConflicts(suite, v1alpha1.NewService("etcd"), func(service *v1alpha1.Service) error {
		service.TypedSpec().Healthy = healthy

		return nil
	})
}

// assertStaticPodsKept verifies that the static pods are not removed for the given duration.
func (suite *ControlPlaneStaticPodSuite) assertStaticPodsKept(duration time.Duration) {
	suite.Never(func() bool {
		pods, err := safe.StateListAll[*k8s.StaticPod](suite.Ctx(), suite.State())
		suite.Require().NoError(err)

		return pods.Len() != len(controlPlaneStaticPodIDs)
	}, duration, 50*time.Millisecond)
}

func (suite *ControlPlaneStaticPodSuite) assertNoStaticPods(timeout time.Duration) {
	ctx, cancel := context.WithTimeout(suite.Ctx(), timeout)
	defer cancel()

	for _, id := range controlPlaneStaticPodIDs {
		rtestutils.AssertNoResource[*k8s.StaticPod](ctx, suite.T(), suite.State(), id)
	}
}

func (suite *ControlPlaneStaticPodSuite) TestEtcdRestart() {
	suite.startControlPlane()

	// etcd is restarted: the static pods are kept, and they are still updated
	suite.setEtcdHealthy(false)

	ctest.UpdateWithConflicts(suite, k8s.NewSecretsStatus(k8s.ControlPlaneNamespaceName, k8s.StaticPodSecretsStaticPodID), func(status *k8s.SecretsStatus) error {
		status.TypedSpec().EtcdCAFingerprint = "fingerprint"

		return nil
	})

	rtestutils.AssertResource(suite.Ctx(), suite.T(), suite.State(), k8s.APIServerID, func(staticPod *k8s.StaticPod, asrt *assert.Assertions) {
		pod, err := k8sadapter.StaticPod(staticPod).Pod()
		asrt.NoError(err)
		asrt.Equal("fingerprint", pod.Annotations[constants.AnnotationStaticPodEtcdCAFingerprint])
	})

	suite.assertStaticPodsKept(etcdGracePeriod / 2)

	// etcd is back within the grace period, so the static pods survive it
	suite.setEtcdHealthy(true)

	suite.assertStaticPodsKept(etcdGracePeriod)

	// the next restart gets the full grace period once again
	suite.setEtcdHealthy(false)

	suite.assertStaticPodsKept(etcdGracePeriod / 2)

	suite.setEtcdHealthy(true)
}

func (suite *ControlPlaneStaticPodSuite) TestEtcdDown() {
	suite.startControlPlane()

	// etcd doesn't come back, so the static pods are removed after the grace period
	suite.setEtcdHealthy(false)

	suite.assertStaticPodsKept(etcdGracePeriod / 2)

	suite.assertNoStaticPods(etcdGracePeriod)

	// the static pods are back as soon as etcd is healthy
	suite.setEtcdHealthy(true)

	rtestutils.AssertResources(suite.Ctx(), suite.T(), suite.State(), controlPlaneStaticPodIDs, func(*k8s.StaticPod, *assert.Assertions) {})

	// etcd is unhealthy once again, and the grace period starts over
	suite.setEtcdHealthy(false)

	suite.assertStaticPodsKept(etcdGracePeriod / 2)

	suite.setEtcdHealthy(true)
}

func (suite *ControlPlaneStaticPodSuite) TestEtcdStopped() {
	suite.startControlPlane()

	// etcd is stopped for good (the service spec is removed), so there is no grace period
	suite.Destroy(etcd.NewServiceSpec())
	suite.setEtcdHealthy(false)

	suite.assertNoStaticPods(etcdGracePeriod / 2)

	suite.setEtcdHealthy(true)
}

func TestControlPlaneStaticPodSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, &ControlPlaneStaticPodSuite{
		Timeout: 10 * time.Second,
		AfterSetup: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.Runtime().RegisterController(&k8sctrl.ControlPlaneStaticPodController{EtcdGracePeriod: etcdGracePeriod}))

			etcdService := v1alpha1.NewService("etcd")
			etcdService.TypedSpec().Running = true
			etcdService.TypedSpec().Healthy = true

			suite.Require().NoError(suite.State().Create(suite.Ctx(), etcdService))
		},
		AfterTearDown: func(suite *ctest.DefaultSuite) {
			suite.Require().NoError(suite.State().Destroy(suite.Ctx(), v1alpha1.NewService("etcd").Metadata()))
		},
	})
}
