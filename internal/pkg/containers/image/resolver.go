// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package image

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/containerd/containerd/v2/core/remotes"
	"github.com/containerd/containerd/v2/core/remotes/docker"
	"github.com/hashicorp/go-cleanhttp"
	"github.com/siderolabs/gen/xslices"

	"github.com/siderolabs/talos/pkg/httpdefaults"
	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/redactable"
	"github.com/siderolabs/talos/pkg/machinery/resources/cri"
)

// NewResolver builds registry resolver based on Talos configuration.
func NewResolver(reg cri.Registries) remotes.Resolver {
	return docker.NewResolver(docker.ResolverOptions{
		Hosts:               RegistryHosts(reg),
		DescriptorURLClient: newDescriptorURLClient(reg.DestinationPolicyReportOnly()),
	})
}

// RegistryHosts returns host configuration per registry.
//
// The clients enforce the destination policy: a registry endpoint can only send Talos (via redirects,
// token realms, etc.) to public IPs, or to IPs of the same class as its own, and never from HTTPS to HTTP.
// If the policy is in the report-only mode, violations are logged and allowed.
//
// The returned function remembers the address class of each endpoint, so it should be used for a single
// image pull, and not shared across pulls.
//
//nolint:gocyclo
func RegistryHosts(reg cri.Registries) docker.RegistryHosts {
	var (
		clientsMu sync.Mutex
		clients   = map[string]*http.Client{}
	)

	// containerd asks for the hosts several times during a pull, reuse the clients
	// to keep the address class recorded for the endpoint
	getClient := func(u *url.URL) (*http.Client, error) {
		clientsMu.Lock()
		defer clientsMu.Unlock()

		target := u.Scheme + "://" + u.Host

		if client, ok := clients[target]; ok {
			return client, nil
		}

		transport := newTransport()

		if registryTLSConfig := reg.TLSs()[u.Host]; registryTLSConfig != nil {
			var err error

			transport.TLSClientConfig, err = registryTLSConfig.GetTLSConfig()
			if err != nil {
				return nil, fmt.Errorf("error preparing TLS config for %q: %w", u.Host, err)
			}

			// set up refreshing Root CAs if none were provided
			if transport.TLSClientConfig.RootCAs == nil {
				transport.TLSClientConfig.RootCAs = httpdefaults.RootCAs()
			}
		}

		client, err := newScreenedClient(transport, target, reg.DestinationPolicyReportOnly())
		if err != nil {
			// e.g. unsupported URL scheme: fail the requests to this endpoint, but let the other endpoints work
			client = &http.Client{Transport: failingRoundTripper{err: err}}
		}

		clients[target] = client

		return client, nil
	}

	return func(host string) ([]docker.RegistryHost, error) {
		var registries []docker.RegistryHost

		endpoints, err := RegistryEndpoints(reg, host)
		if err != nil {
			return nil, err
		}

		for _, endpoint := range endpoints {
			u, err := url.Parse(endpoint.Endpoint)
			if err != nil {
				return nil, fmt.Errorf("error parsing endpoint for host %q: %w", host, redactable.RedactURLError(err))
			}

			registryAuthConfig := reg.Auths()[u.Host]

			if u.Scheme != "https" && reg.TLSs()[u.Host] != nil {
				return nil, fmt.Errorf("TLS config specified for non-HTTPS registry: %q", u.Host)
			}

			client, err := getClient(u)
			if err != nil {
				return nil, err
			}

			if u.Path == "" {
				if !endpoint.OverridePath {
					u.Path = "/v2"
				}
			} else {
				u.Path = path.Clean(u.Path)

				if !strings.HasSuffix(u.Path, "/v2") && !endpoint.OverridePath {
					u.Path += "/v2"
				}
			}

			uu := u

			registries = append(registries, docker.RegistryHost{
				Client: client,
				Authorizer: docker.NewDockerAuthorizer(
					docker.WithAuthClient(newAuthClient(client)),
					docker.WithAuthCreds(func(host string) (string, string, error) {
						if registryAuthConfig == nil {
							return "", "", nil
						}

						return PrepareAuth(registryAuthConfig, uu.Host, host)
					}),
				),
				Host:         uu.Host,
				Scheme:       uu.Scheme,
				Path:         uu.Path,
				Capabilities: docker.HostCapabilityResolve | docker.HostCapabilityPull | docker.HostCapabilityReferrers,
			})
		}

		return registries, nil
	}
}

// EndpointEntry represents a registry endpoint.
type EndpointEntry struct {
	Endpoint     string
	OverridePath bool
}

// RegistryEndpointEntriesFromConfig returns registry endpoints per host.
func RegistryEndpointEntriesFromConfig(host string, reg config.RegistryMirrorConfig) ([]EndpointEntry, error) {
	entries := xslices.Map(reg.Endpoints(), func(endpoint config.RegistryEndpointConfig) EndpointEntry {
		return EndpointEntry{Endpoint: endpoint.Endpoint(), OverridePath: endpoint.OverridePath()}
	})

	if reg.SkipFallback() {
		return entries, nil
	}

	defaultHost, err := docker.DefaultHost(host)
	if err != nil {
		return nil, fmt.Errorf("error getting default host for %q: %w", host, err)
	}

	entries = append(entries, EndpointEntry{Endpoint: "https://" + defaultHost, OverridePath: false})

	return entries, nil
}

// RegistryEndpoints returns registry endpoints per host using reg.
func RegistryEndpoints(reg cri.Registries, host string) (endpoints []EndpointEntry, err error) {
	// direct hit by host
	if hostConfig, ok := reg.Mirrors()[host]; ok {
		return RegistryEndpointEntriesFromConfig(host, hostConfig)
	}

	// '*'
	if catchAllConfig, ok := reg.Mirrors()["*"]; ok {
		return RegistryEndpointEntriesFromConfig(host, catchAllConfig)
	}

	// still no endpoints, use default
	defaultHost, err := docker.DefaultHost(host)
	if err != nil {
		return nil, fmt.Errorf("error getting default host for %q: %w", host, err)
	}

	return []EndpointEntry{
		{
			Endpoint:     "https://" + defaultHost,
			OverridePath: false,
		},
	}, nil
}

// PrepareAuth returns authentication info in the format expected by containerd.
func PrepareAuth(auth config.RegistryAuthConfig, host, expectedHost string) (string, string, error) {
	if auth == nil {
		return "", "", nil
	}

	if expectedHost != host {
		// don't pass auth to unknown hosts
		return "", "", nil
	}

	if auth.Username() != "" {
		return auth.Username(), auth.Password(), nil
	}

	if auth.IdentityToken() != "" {
		return "", auth.IdentityToken(), nil
	}

	if auth.Auth() != "" {
		decLen := base64.StdEncoding.DecodedLen(len(auth.Auth()))
		decoded := make([]byte, decLen)

		_, err := base64.StdEncoding.Decode(decoded, []byte(auth.Auth()))
		if err != nil {
			return "", "", fmt.Errorf("error parsing auth for %q: %w", host, err)
		}

		fields := strings.SplitN(string(decoded), ":", 2)
		if len(fields) != 2 {
			// don't include the decoded value: it holds the credentials
			return "", "", fmt.Errorf("invalid decoded auth for %q: expected \"username:password\" format", host)
		}

		user, password := fields[0], fields[1]

		return user, strings.Trim(password, "\x00"), nil
	}

	return "", "", fmt.Errorf("invalid auth config for %q", host)
}

// PullIdleTimeout is the maximum time a pull request is allowed to make no progress
// (wait for the response headers, or read no bytes of the body) before it is considered
// stalled and aborted.
//
// This guards against connections which are silently black-holed (e.g. after a
// network reconfiguration) and would otherwise hang until the global pull
// timeout. It does not penalize slow-but-progressing pulls, as the timeout is
// reset on every successful read.
const PullIdleTimeout = 90 * time.Second

// newTransport creates HTTP transport with default settings.
//
// Response header size is capped by httpdefaults.PatchTransport, see httpdefaults.MaxResponseHeaderBytes.
func newTransport() *http.Transport {
	transport := httpdefaults.PatchTransport(cleanhttp.DefaultTransport())

	// Pull blobs over HTTP/1.1, as containerd CRI does.
	//
	// containerd's fetcher resumes an interrupted blob download with a Range request
	// only when the read fails with io.ErrUnexpectedEOF, which is what HTTP/1.1 reports
	// when the server closes the connection mid-body (e.g. when a time-limited signed
	// blob URL expires). Over HTTP/2 the same cut arrives as RST_STREAM and surfaces as
	// an http2.StreamError, which is not resumable, so the whole layer pull fails.
	// Registry pulls are large sequential downloads, so HTTP/2 multiplexing buys nothing.
	transport.ForceAttemptHTTP2 = false

	// the stall guard only covers the response body
	transport.ResponseHeaderTimeout = PullIdleTimeout

	return transport
}
