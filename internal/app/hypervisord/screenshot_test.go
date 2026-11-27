// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hypervisord_test

import (
	"context"
	"fmt"
	"io"
	"testing"

	"github.com/cosi-project/runtime/pkg/state"
	libvirt "github.com/digitalocean/go-libvirt"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/siderolabs/talos/internal/app/hypervisord"
	"github.com/siderolabs/talos/internal/pkg/libvirt/domain"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
)

// screenshot reads a whole Screenshot stream, returning what was received before any error.
func screenshot(t *testing.T, c machine.HypervisorServiceClient, name string) ([]byte, error) {
	t.Helper()

	stream, err := c.Screenshot(t.Context(), &machine.VirtualMachineScreenshotRequest{Name: name})
	require.NoError(t, err)

	r, err := talosclient.ReadStream(stream)
	require.NoError(t, err)

	defer r.Close() //nolint:errcheck

	return io.ReadAll(r)
}

func createScreenshotVM(t *testing.T, st state.State) {
	t.Helper()

	vm := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "vm1")
	vm.TypedSpec().PowerState = "running"
	vm.TypedSpec().Console.VNC = true
	require.NoError(t, st.Create(t.Context(), vm))
}

func TestScreenshot(t *testing.T) {
	st := setup(t)
	createScreenshotVM(t, st)

	image := []byte("\x89PNG\r\n\x1a\nimage")

	var got domain.Domain

	c := client(t, st, nil, hypervisord.WithScreenshotConnector(func(_ context.Context, d domain.Domain, w io.Writer) error {
		got = d

		_, err := w.Write(image)

		return err
	}))

	received, err := screenshot(t, c, "vm1")
	require.NoError(t, err)
	require.Equal(t, image, received)
	require.Equal(t, "vm1", got.Name)
	require.NotZero(t, got.UUID)
}

// An error after some data was sent still ends the stream with that error.
func TestScreenshotErrorAfterData(t *testing.T) {
	st := setup(t)
	createScreenshotVM(t, st)

	c := client(t, st, nil, hypervisord.WithScreenshotConnector(func(_ context.Context, _ domain.Domain, w io.Writer) error {
		if _, err := w.Write([]byte("\x89PNG\r\n\x1a\npartial")); err != nil {
			return err
		}

		return libvirt.ErrInterrupted
	}))

	received, err := screenshot(t, c, "vm1")
	require.Equal(t, codes.Unavailable, status.Code(err), "%v", err)
	require.Equal(t, []byte("\x89PNG\r\n\x1a\npartial"), received)
}

func TestScreenshotPreconditions(t *testing.T) {
	for _, tt := range []struct {
		name, vmName, power        string
		exists, enabled, connector bool
		code                       codes.Code
	}{
		{"unconfigured", "vm1", "running", true, true, false, codes.Unimplemented},
		{"empty name", "", "running", true, true, true, codes.InvalidArgument},
		{"missing", "vm1", "running", false, true, true, codes.NotFound},
		{"VNC disabled", "vm1", "running", true, false, true, codes.FailedPrecondition},
		{"stopped", "vm1", "stopped", true, true, true, codes.FailedPrecondition},
		{"suspended", "vm1", "suspended", true, true, true, codes.FailedPrecondition},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := setup(t)

			if tt.exists {
				vm := hypervisor.NewVirtualMachineSpec(hypervisor.NamespaceName, "vm1")
				vm.TypedSpec().PowerState = tt.power
				vm.TypedSpec().Console.VNC = tt.enabled
				vm.TypedSpec().Console.Serial = true
				require.NoError(t, st.Create(t.Context(), vm))
			}

			var options []hypervisord.ServiceOption
			if tt.connector {
				options = append(options, hypervisord.WithScreenshotConnector(func(context.Context, domain.Domain, io.Writer) error {
					t.Error("unexpected connector call")

					return nil
				}))
			}

			_, err := screenshot(t, client(t, st, nil, options...), tt.vmName)
			require.Equal(t, tt.code, status.Code(err))
		})
	}
}

func TestScreenshotConnectorErrors(t *testing.T) {
	for _, tt := range []struct {
		name string
		err  error
		code codes.Code
	}{
		{"too large", fmt.Errorf("capture: %w", domain.ErrScreenshotTooLarge), codes.ResourceExhausted},
		{"canceled", context.Canceled, codes.Canceled},
		{"caller deadline", context.DeadlineExceeded, codes.DeadlineExceeded},
		{"internal timeout", domain.ErrScreenshotTimeout, codes.Unavailable},
		{"no domain", libvirt.Error{Code: uint32(libvirt.ErrNoDomain)}, codes.NotFound},
		// The spec says running, but the live domain stopped before the capture.
		{"domain not running", libvirt.Error{Code: uint32(libvirt.ErrOperationInvalid), Message: "domain is not running"}, codes.FailedPrecondition},
		{"transport", libvirt.ErrInterrupted, codes.Unavailable},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := setup(t)
			createScreenshotVM(t, st)

			c := client(t, st, nil, hypervisord.WithScreenshotConnector(func(context.Context, domain.Domain, io.Writer) error {
				return tt.err
			}))

			_, err := screenshot(t, c, "vm1")
			require.Equal(t, tt.code, status.Code(err), "%v", err)
		})
	}
}
