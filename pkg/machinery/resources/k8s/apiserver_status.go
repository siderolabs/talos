// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package k8s

import (
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/meta"
	"github.com/cosi-project/runtime/pkg/resource/protobuf"
	"github.com/cosi-project/runtime/pkg/resource/typed"

	"github.com/siderolabs/talos/pkg/machinery/proto"
)

// APIServerStatusType is type of APIServerStatus resource.
const APIServerStatusType = resource.Type("APIServerStatuses.kubernetes.talos.dev")

// APIServerStatusID is the ID of the APIServerStatus resource.
const APIServerStatusID = resource.ID(APIServerID)

// APIServerStatus resource describes the status of the local kube-apiserver static pod.
//
// The resource exists while the kubelet reports the kube-apiserver static pod status.
type APIServerStatus = typed.Resource[APIServerStatusSpec, APIServerStatusExtension]

// APIServerStatusSpec describes the status of the local kube-apiserver.
//
//gotagsrewrite:gen
type APIServerStatusSpec struct {
	// Ready is the pod Ready condition, it reflects the kube-apiserver health only if the readiness probe is enabled.
	Ready bool `yaml:"ready" protobuf:"1"`
}

// NewAPIServerStatus initializes an APIServerStatus resource.
func NewAPIServerStatus(namespace resource.Namespace, id resource.ID) *APIServerStatus {
	return typed.NewResource[APIServerStatusSpec, APIServerStatusExtension](
		resource.NewMetadata(namespace, APIServerStatusType, id, resource.VersionUndefined),
		APIServerStatusSpec{},
	)
}

// APIServerStatusExtension provides auxiliary methods for APIServerStatus.
type APIServerStatusExtension struct{}

// ResourceDefinition implements [typed.Extension] interface.
func (APIServerStatusExtension) ResourceDefinition() meta.ResourceDefinitionSpec {
	return meta.ResourceDefinitionSpec{
		Type:             APIServerStatusType,
		Aliases:          []resource.Type{},
		DefaultNamespace: NamespaceName,
		PrintColumns: []meta.PrintColumn{
			{
				Name:     readyPrintColumn,
				JSONPath: "{.ready}",
			},
		},
	}
}

func init() {
	proto.RegisterDefaultTypes()

	err := protobuf.RegisterDynamic(APIServerStatusType, &APIServerStatus{})
	if err != nil {
		panic(err)
	}
}
