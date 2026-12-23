// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package image_test

import (
	"bytes"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/containerd/callscreen"
	"github.com/containerd/log"
	"github.com/distribution/reference"
	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/containers/image"
	"github.com/siderolabs/talos/pkg/machinery/resources/cri"
)

const testManifest = `{"schemaVersion":2}`

// serveManifest is a minimal registry which knows about a single manifest.
func serveManifest(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", ocispec.MediaTypeImageManifest)
	w.Header().Set("Docker-Content-Digest", digest.FromString(testManifest).String())
	io.WriteString(w, testManifest) //nolint:errcheck
}

// newCountingServer starts a server which counts the requests it receives.
func newCountingServer(t *testing.T, start func(http.Handler) *httptest.Server, handler http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var hits atomic.Int32

	srv := start(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		handler(w, r)
	}))
	t.Cleanup(srv.Close)

	return srv, &hits
}

// trustServer returns the config which trusts the certificate of the TLS test server.
func trustServer(srv *httptest.Server) map[string]*cri.RegistryTLSConfig {
	return map[string]*cri.RegistryTLSConfig{
		srv.Listener.Addr().String(): {
			TLSCA: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}),
		},
	}
}

func mirrorConfig(endpoints ...string) *mockConfig {
	mirror := &cri.RegistryMirrorConfig{MirrorSkipFallback: true}

	for _, endpoint := range endpoints {
		mirror.MirrorEndpoints = append(mirror.MirrorEndpoints, cri.RegistryEndpointConfig{EndpointEndpoint: endpoint})
	}

	return &mockConfig{
		mirrors: map[string]*cri.RegistryMirrorConfig{"example.com": mirror},
	}
}

// The registry is on loopback in the tests below, so loopback is allowed, while other internal addresses are not.
func TestDestinationPolicyAddressClass(t *testing.T) {
	t.Parallel()

	const (
		metadataURL = "http://169.254.169.254/latest/meta-data"
		privateURL  = "http://10.0.0.1/secret"
	)

	for _, tt := range []struct {
		name    string
		handler http.HandlerFunc
	}{
		{
			name: "redirect to metadata",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, metadataURL, http.StatusTemporaryRedirect)
			},
		},
		{
			name: "redirect to private",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, privateURL, http.StatusTemporaryRedirect)
			},
		},
		{
			name: "token realm on metadata",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="`+metadataURL+`",service="registry"`)
				w.WriteHeader(http.StatusUnauthorized)
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			registry, hits := newCountingServer(t, httptest.NewServer, tt.handler)
			cfg := mirrorConfig(registry.URL)

			_, _, err := image.NewResolver(cfg).Resolve(t.Context(), "example.com/test:v1")
			require.ErrorIs(t, err, callscreen.ErrDenied)

			resolverHits := hits.Load()
			assert.Positive(t, resolverHits)

			repo, err := reference.WithName("example.com/test")
			require.NoError(t, err)

			_, err = image.NewTagFetcher(cfg)(t.Context(), repo, "v1", digest.FromString(testManifest))
			require.ErrorIs(t, err, callscreen.ErrDenied)
			assert.Greater(t, hits.Load(), resolverHits)
		})
	}
}

func TestDestinationPolicySameClass(t *testing.T) {
	t.Parallel()

	backend, backendHits := newCountingServer(t, httptest.NewServer, serveManifest)

	registry, _ := newCountingServer(t, httptest.NewServer, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, backend.URL+r.URL.Path, http.StatusTemporaryRedirect)
	})

	_, desc, err := image.NewResolver(mirrorConfig(registry.URL)).Resolve(t.Context(), "example.com/test:v1")
	require.NoError(t, err)

	assert.Equal(t, digest.FromString(testManifest), desc.Digest)
	assert.Positive(t, backendHits.Load())
}

func TestDestinationPolicyDowngrade(t *testing.T) {
	t.Parallel()

	plain, plainHits := newCountingServer(t, httptest.NewServer, serveManifest)

	for _, tt := range []struct {
		name    string
		handler http.HandlerFunc
	}{
		{
			name: "redirect",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, plain.URL+r.URL.Path, http.StatusTemporaryRedirect)
			},
		},
		{
			name: "token realm",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("WWW-Authenticate", `Bearer realm="`+plain.URL+`/token",service="registry"`)
				w.WriteHeader(http.StatusUnauthorized)
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			registry, hits := newCountingServer(t, httptest.NewTLSServer, tt.handler)

			cfg := mirrorConfig(registry.URL)
			cfg.tlses = trustServer(registry)

			_, _, err := image.NewResolver(cfg).Resolve(t.Context(), "example.com/test:v1")
			require.ErrorIs(t, err, callscreen.ErrDenied)

			assert.Positive(t, hits.Load())
			assert.Zero(t, plainHits.Load())
		})
	}
}

// TestDestinationPolicyLayerURLs verifies that the URLs in the image manifest can't be used to reach internal
// endpoints, even if they are in the same address class as the registry, or are configured as a mirror.
func TestDestinationPolicyLayerURLs(t *testing.T) {
	t.Parallel()

	const layer = "layer from the registry"

	internal, internalHits := newCountingServer(t, httptest.NewServer, func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, layer) //nolint:errcheck
	})

	registry, _ := newCountingServer(t, httptest.NewServer, func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/blobs/") {
			w.WriteHeader(http.StatusNotFound)

			return
		}

		io.WriteString(w, layer) //nolint:errcheck
	})

	fetcher, err := image.NewResolver(mirrorConfig(registry.URL, internal.URL)).Fetcher(t.Context(), "example.com/test:v1")
	require.NoError(t, err)

	rc, err := fetcher.Fetch(t.Context(), ocispec.Descriptor{
		MediaType: ocispec.MediaTypeImageLayer,
		Digest:    digest.FromString(layer),
		Size:      int64(len(layer)),
		URLs:      []string{internal.URL + "/secret"},
	})
	require.NoError(t, err)

	t.Cleanup(func() { rc.Close() }) //nolint:errcheck

	data, err := io.ReadAll(rc)
	require.NoError(t, err)

	// the layer is still available from the registry itself
	assert.Equal(t, layer, string(data))
	assert.Zero(t, internalHits.Load())
}

func TestRegistryHostsReuseClients(t *testing.T) {
	t.Parallel()

	hosts := image.RegistryHosts(mirrorConfig("http://localhost:5000", "https://some.host"))

	first, err := hosts("example.com")
	require.NoError(t, err)
	require.Len(t, first, 2)

	second, err := hosts("example.com")
	require.NoError(t, err)
	require.Len(t, second, 2)

	// the client holds the address class recorded for the endpoint
	assert.Same(t, first[0].Client, second[0].Client)
	assert.Same(t, first[1].Client, second[1].Client)
	assert.NotSame(t, first[0].Client, first[1].Client)
}

func TestRegistryHostsInvalidEndpoint(t *testing.T) {
	t.Parallel()

	registry, _ := newCountingServer(t, httptest.NewServer, serveManifest)

	// an endpoint with an unsupported scheme doesn't prevent the next one from being used
	_, desc, err := image.NewResolver(mirrorConfig("ftp://some.host", registry.URL)).Resolve(t.Context(), "example.com/test:v1")
	require.NoError(t, err)
	assert.Equal(t, digest.FromString(testManifest), desc.Digest)
}

func TestDestinationPolicyReportOnly(t *testing.T) {
	t.Parallel()

	const layer = "layer from another host"

	plain, plainHits := newCountingServer(t, httptest.NewServer, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/layer" {
			io.WriteString(w, layer) //nolint:errcheck

			return
		}

		serveManifest(w, r)
	})

	registry, _ := newCountingServer(t, httptest.NewTLSServer, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+r.URL.Path, http.StatusTemporaryRedirect)
	})

	cfg := mirrorConfig(registry.URL)
	cfg.tlses = trustServer(registry)
	cfg.reportOnly = true

	var logs bytes.Buffer

	logger := logrus.New()
	logger.Out = &logs

	ctx := log.WithLogger(t.Context(), logrus.NewEntry(logger))

	resolver := image.NewResolver(cfg)

	// HTTPS to HTTP redirect is allowed, but logged
	_, desc, err := resolver.Resolve(ctx, "example.com/test:v1")
	require.NoError(t, err)
	assert.Equal(t, digest.FromString(testManifest), desc.Digest)
	assert.Positive(t, plainHits.Load())
	assert.Contains(t, logs.String(), "would be denied under enforcement")

	// same for the layer URLs
	logs.Reset()

	fetcher, err := resolver.Fetcher(ctx, "example.com/test:v1")
	require.NoError(t, err)

	rc, err := fetcher.Fetch(ctx, ocispec.Descriptor{
		MediaType: ocispec.MediaTypeImageLayer,
		Digest:    digest.FromString(layer),
		Size:      int64(len(layer)),
		URLs:      []string{plain.URL + "/layer"},
	})
	require.NoError(t, err)

	t.Cleanup(func() { rc.Close() }) //nolint:errcheck

	data, err := io.ReadAll(rc)
	require.NoError(t, err)
	assert.Equal(t, layer, string(data))
	assert.Contains(t, logs.String(), "would be denied under enforcement")
}
