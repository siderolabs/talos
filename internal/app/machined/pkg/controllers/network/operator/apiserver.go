// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package operator

import (
	"github.com/cosi-project/runtime/pkg/state"

	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
)

// apiServerReady reports whether the kube-apiserver status from the watch event is ready.
func apiServerReady(event state.Event) bool {
	if event.Type == state.Destroyed {
		return false
	}

	status, ok := event.Resource.(*k8s.APIServerStatus)

	return ok && status.TypedSpec().Ready
}

// apiServerLost reports whether the watch event is a kube-apiserver status which is gone or not ready.
//
// Events for other resources are ignored.
func apiServerLost(event state.Event) bool {
	if event.Type == state.Errored || event.Resource == nil || event.Resource.Metadata().Type() != k8s.APIServerStatusType {
		return false
	}

	return !apiServerReady(event)
}
