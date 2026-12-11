// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package containers

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/resource/meta"
	"github.com/cosi-project/runtime/pkg/resource/protobuf"
	"github.com/cosi-project/runtime/pkg/resource/typed"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"

	"github.com/siderolabs/talos/pkg/machinery/proto"
	"github.com/siderolabs/talos/pkg/machinery/redactable"
)

// InstanceID builds the ID of a ContainerInstanceSpec from a container name and generation.
func InstanceID(container string, generation uint64) resource.ID {
	return fmt.Sprintf("%s-%d", container, generation)
}

// ContainerInstanceSpecType is type of ContainerInstanceSpec resource.
const ContainerInstanceSpecType = resource.Type("ContainerInstanceSpecs.containers.talos.dev")

// ContainerInstanceSpec resource represents a single execution attempt of a container.
//
// Its existence is the instruction to run; its destruction is the instruction to stop.
//
// The ID is <container>-<generation>; see InstanceID.
type ContainerInstanceSpec = typed.Resource[ContainerInstanceSpecSpec, ContainerInstanceSpecExtension]

// ContainerInstanceSpecSpec is the spec for ContainerInstanceSpec.
//
// It carries a resolved snapshot of everything needed to run one execution, so whatever runs it
// never has to re-read the container spec or image status. That keeps the execution independent of
// later changes to those inputs: a spec change destroys this instance rather than mutating it.
//
//gotagsrewrite:gen
type ContainerInstanceSpecSpec struct {
	// ContainerID is the name of the owning container, i.e. the ContainerSpec ID.
	ContainerID string `yaml:"containerID" protobuf:"1"`
	// Generation is this instance's sequence number for that container.
	Generation uint64 `yaml:"generation" protobuf:"2"`

	// Image is the digest-resolved reference to run.
	Image string `yaml:"image" protobuf:"3"`

	Entrypoint  []string           `yaml:"entrypoint,omitempty" protobuf:"4"`
	Args        []string           `yaml:"args,omitempty" protobuf:"5"`
	WorkingDir  string             `yaml:"workingDir,omitempty" protobuf:"6"`
	RunAs       ContainerRunAsSpec `yaml:"runAs,omitempty" protobuf:"7"`
	Environment []string           `yaml:"environment,omitempty" protobuf:"8"`

	// Mounts are fully resolved, with host source paths filled in.
	Mounts []ResolvedMountSpec `yaml:"mounts,omitempty" protobuf:"9"`

	Security  ContainerSecuritySpec  `yaml:"security,omitempty" protobuf:"10"`
	Network   ContainerNetworkSpec   `yaml:"network,omitempty" protobuf:"11"`
	Resources ContainerResourcesSpec `yaml:"resources,omitempty" protobuf:"12"`

	// Devices are fully resolved, with host device nodes filled in.
	Devices []ResolvedDeviceSpec `yaml:"devices,omitempty" protobuf:"13"`

	StopTimeout time.Duration `yaml:"stopTimeout,omitempty" protobuf:"14"`
	// ExecutionHash is the ContainerSpec execution hash the instance was created for.
	ExecutionHash string `yaml:"executionHash,omitempty" protobuf:"15"`

	// Runtime is the OCI runtime the container runs under: runc or runsc.
	Runtime ContainerRuntime `yaml:"runtime,omitempty" protobuf:"16"`
}

// ResolvedMountSpec is a mount with its host-side source resolved.
//
//gotagsrewrite:gen
type ResolvedMountSpec struct {
	Kind string `yaml:"kind" protobuf:"1"`
	// Source is the host path to bind from; empty for tmpfs.
	Source      string   `yaml:"source,omitempty" protobuf:"2"`
	Destination string   `yaml:"destination" protobuf:"3"`
	Size        uint64   `yaml:"size,omitempty" protobuf:"4"`
	Options     []string `yaml:"options,omitempty" protobuf:"5"`
	// VolumeID is the block volume ID of a volume mount, e.g. "u-web-content"; empty for tmpfs and hostPath.
	VolumeID string `yaml:"volumeID,omitempty" protobuf:"6"`
	// VolumeName is the name of the user, existing or external volume a volume mount refers to;
	// empty for tmpfs and hostPath.
	VolumeName string `yaml:"volumeName,omitempty" protobuf:"7"`
}

// ResolvedDeviceSpec is a device with its host-side device node resolved.
//
//gotagsrewrite:gen
type ResolvedDeviceSpec struct {
	Kind string `yaml:"kind" protobuf:"1"`
	// Source is the device node on the host, e.g. "/dev/sdb1", or "/dev/dm-0" for an encrypted volume.
	Source      string `yaml:"source" protobuf:"2"`
	Destination string `yaml:"destination" protobuf:"3"`
	// VolumeID is the block volume ID of a rawVolume device, e.g. "r-data".
	VolumeID string `yaml:"volumeID,omitempty" protobuf:"4"`
	// VolumeName is the name of the RawVolumeConfig a rawVolume device refers to.
	VolumeName string `yaml:"volumeName,omitempty" protobuf:"5"`
}

// NewContainerInstanceSpec initializes a ContainerInstanceSpec resource.
func NewContainerInstanceSpec(namespace resource.Namespace, id resource.ID) *ContainerInstanceSpec {
	return typed.NewResource[ContainerInstanceSpecSpec, ContainerInstanceSpecExtension](
		resource.NewMetadata(namespace, ContainerInstanceSpecType, id, resource.VersionUndefined),
		ContainerInstanceSpecSpec{},
	)
}

// ContainerInstanceSpecExtension is auxiliary resource data for ContainerInstanceSpec.
type ContainerInstanceSpecExtension struct{}

// ResourceDefinition implements meta.ResourceDefinitionProvider interface.
func (ContainerInstanceSpecExtension) ResourceDefinition() meta.ResourceDefinitionSpec {
	return meta.ResourceDefinitionSpec{
		Type:             ContainerInstanceSpecType,
		Aliases:          []resource.Type{"containerinstancespec", "containerinstancespecs"},
		DefaultNamespace: NamespaceName,
		PrintColumns: []meta.PrintColumn{
			{
				Name:     "Container",
				JSONPath: `{.containerID}`,
			},
			{
				Name:     "Generation",
				JSONPath: `{.generation}`,
			},
			{
				Name:     "Image",
				JSONPath: `{.image}`,
			},
		},
		// the environment, the entrypoint and the arguments come from the machine configuration
		Sensitivity: meta.Sensitive,
	}
}

func init() {
	proto.RegisterDefaultTypes()

	if err := protobuf.RegisterDynamic(ContainerInstanceSpecType, &ContainerInstanceSpec{}); err != nil {
		panic(err)
	}

	// the spec is sensitive, but it is safe to be read in the redacted form
	redactable.Register[ContainerInstanceSpecSpec, ContainerInstanceSpecExtension]()
}

// ContainerInstanceStatusType is type of ContainerInstanceStatus resource.
const ContainerInstanceStatusType = resource.Type("ContainerInstanceStatuses.containers.talos.dev")

// ContainerSpecIdLabel is the label key for the container's ID owning the labeled resource.
const ContainerSpecIdLabel = "container-spec-id"

// ContainerInstanceStatus resource reports the execution state of a ContainerInstanceSpec.
//
// It is produced by RuntimeController, the only component that actually runs the instance's task.
// The ID matches the ContainerInstanceSpec it reports on.
type ContainerInstanceStatus = typed.Resource[ContainerInstanceStatusSpec, ContainerInstanceStatusExtension]

// ContainerInstanceStatusSpec is the spec for ContainerInstanceStatus.
//
//gotagsrewrite:gen
type ContainerInstanceStatusSpec struct {
	// ContainerID is the name of the owning container, i.e. the ContainerSpec ID.
	ContainerID string `yaml:"containerID" protobuf:"1"`
	// Generation is the reported instance's sequence number for that container.
	Generation uint64 `yaml:"generation" protobuf:"2"`
	// Phase is the current execution phase.
	Phase ContainerInstancePhase `yaml:"phase" protobuf:"3"`
	// PID is the task's process ID while running.
	PID uint32 `yaml:"pid,omitempty" protobuf:"4"`
	// ExitCode is the task's exit code, meaningful only once Phase is ContainerInstancePhaseTerminated.
	ExitCode int32 `yaml:"exitCode,omitempty" protobuf:"5"`
	// Error describes why the task never started or exited abnormally.
	Error string `yaml:"error,omitempty" protobuf:"6"`
	// StartedAt is when the task's process started.
	StartedAt time.Time `yaml:"startedAt,omitempty" protobuf:"7"`
	// FinishedAt is when the task stopped running.
	FinishedAt time.Time `yaml:"finishedAt,omitempty" protobuf:"8"`
	// Refused is set when Talos didn't start the instance because the mounts or devices it was
	// created with are out of date. It says nothing about the container itself.
	Refused bool `yaml:"refused,omitempty" protobuf:"9"`
	// ErrorLastLog is the last log line(s) the task wrote before it failed.
	ErrorLastLog string `yaml:"errorLastLog,omitempty" protobuf:"10"`
}

// NewContainerInstanceStatus initializes a ContainerInstanceStatus resource.
func NewContainerInstanceStatus(namespace resource.Namespace, id resource.ID) *ContainerInstanceStatus {
	return typed.NewResource[ContainerInstanceStatusSpec, ContainerInstanceStatusExtension](
		resource.NewMetadata(namespace, ContainerInstanceStatusType, id, resource.VersionUndefined),
		ContainerInstanceStatusSpec{},
	)
}

// ContainerInstanceStatusExtension is auxiliary resource data for ContainerInstanceStatus.
type ContainerInstanceStatusExtension struct{}

// ResourceDefinition implements meta.ResourceDefinitionProvider interface.
func (ContainerInstanceStatusExtension) ResourceDefinition() meta.ResourceDefinitionSpec {
	return meta.ResourceDefinitionSpec{
		Type:             ContainerInstanceStatusType,
		Aliases:          []resource.Type{"containerinstancestatus", "containerinstancestatuses"},
		DefaultNamespace: NamespaceName,
		PrintColumns: []meta.PrintColumn{
			{
				Name:     "Container",
				JSONPath: `{.containerID}`,
			},
			{
				Name:     "Phase",
				JSONPath: `{.phase}`,
			},
			{
				Name:     "PID",
				JSONPath: `{.pid}`,
			},
			{
				Name:     "Exit Code",
				JSONPath: `{.exitCode}`,
			},
		},
	}
}

func init() {
	proto.RegisterDefaultTypes()

	if err := protobuf.RegisterDynamic(ContainerInstanceStatusType, &ContainerInstanceStatus{}); err != nil {
		panic(err)
	}
}

// InSyncWithContainerSpec reports whether the instance still matches the given container spec.
//
// The instance carries a resolved snapshot precisely so this comparison is possible: a running
// container is never mutated in place, it is replaced.
func (instanceSpec ContainerInstanceSpecSpec) InSyncWithContainerSpec(ctx context.Context, r controller.Reader, containerSpec *ContainerSpecSpec) (bool, error) {
	imageDigest, err := GetImageDigest(ctx, r, instanceSpec.ContainerID, containerSpec.Image.Ref)
	if err != nil {
		return false, err
	}

	if imageDigest != "" && imageDigest != instanceSpec.Image {
		return false, nil
	}

	expectedResolved, err := GetResolvedMountStatus(ctx, r, instanceSpec.ContainerID)
	if err != nil {
		return false, err
	}

	if !containerSpec.ResolvedMatchDeclared(expectedResolved) {
		// Nothing to compare against. A mount or device that is not ready is not drift to be fixed by
		// replacing the instance: a running container keeps its volumes held until it stops on its own,
		// and only then is a replacement created, once they are ready again.
		return false, nil
	}

	inSync := containerSpec.InstanceProcessEqual(instanceSpec) &&
		instanceSpec.ResolvedEqual(expectedResolved) &&
		containerSpec.Security.Equal(instanceSpec.Security) &&
		containerSpec.Network == instanceSpec.Network &&
		containerSpec.Resources.Equal(instanceSpec.Resources)

	return inSync, nil
}

// GetImageDigest returns the digest an instance of this container should run, or an empty string if
// imageRef has not been resolved to one.
//
// The status is only believed when it describes imageRef itself: an edited reference leaves the
// previous reference's status in place until ImageController re-pulls, and running those bytes under
// the new configuration would be running an image nobody asked for.
func GetImageDigest(ctx context.Context, r controller.Reader, containerID, imageRef string) (string, error) {
	imageStatus, err := safe.ReaderGetByID[*ContainerImageStatus](ctx, r, containerID)
	if err != nil {
		if state.IsNotFoundError(err) {
			return "", nil
		}

		return "", fmt.Errorf("failed to get image status %q: %w", containerID, err)
	}

	return ImageDigest(imageStatus, imageRef), nil
}

// ImageDigest returns the digest imageStatus resolved to for imageRef, or an empty string if there is
// no status yet or the pull behind it has not completed.
//
// Same check GetImageDigest makes, for callers that already hold the status.
func ImageDigest(imageStatus *ContainerImageStatus, imageRef string) string {
	if imageStatus == nil ||
		imageStatus.TypedSpec().Phase != ContainerImagePhaseReady ||
		imageStatus.TypedSpec().Image != imageRef {
		return ""
	}

	return imageStatus.TypedSpec().Digest
}

// DeriveReportedError picks the error to report, preferring the running execution's over the image's,
// and returns it with the execution's last log.
func DeriveReportedError(
	containerInstanceStatus *ContainerInstanceStatus,
	containerImageStatus *ContainerImageStatus,
) (errText, lastLog string) {
	if containerInstanceStatus != nil && containerInstanceStatus.TypedSpec().Error != "" {
		return containerInstanceStatus.TypedSpec().Error, containerInstanceStatus.TypedSpec().ErrorLastLog
	}

	if containerImageStatus != nil && containerImageStatus.TypedSpec().Error != "" {
		return containerImageStatus.TypedSpec().Error, ""
	}

	return "", ""
}

// LatestInstanceStatus returns the newest instance status of containerID, or nil if there is none.
func LatestInstanceStatus(
	ctx context.Context,
	reader controller.Reader,
	containerID string,
) (*ContainerInstanceStatus, error) {
	containerInstanceStatuses, err := safe.ReaderListAll[*ContainerInstanceStatus](ctx, reader,
		state.WithLabelQuery(resource.LabelEqual(ContainerSpecIdLabel, containerID)),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to list instance statuses %q: %w", containerID, err)
	}

	var latestStatus *ContainerInstanceStatus

	for containerInstanceStatus := range containerInstanceStatuses.All() {
		if latestStatus == nil || containerInstanceStatus.TypedSpec().Generation > latestStatus.TypedSpec().Generation {
			latestStatus = containerInstanceStatus
		}
	}

	return latestStatus, nil
}

// CurrentInstanceSpec returns the spec of containerID's current instance, or nil if there is none.
func CurrentInstanceSpec(
	ctx context.Context,
	reader controller.Reader,
	containerID string,
	containerInstanceStatus *ContainerInstanceStatus,
) (*ContainerInstanceSpec, error) {
	if containerInstanceStatus == nil {
		return nil, nil
	}

	instanceSpecID := InstanceID(containerID, containerInstanceStatus.TypedSpec().Generation)

	containerInstanceSpec, err := safe.ReaderGetByID[*ContainerInstanceSpec](ctx, reader, instanceSpecID)
	if err != nil {
		if state.IsNotFoundError(err) {
			return nil, nil
		}

		return nil, fmt.Errorf("failed to get instance spec %q: %w", instanceSpecID, err)
	}

	return containerInstanceSpec, nil
}

// Uint32PtrEqual compares two uint32 pointers, treating nil as equal only to nil.
func Uint32PtrEqual(a, b *uint32) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

// ResolvedMountsEqual compares two resolved mount lists field by field, as they carry slices.
func ResolvedMountsEqual(a, b []ResolvedMountSpec) bool {
	return slices.EqualFunc(a, b, func(x, y ResolvedMountSpec) bool {
		return x.Kind == y.Kind &&
			x.Source == y.Source &&
			x.Destination == y.Destination &&
			x.Size == y.Size &&
			x.VolumeID == y.VolumeID &&
			x.VolumeName == y.VolumeName &&
			slices.Equal(x.Options, y.Options)
	})
}

// ResolvedEqual reports whether the instance runs with the mounts and devices of resolved.
func (instanceSpec ContainerInstanceSpecSpec) ResolvedEqual(resolved ContainerMountStatusSpec) bool {
	return ResolvedMountsEqual(resolved.Mounts, instanceSpec.Mounts) &&
		ResolvedDevicesEqual(resolved.Devices, instanceSpec.Devices)
}

// ResolvedDevicesEqual compares two resolved device lists.
func ResolvedDevicesEqual(a, b []ResolvedDeviceSpec) bool {
	return slices.Equal(a, b)
}
