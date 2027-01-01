// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cri

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/cosi-project/runtime/pkg/controller"
	"github.com/cosi-project/runtime/pkg/resource"
	"github.com/cosi-project/runtime/pkg/safe"
	"github.com/cosi-project/runtime/pkg/state"
	"github.com/siderolabs/gen/optional"
	"go.uber.org/zap"

	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/resources/block"
	"github.com/siderolabs/talos/pkg/machinery/resources/cri"
	"github.com/siderolabs/talos/pkg/machinery/resources/k8s"
)

// SeccompProfileFileController manages the Seccomp Profiles on the host.
//
// The profiles are written into a kubelet volume, so the controller is active only when the kubelet is enabled.
// Talos containers embed the profile content and don't need the files.
type SeccompProfileFileController struct {
	SeccompProfilesDirectory string
}

// Name implements controller.StatsController interface.
func (ctrl *SeccompProfileFileController) Name() string {
	return "cri.SeccompProfileFileController"
}

// Inputs implements controller.StatsController interface.
func (ctrl *SeccompProfileFileController) Inputs() []controller.Input {
	return []controller.Input{
		{
			Namespace: k8s.NamespaceName,
			Type:      k8s.KubeletSpecType,
			ID:        optional.Some(k8s.KubeletID),
			Kind:      controller.InputWeak,
		},
		{
			Namespace: block.NamespaceName,
			Type:      block.VolumeMountStatusType,
			ID:        optional.Some(ctrl.volumeMountRequestID(constants.SeccompProfilesDirectory)),
			Kind:      controller.InputStrong,
		},
		{
			Namespace: cri.NamespaceName,
			Type:      cri.SeccompProfileType,
			Kind:      controller.InputWeak,
		},
	}
}

// Outputs implements controller.StatsController interface.
func (ctrl *SeccompProfileFileController) Outputs() []controller.Output {
	return []controller.Output{
		{
			Type: block.VolumeMountRequestType,
			Kind: controller.OutputShared,
		},
	}
}

// volumeMountRequestID returns the ID of the volume mount request (and the matching volume mount status) for the volume.
func (ctrl *SeccompProfileFileController) volumeMountRequestID(volumeID string) resource.ID {
	return ctrl.Name() + "-" + volumeID
}

// Run implements controller.StatsController interface.
//
//nolint:gocyclo,cyclop
func (ctrl *SeccompProfileFileController) Run(ctx context.Context, r controller.Runtime, _ *zap.Logger) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-r.EventCh():
		}

		// the kubelet is enabled once its spec exists, see KubeletServiceController
		if _, err := safe.ReaderGetByID[*k8s.KubeletSpec](ctx, r, k8s.KubeletID); err != nil {
			if state.IsNotFoundError(err) {
				continue
			}

			return fmt.Errorf("error getting kubelet spec: %w", err)
		}

		// the mount controller doesn't mount parents on its own, so request the whole chain
		for _, volumeID := range []string{
			"/var/lib",
			constants.KubeletDataVolumeID,
			"/var/lib/kubelet/seccomp",
			constants.SeccompProfilesDirectory,
		} {
			if err := safe.WriterModify(
				ctx, r,
				block.NewVolumeMountRequest(block.NamespaceName, ctrl.volumeMountRequestID(volumeID)),
				func(v *block.VolumeMountRequest) error {
					v.TypedSpec().Requester = ctrl.Name()
					v.TypedSpec().VolumeID = volumeID

					return nil
				},
			); err != nil {
				return fmt.Errorf("error creating volume mount request for %q: %w", volumeID, err)
			}
		}

		mountStatus, err := safe.ReaderGetByID[*block.VolumeMountStatus](ctx, r, ctrl.volumeMountRequestID(constants.SeccompProfilesDirectory))
		if err != nil {
			if state.IsNotFoundError(err) {
				continue
			}

			return fmt.Errorf("error getting seccomp profiles volume mount status: %w", err)
		}

		// the finalizer keeps the directory mounted while profiles are written
		if mountStatus.Metadata().Phase() == resource.PhaseTearingDown {
			if err = r.RemoveFinalizer(ctx, mountStatus.Metadata(), ctrl.Name()); err != nil {
				return fmt.Errorf("error removing finalizer from seccomp profiles volume mount status: %w", err)
			}

			continue
		}

		if !mountStatus.Metadata().Finalizers().Has(ctrl.Name()) {
			if err = r.AddFinalizer(ctx, mountStatus.Metadata(), ctrl.Name()); err != nil {
				return fmt.Errorf("error adding finalizer to seccomp profiles volume mount status: %w", err)
			}
		}

		list, err := safe.ReaderListAll[*cri.SeccompProfile](ctx, r)
		if err != nil {
			return fmt.Errorf("error listing seccomp profiles: %w", err)
		}

		touchedIDs := make(map[string]struct{}, list.Len())

		for profile := range list.All() {
			profileName := profile.TypedSpec().Name
			profilePath := filepath.Join(ctrl.SeccompProfilesDirectory, profileName)

			profileContent, err := json.Marshal(profile.TypedSpec().Value)
			if err != nil {
				return fmt.Errorf("error marshaling seccomp profile: %w", err)
			}

			existingProfileContent, err := os.ReadFile(profilePath)
			if err != nil {
				if !errors.Is(err, os.ErrNotExist) {
					return fmt.Errorf("error reading existing seccomp profile at %s: %w", profilePath, err)
				}

				if err := writeSeccompFile(profilePath, profileContent); err != nil {
					return err
				}
			} else {
				if val := bytes.Compare(existingProfileContent, profileContent); val != 0 {
					if err := writeSeccompFile(profilePath, profileContent); err != nil {
						return err
					}
				}
			}

			touchedIDs[profileName] = struct{}{}
		}

		// cleanup
		root, err := os.OpenRoot(ctrl.SeccompProfilesDirectory)
		if err != nil {
			return fmt.Errorf("error opening seccomp profiles directory %q: %w", ctrl.SeccompProfilesDirectory, err)
		}

		walkErr := fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			// ignore current folder
			if path != "." {
				if _, ok := touchedIDs[path]; !ok {
					if err := root.RemoveAll(path); err != nil {
						return err
					}

					// nothing left to descend into
					if d.IsDir() {
						return fs.SkipDir
					}
				}
			}

			return nil
		})

		closeErr := root.Close()

		if walkErr != nil {
			return walkErr
		}

		if closeErr != nil {
			return fmt.Errorf("error closing seccomp profiles directory root: %w", closeErr)
		}

		r.ResetRestartBackoff()
	}
}

func writeSeccompFile(path string, content []byte) error {
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return fmt.Errorf("error writing seccomp profile at %s: %w", path, err)
	}

	return nil
}
