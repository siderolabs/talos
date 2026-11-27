// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hypervisord

import (
	"bytes"
	"context"
	"errors"
	"io"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/siderolabs/talos/internal/pkg/libvirt/domain"
	"github.com/siderolabs/talos/pkg/machinery/api/common"
	"github.com/siderolabs/talos/pkg/machinery/api/machine"
)

// WithScreenshotConnector enables screenshots. The connector must verify live ownership,
// UUID and running state, honor ctx, and write the PNG image to w.
func WithScreenshotConnector(capture func(ctx context.Context, d domain.Domain, w io.Writer) error) ServiceOption {
	return func(s *Service) { s.screenshot = capture }
}

// Screenshot implements machine.HypervisorServiceServer.
//
// Only virtual machines with VNC enabled have a video device to capture. The image is always PNG,
// streamed while it is captured; an error after the first chunk ends the stream with that error.
func (s *Service) Screenshot(req *machine.VirtualMachineScreenshotRequest, srv grpc.ServerStreamingServer[common.Data]) error {
	if s.screenshot == nil {
		return status.Error(codes.Unimplemented, "screenshot connector is not configured")
	}

	if req.GetName() == "" {
		return status.Error(codes.InvalidArgument, "virtual machine name is required")
	}

	ctx := srv.Context()

	identity, err := s.attachmentIdentity(ctx, req.GetName(), true)
	if err != nil {
		return err
	}

	if err = s.screenshot(ctx, identity, &chunkSender{srv: srv}); err != nil {
		switch {
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			return status.FromContextError(err).Err()
		case errors.Is(err, domain.ErrScreenshotTooLarge):
			return status.Error(codes.ResourceExhausted, err.Error())
		default:
			return domainError(err, "take virtual machine screenshot")
		}
	}

	return nil
}

// chunkSender sends each write as one common.Data message. libvirt writes stream
// packets of at most 256 KiB, well within the gRPC message size limit.
type chunkSender struct {
	srv grpc.ServerStreamingServer[common.Data]
}

// Write implements io.Writer. p is copied: a sent message may still be read
// later by stats handlers, and an io.Writer must not retain p.
func (c *chunkSender) Write(p []byte) (int, error) {
	if err := c.srv.Send(&common.Data{Bytes: bytes.Clone(p)}); err != nil {
		return 0, err
	}

	return len(p), nil
}
