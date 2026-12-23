// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package stallguard provides an http.RoundTripper wrapper which aborts response
// body reads that make no progress for a configurable idle timeout.
package stallguard

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

// RoundTripper wraps an http.RoundTripper and aborts response body reads which
// make no progress for the idle timeout.
//
// The timeout is armed before every body Read and disarmed once it returns, so it
// trips only when no bytes flow at all for the full window. Slow-but-progressing
// downloads and slow consumers are not penalized.
//
// This guards against connections which are silently black-holed (e.g. after a
// network reconfiguration) and would otherwise hang indefinitely.
//
// Only the body is guarded: use http.Transport.ResponseHeaderTimeout to limit the
// wait for the response headers.
type RoundTripper struct {
	next        http.RoundTripper
	idleTimeout time.Duration
}

// NewRoundTripper wraps next so that response body reads which make no progress
// for idleTimeout fail with a timeout error.
func NewRoundTripper(next http.RoundTripper, idleTimeout time.Duration) *RoundTripper {
	return &RoundTripper{
		next:        next,
		idleTimeout: idleTimeout,
	}
}

// RoundTrip implements http.RoundTripper.
func (rt *RoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	// canceling the request context is what unblocks a body read in progress
	ctx, cancel := context.WithCancel(req.Context())

	resp, err := rt.next.RoundTrip(req.WithContext(ctx))
	if err != nil {
		cancel()

		return nil, err
	}

	resp.Request = req
	resp.Body = &body{
		ReadCloser:  resp.Body,
		idleTimeout: rt.idleTimeout,
		cancel:      cancel,
	}

	return resp, nil
}

type body struct {
	io.ReadCloser

	idleTimeout time.Duration
	cancel      context.CancelFunc
	stalled     atomic.Bool
}

// Read implements io.Reader.
func (b *body) Read(p []byte) (int, error) {
	timer := time.AfterFunc(b.idleTimeout, func() {
		b.stalled.Store(true)
		b.cancel()
	})
	defer timer.Stop()

	n, err := b.ReadCloser.Read(p)
	if err != nil && err != io.EOF && b.stalled.Load() { //nolint:errorlint // io.Reader returns bare io.EOF
		// report the stall as a timeout instead of context.Canceled, which would look as if the caller gave up
		err = fmt.Errorf("no data received for %s: %w", b.idleTimeout, os.ErrDeadlineExceeded)
	}

	return n, err
}

// Close implements io.Closer.
func (b *body) Close() error {
	defer b.cancel()

	return b.ReadCloser.Close()
}
