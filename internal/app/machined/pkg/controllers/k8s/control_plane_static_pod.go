// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package k8s

import (
	"context"
	"fmt"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"

	k8sadapter "github.com/siderolabs/talos/internal/app/machined/pkg/adapters/k8s"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/k8s/internal/k8stemplates"
	"github.com/siderolabs/talos/pkg/machinery/resources/etcd"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/v1alpha1"
)

// ControlPlaneStaticPodController manages k8s.StaticPod based on control plane configuration.
type ControlPlaneStaticPodController struct {
	// EtcdGracePeriod is the time the running control plane static pods are kept while etcd is not healthy,
	// defaults to DefaultEtcdGracePeriod.
	EtcdGracePeriod time.Duration
}

// DefaultEtcdGracePeriod is the default time the running control plane static pods are kept while etcd is not healthy.
//
// etcd is restarted by Talos when its configuration changes, and it takes several seconds for etcd to be back and healthy.
// Taking the control plane down for such a short time is way more disruptive than letting it retry: the kubelet picks up
// the changes to the static pods with a delay, so the pods are back long after etcd is.
const DefaultEtcdGracePeriod = 30 * time.Second

// Name implements controller.Controller interface.
func (ctrl *ControlPlaneStaticPodController) Name() string {
	return "k8s.ControlPlaneStaticPodController"
}

// Inputs implements controller.Controller interface.
func (ctrl *ControlPlaneStaticPodController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: k8s.ControlPlaneNamespaceName,
			Type:      k8s.APIServerConfigType,
			ID:        optional.Some(k8s.FinalAPIServerConfigID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: k8s.ControlPlaneNamespaceName,
			Type:      k8s.ControllerManagerConfigType,
			ID:        optional.Some(k8s.FinalControllerManagerConfigID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: k8s.ControlPlaneNamespaceName,
			Type:      k8s.SchedulerConfigType,
			ID:        optional.Some(k8s.FinalSchedulerConfigID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: k8s.ControlPlaneNamespaceName,
			Type:      k8s.SecretsStatusType,
			ID:        optional.Some(k8s.StaticPodSecretsStaticPodID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: k8s.ControlPlaneNamespaceName,
			Type:      k8s.ConfigStatusType,
			ID:        optional.Some(k8s.ConfigStatusStaticPodID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: v1alpha1.NamespaceName,
			Type:      v1alpha1.ServiceType,
			ID:        optional.Some("etcd"),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: etcd.NamespaceName,
			Type:      etcd.ServiceSpecType,
			ID:        optional.Some(etcd.ServiceSpecID),
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *ControlPlaneStaticPodController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: k8s.StaticPodType,
			Kind: controller.OutputShared,
		},
	}
}

// Run implements controller.Controller interface.
//
//nolint:gocyclo,cyclop
func (ctrl *ControlPlaneStaticPodController) Run(ctx context.Context, r controller.Runtime, logger *zap.Logger) error {
	gracePeriod := ctrl.EtcdGracePeriod
	if gracePeriod == 0 {
		gracePeriod = DefaultEtcdGracePeriod
	}

	var (
		// podsRunning is true if the static pods were produced on the previous iteration.
		podsRunning bool
		// graceDeadline is the moment the static pods are taken down unless etcd is back, zero if etcd is healthy.
		graceDeadline time.Time
	)

	graceTimer := time.NewTimer(gracePeriod)
	graceTimer.Stop()

	defer graceTimer.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		case <-graceTimer.C:
		}

		// wait for etcd to be healthy as kube-apiserver is using local etcd instance
		etcdHealthy, etcdExpected, err := ctrl.etcdStatus(ctx, r)
		if err != nil {
			return err
		}

		switch {
		case etcdHealthy:
			if !graceDeadline.IsZero() {
				logger.Info("etcd is healthy again, keeping the control plane static pods")
			}

			graceDeadline = time.Time{}

			graceTimer.Stop()
		case !podsRunning || !etcdExpected:
			// either there is nothing to keep, or etcd is not coming back
			graceDeadline = time.Time{}

			graceTimer.Stop()
		case graceDeadline.IsZero():
			// etcd went down while the control plane is running: this might be a restart of etcd, so give it some time to come back
			graceDeadline = time.Now().Add(gracePeriod)

			graceTimer.Reset(gracePeriod)

			logger.Info("etcd is not healthy, keeping the control plane static pods for a while", zap.Duration("grace_period", gracePeriod))
		case !time.Now().Before(graceDeadline):
			logger.Info("etcd is still not healthy, removing the control plane static pods")

			graceDeadline = time.Time{}
		}

		etcdReady := etcdHealthy || !graceDeadline.IsZero()

		secretsStatusResource, err := safe.ReaderGetByID[*k8s.SecretsStatus](ctx, r, k8s.StaticPodSecretsStaticPodID)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("failed to get secrets status resource: %w", err)
		}

		configStatusResource, err := safe.ReaderGetByID[*k8s.ConfigStatus](ctx, r, k8s.ConfigStatusStaticPodID)
		if err != nil && !state.IsNotFoundError(err) {
			return fmt.Errorf("failed to get config status resource: %w", err)
		}

		r.StartTrackingOutputs()

		// pre-condition to produce static pods
		podsRunning = etcdReady && configStatusResource != nil && secretsStatusResource != nil

		if podsRunning {
			configVersion := configStatusResource.TypedSpec().Version
			secretsStatus := secretsStatusResource.TypedSpec()

			for _, manageFunc := range []func(context.Context, controller.Runtime, *zap.Logger, *k8s.SecretsStatusSpec, string) error{
				ctrl.manageAPIServer,
				ctrl.manageControllerManager,
				ctrl.manageScheduler,
			} {
				if err = manageFunc(ctx, r, logger, secretsStatus, configVersion); err != nil {
					return err
				}
			}
		}

		// clean up static pods which haven't been touched
		if err := safe.CleanupOutputs[*k8s.StaticPod](ctx, r); err != nil {
			return fmt.Errorf("failed to cleanup outputs: %w", err)
		}
	}
}

// etcdStatus reports whether etcd is healthy, and whether etcd is expected to be running at all.
//
// The etcd service spec is kept while etcd is restarted, and it is removed when etcd is stopped for good.
func (ctrl *ControlPlaneStaticPodController) etcdStatus(ctx context.Context, r controller.Reader) (healthy, expected bool, err error) {
	etcdService, err := safe.ReaderGetByID[*v1alpha1.Service](ctx, r, "etcd")
	if err != nil && !state.IsNotFoundError(err) {
		return false, false, fmt.Errorf("failed to get etcd service status: %w", err)
	}

	etcdServiceSpec, err := safe.ReaderGetByID[*etcd.ServiceSpec](ctx, r, etcd.ServiceSpecID)
	if err != nil && !state.IsNotFoundError(err) {
		return false, false, fmt.Errorf("failed to get etcd service spec: %w", err)
	}

	return etcdService != nil && etcdService.TypedSpec().Healthy, etcdServiceSpec != nil, nil
}

//nolint:gocyclo
func (ctrl *ControlPlaneStaticPodController) manageAPIServer(ctx context.Context, r controller.Runtime, _ *zap.Logger,
	secretsStatus *k8s.SecretsStatusSpec, configVersion string,
) error {
	configResource, err := safe.ReaderGetByID[*k8s.APIServerConfig](ctx, r, k8s.FinalAPIServerConfigID)
	if err != nil {
		if state.IsNotFoundError(err) {
			// no config => no pod
			return nil
		}

		return fmt.Errorf("failed to get apiserver config: %w", err)
	}

	pod, err := k8stemplates.APIServerPod(configResource, secretsStatus.Version, secretsStatus.EtcdCAFingerprint, configVersion)
	if err != nil {
		return fmt.Errorf("error building apiserver pod: %w", err)
	}

	return safe.WriterModify(ctx, r, k8s.NewStaticPod(k8s.NamespaceName, k8s.APIServerID), func(r *k8s.StaticPod) error {
		return k8sadapter.StaticPod(r).SetPod(pod)
	})
}

func (ctrl *ControlPlaneStaticPodController) manageControllerManager(ctx context.Context, r controller.Runtime,
	_ *zap.Logger, secretsStatus *k8s.SecretsStatusSpec, _ string,
) error {
	configResource, err := safe.ReaderGetByID[*k8s.ControllerManagerConfig](ctx, r, k8s.FinalControllerManagerConfigID)
	if err != nil {
		if state.IsNotFoundError(err) {
			// no config => no pod
			return nil
		}

		return fmt.Errorf("failed to get controller-manager config: %w", err)
	}

	if !configResource.TypedSpec().Enabled {
		return nil
	}

	pod, err := k8stemplates.ControllerManagerPod(configResource, secretsStatus.Version)
	if err != nil {
		return fmt.Errorf("error building controller-manager pod: %w", err)
	}

	return safe.WriterModify(ctx, r, k8s.NewStaticPod(k8s.NamespaceName, k8s.ControllerManagerID), func(r *k8s.StaticPod) error {
		return k8sadapter.StaticPod(r).SetPod(pod)
	})
}

func (ctrl *ControlPlaneStaticPodController) manageScheduler(ctx context.Context, r controller.Runtime,
	_ *zap.Logger, secretsStatus *k8s.SecretsStatusSpec, _ string,
) error {
	configResource, err := safe.ReaderGetByID[*k8s.SchedulerConfig](ctx, r, k8s.FinalSchedulerConfigID)
	if err != nil {
		if state.IsNotFoundError(err) {
			// no config => no pod
			return nil
		}

		return fmt.Errorf("failed to get scheduler config: %w", err)
	}

	cfg := configResource.TypedSpec()

	if !cfg.Enabled {
		return nil
	}

	obj, err := k8stemplates.SchedulerPod(configResource, secretsStatus.Version)
	if err != nil {
		return fmt.Errorf("error building kube-scheduler pod: %w", err)
	}

	return safe.WriterModify(ctx, r, k8s.NewStaticPod(k8s.NamespaceName, k8s.SchedulerID), func(r *k8s.StaticPod) error {
		return k8sadapter.StaticPod(r).SetPod(obj)
	})
}
