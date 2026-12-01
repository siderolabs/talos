// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hypervisord_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math/rand/v2"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cosi-project/runtime/pkg/state"
	libvirt "github.com/digitalocean/go-libvirt"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/siderolabs/talos/internal/app/hypervisord"
	"github.com/siderolabs/talos/internal/pkg/graphics/png/pngscale"
	"github.com/siderolabs/talos/internal/pkg/graphics/png/pngstream"
	"github.com/siderolabs/talos/internal/pkg/libvirt/domain"
	"github.com/siderolabs/talos/internal/pkg/pngscale"
	"github.com/siderolabs/talos/internal/pkg/pngscale/pngstream"
	"github.com/siderolabs/talos/pkg/machinery/api/common"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
	talosclient "github.com/siderolabs/talos/pkg/machinery/client"
	"github.com/siderolabs/talos/pkg/machinery/resources/hypervisor"
)

// screenshot reads a whole Screenshot stream, returning what was received before any error.
func screenshot(t *testing.T, c machine.HypervisorServiceClient, name string) ([]byte, error) {
	t.Helper()

	return screenshotRequest(t, c, &machine.VirtualMachineScreenshotRequest{Name: name})
}

// screenshotRequest is screenshot with a full request.
func screenshotRequest(t *testing.T, c machine.HypervisorServiceClient, req *machine.VirtualMachineScreenshotRequest) ([]byte, error) {
	t.Helper()

	stream, err := c.Screenshot(t.Context(), req)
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

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()

	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))

	return buf.Bytes()
}

// tooLargePNG is the header of an RGB image too large to scale: Shrink rejects it before reading further.
func tooLargePNG(width, height int) []byte {
	return pngstream.AppendHeader(nil, pngstream.Header{Width: width, Height: height, BitDepth: 8, ColorType: pngstream.ColorRGB})
}

const nativeWidth, nativeHeight = 1280, 720

// nativePNG is a grayscale screenshot at the native size the tests capture.
func nativePNG(t *testing.T) []byte {
	t.Helper()

	return encodePNG(t, image.NewGray(image.Rect(0, 0, nativeWidth, nativeHeight)))
}

func TestScreenshotScaled(t *testing.T) {
	st := setup(t)
	createScreenshotVM(t, st)

	native := nativePNG(t)

	c := client(t, st, nil, hypervisord.WithScreenshotConnector(func(_ context.Context, _ domain.Domain, w io.Writer) error {
		_, err := w.Write(native)

		return err
	}))

	for _, tt := range []struct {
		name                string
		maxWidth, maxHeight uint32
		width, height       int
	}{
		{"width bound", 640, 0, 640, 360},
		{"height bound", 0, 180, 320, 180},
		{"box", 400, 400, 400, 225},
		{"never enlarged", 4000, 4000, nativeWidth, nativeHeight},
		{"exact fit", nativeWidth, nativeHeight, nativeWidth, nativeHeight},
	} {
		t.Run(tt.name, func(t *testing.T) {
			received, err := screenshotRequest(t, c, &machine.VirtualMachineScreenshotRequest{
				Name:      "vm1",
				MaxWidth:  tt.maxWidth,
				MaxHeight: tt.maxHeight,
			})
			require.NoError(t, err)

			if tt.width == nativeWidth && tt.height == nativeHeight {
				require.Equal(t, native, received, "an image which fits must be sent as captured")
			}

			config, err := png.DecodeConfig(bytes.NewReader(received))
			require.NoError(t, err)
			require.Equal(t, tt.width, config.Width)
			require.Equal(t, tt.height, config.Height)
		})
	}
}

// A scaled screenshot is streamed like a native one: an error may follow part of it.
func TestScreenshotScaledErrors(t *testing.T) {
	native := nativePNG(t)

	for _, tt := range []struct {
		name  string
		image []byte
		err   error
		code  codes.Code
		empty bool // the error comes before any data
	}{
		{"capture before header", []byte("\x89PNG\r\n\x1a\npartial"), libvirt.ErrInterrupted, codes.Unavailable, true},
		{"capture after header", native[:len(native)/2], libvirt.ErrInterrupted, codes.Unavailable, false},
		{"too large", nil, domain.ErrScreenshotTooLarge, codes.ResourceExhausted, true},
		{"malformed", []byte("\x89PNG\r\n\x1a\nmalformed"), nil, codes.Internal, true},
		{"truncated", native[:len(native)/2], nil, codes.Internal, false},
		{"unsupported", encodePNG(t, image.NewGray16(image.Rect(0, 0, nativeWidth, nativeHeight))), nil, codes.FailedPrecondition, true},
		{"too wide", tooLargePNG(pngscale.MaxWidth+1, 100), nil, codes.ResourceExhausted, true},
		{"too tall", tooLargePNG(200, pngscale.MaxHeight+1), nil, codes.ResourceExhausted, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			st := setup(t)
			createScreenshotVM(t, st)

			c := client(t, st, nil, hypervisord.WithScreenshotConnector(func(_ context.Context, _ domain.Domain, w io.Writer) error {
				if _, err := w.Write(tt.image); err != nil {
					return err
				}

				return tt.err
			}))

			received, err := screenshotRequest(t, c, &machine.VirtualMachineScreenshotRequest{Name: "vm1", MaxWidth: 100})
			require.Equal(t, tt.code, status.Code(err), "%v", err)

			if tt.empty {
				require.Empty(t, received)
			}
		})
	}
}

// TestScreenshotScaledStopsCapture checks that a capture is ended when its image cannot be scaled.
func TestScreenshotScaledStopsCapture(t *testing.T) {
	st := setup(t)
	createScreenshotVM(t, st)

	data := encodePNG(t, image.NewGray16(image.Rect(0, 0, nativeWidth, nativeHeight)))
	captureErr := make(chan error, 1)

	c := client(t, st, nil, hypervisord.WithScreenshotConnector(func(_ context.Context, _ domain.Domain, w io.Writer) error {
		for {
			if _, err := w.Write(data); err != nil {
				captureErr <- err

				return err
			}
		}
	}))

	_, err := screenshotRequest(t, c, &machine.VirtualMachineScreenshotRequest{Name: "vm1", MaxWidth: 100})
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)

	// The request ends only once the capture has.
	select {
	case err = <-captureErr:
		require.Error(t, err)
	default:
		t.Fatal("the capture is still running")
	}
}

// TestScreenshotScaledConcurrent checks that a slow capture does not delay other scaled screenshots.
func TestScreenshotScaledConcurrent(t *testing.T) {
	st := setup(t)
	createScreenshotVM(t, st)

	native := nativePNG(t)
	slow, release := make(chan struct{}), make(chan struct{})

	var calls atomic.Int32

	c := client(t, st, nil, hypervisord.WithScreenshotConnector(func(ctx context.Context, _ domain.Domain, w io.Writer) error {
		if calls.Add(1) == 1 {
			close(slow)

			select {
			case <-release:
			case <-ctx.Done():
				return ctx.Err()
			}
		}

		_, err := w.Write(native)

		return err
	}))

	slowDone := make(chan error, 1)

	go func() {
		_, err := screenshotRequest(t, c, &machine.VirtualMachineScreenshotRequest{Name: "vm1", MaxWidth: 100})
		slowDone <- err
	}()

	<-slow

	_, err := screenshotRequest(t, c, &machine.VirtualMachineScreenshotRequest{Name: "vm1", MaxWidth: 100})
	require.NoError(t, err)

	close(release)
	require.NoError(t, <-slowDone)
}

// TestScreenshotScaledCapturePanic checks that a panic in a capture fails the request, and is logged.
func TestScreenshotScaledCapturePanic(t *testing.T) {
	st := setup(t)
	createScreenshotVM(t, st)

	native := nativePNG(t)

	for name, capture := range map[string]func(w io.Writer){
		"before data": func(io.Writer) { panic("boom") },
		"after data": func(w io.Writer) {
			w.Write(native[:len(native)/2]) //nolint:errcheck

			panic("boom")
		},
	} {
		t.Run(name, func(t *testing.T) {
			core, logs := observer.New(zap.ErrorLevel)

			c := clientWithLogger(t, st, zap.New(core), nil,
				hypervisord.WithScreenshotConnector(func(_ context.Context, _ domain.Domain, w io.Writer) error {
					capture(w)

					return nil
				}),
			)

			_, err := screenshotRequest(t, c, &machine.VirtualMachineScreenshotRequest{Name: "vm1", MaxWidth: 100})
			require.Equal(t, codes.Internal, status.Code(err), "%v", err)
			require.ErrorContains(t, err, "boom")

			entries := logs.All()
			require.Len(t, entries, 1)
			require.NotEmpty(t, entries[0].ContextMap()["stack"], "the panic must be logged with its stack")
		})
	}
}

// failingStream is a Screenshot stream whose every Send fails.
type failingStream struct {
	grpc.ServerStreamingServer[common.Data]

	ctx context.Context //nolint:containedctx
}

func (s failingStream) Context() context.Context { return s.ctx }

func (failingStream) Send(*common.Data) error { return errors.New("broken stream") }

// panickingStream is a Screenshot stream whose every Send panics.
type panickingStream struct {
	failingStream
}

func (panickingStream) Send(*common.Data) error { panic("send panicked") }

// TestScreenshotScaledPanic checks that a panic while scaling ends the capture, rather than leaving it blocked.
func TestScreenshotScaledPanic(t *testing.T) {
	st := setup(t)
	createScreenshotVM(t, st)

	// Noise does not compress, so the scaled image fills a chunk, and is sent, while the capture is still writing.
	img := image.NewGray(image.Rect(0, 0, 1024, 1024))
	for i := range img.Pix {
		img.Pix[i] = uint8(rand.Uint32())
	}

	data := encodePNG(t, img)
	captureErr := make(chan error, 1)

	service := hypervisord.NewService(st, zap.NewNop(), nil, hypervisord.WithScreenshotConnector(func(_ context.Context, _ domain.Domain, w io.Writer) error {
		_, err := w.Write(data)
		captureErr <- err

		return err
	}))

	require.Panics(t, func() {
		service.Screenshot(&machine.VirtualMachineScreenshotRequest{Name: "vm1", MaxWidth: 1000}, //nolint:errcheck
			panickingStream{failingStream{ctx: t.Context()}})
	})

	select {
	case err := <-captureErr:
		require.ErrorIs(t, err, io.ErrClosedPipe)
	case <-time.After(10 * time.Second):
		t.Fatal("the capture is still blocked")
	}
}

// A failed send maps to the same status whether or not the screenshot is scaled.
func TestScreenshotSendError(t *testing.T) {
	st := setup(t)
	createScreenshotVM(t, st)

	native := nativePNG(t)

	service := hypervisord.NewService(st, zap.NewNop(), nil, hypervisord.WithScreenshotConnector(func(_ context.Context, _ domain.Domain, w io.Writer) error {
		_, err := w.Write(native)

		return err
	}))

	for _, req := range []*machine.VirtualMachineScreenshotRequest{
		{Name: "vm1"},
		{Name: "vm1", MaxWidth: 640},
	} {
		err := service.Screenshot(req, failingStream{ctx: t.Context()})
		require.Equal(t, codes.Unavailable, status.Code(err), "max width %d: %v", req.GetMaxWidth(), err)
	}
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
