// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package k8s

import (
	"context"
	"fmt"
	"strings"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/safe"
	"go.uber.org/zap"

	k8sadapter "github.com/siderolabs/talos/internal/app/machined/pkg/adapters/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
)

// APIServerStatusController publishes the status of the local kube-apiserver static pod.
type APIServerStatusController struct{}

// Name implements controller.Controller interface.
func (ctrl *APIServerStatusController) Name() string {
	return "k8s.APIServerStatusController"
}

// Inputs implements controller.Controller interface.
func (ctrl *APIServerStatusController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: k8s.NamespaceName,
			Type:      k8s.StaticPodStatusType,
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.Controller interface.
func (ctrl *APIServerStatusController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: k8s.APIServerStatusType,
			Kind: controller.OutputExclusive,
		},
	}
}

// Run implements controller.Controller interface.
func (ctrl *APIServerStatusController) Run(ctx context.Context, r controller.Runtime, _ *zap.Logger) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		staticPodStatuses, err := safe.ReaderListAll[*k8s.StaticPodStatus](ctx, r)
		if err != nil {
			return fmt.Errorf("error listing static pod statuses: %w", err)
		}

		staticPodStatus, found := staticPodStatuses.Find(func(status *k8s.StaticPodStatus) bool {
			return strings.HasPrefix(status.Metadata().ID(), "kube-system/"+k8s.APIServerID+"-")
		})

		r.StartTrackingOutputs()

		if found {
			ready, err := k8sadapter.StaticPodStatus(staticPodStatus).Ready()
			if err != nil {
				return fmt.Errorf("error parsing kube-apiserver static pod status: %w", err)
			}

			if err = safe.WriterModify(ctx, r, k8s.NewAPIServerStatus(k8s.NamespaceName, k8s.APIServerStatusID), func(status *k8s.APIServerStatus) error {
				status.TypedSpec().Ready = ready

				return nil
			}); err != nil {
				return fmt.Errorf("error modifying kube-apiserver status: %w", err)
			}
		}

		if err = safe.CleanupOutputs[*k8s.APIServerStatus](ctx, r); err != nil {
			return err
		}
	}
}
