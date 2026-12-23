// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package image

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/containerd/callscreen"
	"github.com/containerd/log"

	"github.com/siderolabs/talos/internal/pkg/containers/image/stallguard"
)

// newScreenedClient builds an HTTP client which enforces the destination policy on every
// request (including redirects), so that a registry or an image can't make Talos send
// requests to internal endpoints, see GHSA-f8w3-6xjc-xvf6.
//
// Without a target only HTTPS to public IPs is allowed. With a target ("scheme://host") the
// address class of that host (and plain HTTP, if that's the scheme) is allowed as well.
//
// In the report-only mode the requests which violate the policy are logged, but not blocked.
//
// The transport should be fully configured, as the policy works on a copy of it.
func newScreenedClient(transport *http.Transport, target string, reportOnly bool) (*http.Client, error) {
	message := "request denied by the destination policy"

	if reportOnly {
		message = "request allowed (destination policy is in report-only mode), would be denied under enforcement"
	}

	opts := []callscreen.Option{
		// the policy never calls transport.DialContext, so this is the dialer in use,
		// same settings as in cleanhttp
		callscreen.WithDialer(&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}),
		callscreen.OnDenial(func(ctx context.Context, denial *callscreen.Denial) {
			log.G(ctx).WithError(denial).Warn(message)
		}),
	}

	if target != "" {
		opts = append(opts, callscreen.WithTarget(target))
	}

	if reportOnly {
		opts = append(opts, callscreen.ReportOnly())
	}

	policy, err := callscreen.New(opts...)
	if err != nil {
		return nil, err
	}

	screened, err := policy.Wrap(transport)
	if err != nil {
		return nil, err
	}

	return &http.Client{
		Transport: stallguard.NewRoundTripper(screened, PullIdleTimeout),
	}, nil
}

// maxTokenResponseSize caps the body of one auth token response.
//
// A registry names any token server in its WWW-Authenticate header, and containerd
// decodes that server's JSON reply without a limit. Real token responses are a few KiB.
const maxTokenResponseSize = 256 * 1024

// newAuthClient derives a client for the auth token requests, which caps the response bodies.
//
// It wraps the transport of the registry client, so the token requests are still subject to
// the destination policy (with the address class recorded for the endpoint) and the stall guard.
func newAuthClient(client *http.Client) *http.Client {
	authClient := *client
	authClient.Transport = maxBytesRoundTripper{next: client.Transport, limit: maxTokenResponseSize}

	return &authClient
}

// maxBytesRoundTripper fails reading a response body past the limit with [http.MaxBytesError].
type maxBytesRoundTripper struct {
	next  http.RoundTripper
	limit int64
}

// RoundTrip implements http.RoundTripper.
func (rt maxBytesRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := rt.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}

	// the ResponseWriter is only used on the server side
	resp.Body = http.MaxBytesReader(nil, resp.Body, rt.limit)

	return resp, nil
}

// failingRoundTripper fails every request with a fixed error.
type failingRoundTripper struct {
	err error
}

// RoundTrip implements http.RoundTripper.
func (rt failingRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		req.Body.Close() //nolint:errcheck
	}

	return nil, rt.err
}

// newDescriptorURLClient builds a client for the layer URLs embedded in the image manifest.
//
// These URLs come from untrusted image content, so only HTTPS to public IPs is allowed
// (unless the policy is in the report-only mode).
//
// If the client can't be built, it fails closed: containerd uses http.DefaultClient if there is no client.
func newDescriptorURLClient(reportOnly bool) *http.Client {
	client, err := newScreenedClient(newTransport(), "", reportOnly)
	if err != nil {
		return &http.Client{Transport: failingRoundTripper{err: err}}
	}

	return client
}
