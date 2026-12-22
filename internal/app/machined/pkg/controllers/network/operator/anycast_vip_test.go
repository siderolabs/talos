// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package operator_test

import (
	"net/netip"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/cosi-project/runtime/pkg/state/impl/inmem"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
	corev1 "k8s.io/api/core/v1"

	k8sadapter "github.com/siderolabs/talos/internal/app/machined/pkg/adapters/k8s"
	"github.com/siderolabs/talos/internal/app/machined/pkg/controllers/network/operator"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
	"github.com/siderolabs/talos/pkg/machinery/resources/network"
)

func TestAnycastVIP(t *testing.T) {
	t.Parallel()

	st := state.WrapCore(inmem.NewState())
	vip := operator.NewAnycastVIP(zaptest.NewLogger(t), "lo", network.AnycastVIPOperatorSpec{IP: netip.MustParseAddr("10.250.0.1")}, st)

	notifyCh := make(chan struct{})

	go vip.Run(t.Context(), notifyCh)

	waitNotify := func() {
		select {
		case <-notifyCh:
		case <-time.After(5 * time.Second):
			require.FailNow(t, "operator did not notify")
		}
	}

	pod := k8s.NewStaticPodStatus(k8s.NamespaceName, "kube-system/kube-apiserver-node")

	setReady := func(ready bool) {
		status := corev1.ConditionFalse
		if ready {
			status = corev1.ConditionTrue
		}

		require.NoError(t, safe.StateModify(t.Context(), st, pod, func(r *k8s.StaticPodStatus) error {
			return k8sadapter.StaticPodStatus(r).SetStatus(&corev1.PodStatus{
				Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: status}},
			})
		}))
	}

	requireAssigned := func() {
		specs := vip.AddressSpecs()
		require.Len(t, specs, 1)
		require.Equal(t, netip.MustParsePrefix("10.250.0.1/32"), specs[0].Address)
		require.Equal(t, "lo", specs[0].LinkName)
	}

	require.Empty(t, vip.AddressSpecs())

	// the VIP is assigned once the kube-apiserver pod is ready
	setReady(true)
	waitNotify()
	requireAssigned()

	// removed while the pod is not ready
	setReady(false)
	waitNotify()
	require.Empty(t, vip.AddressSpecs())

	// assigned again once the pod recovers
	setReady(true)
	waitNotify()
	requireAssigned()

	// and removed once the pod is gone
	require.NoError(t, st.Destroy(t.Context(), pod.Metadata()))
	waitNotify()
	require.Empty(t, vip.AddressSpecs())
}
