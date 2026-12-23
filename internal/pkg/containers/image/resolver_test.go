// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package image_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/opencontainers/go-digest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/siderolabs/talos/internal/pkg/containers/image"
	"github.com/siderolabs/talos/pkg/httpdefaults"
	"github.com/siderolabs/talos/pkg/machinery/config/config"
	"github.com/siderolabs/talos/pkg/machinery/resources/cri"
)

type mockConfig struct {
	mirrors map[string]*cri.RegistryMirrorConfig
	auths   map[string]*cri.RegistryAuthConfig
	tlses   map[string]*cri.RegistryTLSConfig

	reportOnly bool
}

func (c *mockConfig) DestinationPolicyReportOnly() bool {
	return c.reportOnly
}

func (c *mockConfig) Mirrors() map[string]config.RegistryMirrorConfig {
	mirrors := make(map[string]config.RegistryMirrorConfig, len(c.mirrors))

	for k, v := range c.mirrors {
		mirrors[k] = v
	}

	return mirrors
}

func (c *mockConfig) Auths() map[string]config.RegistryAuthConfig {
	auths := make(map[string]config.RegistryAuthConfig, len(c.auths))

	for k, v := range c.auths {
		auths[k] = v
	}

	return auths
}

func (c *mockConfig) TLSs() map[string]cri.RegistryTLSConfigExtended {
	registries := make(map[string]cri.RegistryTLSConfigExtended, len(c.tlses))

	for k, v := range c.tlses {
		registries[k] = v
	}

	return registries
}

type ResolverSuite struct {
	suite.Suite
}

func (suite *ResolverSuite) TestRegistryEndpoints() {
	type request struct {
		host string

		expectedEndpoints []image.EndpointEntry
	}

	for _, tt := range []struct {
		name   string
		config *mockConfig

		requests []request
	}{
		{
			name:   "no config",
			config: &mockConfig{},
			requests: []request{
				{
					host: "docker.io",
					expectedEndpoints: []image.EndpointEntry{
						{
							Endpoint: "https://registry-1.docker.io",
						},
					},
				},
				{
					host: "quay.io",
					expectedEndpoints: []image.EndpointEntry{
						{
							Endpoint: "https://quay.io",
						},
					},
				},
			},
		},
		{
			name: "config with mirror and no fallback",
			config: &mockConfig{
				mirrors: map[string]*cri.RegistryMirrorConfig{
					"docker.io": {
						MirrorEndpoints: []cri.RegistryEndpointConfig{
							{EndpointEndpoint: "http://127.0.0.1:5000"},
							{EndpointEndpoint: "https://some.host"},
						},
						MirrorSkipFallback: true,
					},
				},
			},

			requests: []request{
				{
					host: "docker.io",
					expectedEndpoints: []image.EndpointEntry{
						{
							Endpoint: "http://127.0.0.1:5000",
						},
						{
							Endpoint: "https://some.host",
						},
					},
				},
				{
					host: "quay.io",
					expectedEndpoints: []image.EndpointEntry{
						{
							Endpoint: "https://quay.io",
						},
					},
				},
			},
		},
		{
			name: "config with mirror and fallback",
			config: &mockConfig{
				mirrors: map[string]*cri.RegistryMirrorConfig{
					"ghcr.io": {
						MirrorEndpoints: []cri.RegistryEndpointConfig{
							{EndpointEndpoint: "http://127.0.0.1:5000"},
							{EndpointEndpoint: "https://some.host"},
						},
					},
				},
			},

			requests: []request{
				{
					host: "ghcr.io",
					expectedEndpoints: []image.EndpointEntry{
						{
							Endpoint: "http://127.0.0.1:5000",
						},
						{
							Endpoint: "https://some.host",
						},
						{
							Endpoint: "https://ghcr.io",
						},
					},
				},
				{
					host: "docker.io",
					expectedEndpoints: []image.EndpointEntry{
						{
							Endpoint: "https://registry-1.docker.io",
						},
					},
				},
			},
		},
		{
			name: "config with catch-all and no fallback",
			config: &mockConfig{
				mirrors: map[string]*cri.RegistryMirrorConfig{
					"docker.io": {
						MirrorEndpoints: []cri.RegistryEndpointConfig{
							{EndpointEndpoint: "http://127.0.0.1:5000"},
							{EndpointEndpoint: "https://some.host"},
						},
						MirrorSkipFallback: true,
					},
					"*": {
						MirrorEndpoints: []cri.RegistryEndpointConfig{
							{EndpointEndpoint: "http://127.0.0.1:5001"},
						},
						MirrorSkipFallback: true,
					},
				},
			},

			requests: []request{
				{
					host: "docker.io",
					expectedEndpoints: []image.EndpointEntry{
						{
							Endpoint: "http://127.0.0.1:5000",
						},
						{
							Endpoint: "https://some.host",
						},
					},
				},
				{
					host: "quay.io",
					expectedEndpoints: []image.EndpointEntry{
						{
							Endpoint: "http://127.0.0.1:5001",
						},
					},
				},
			},
		},
		{
			name: "config with catch-all and fallback",
			config: &mockConfig{
				mirrors: map[string]*cri.RegistryMirrorConfig{
					"*": {
						MirrorEndpoints: []cri.RegistryEndpointConfig{
							{EndpointEndpoint: "http://127.0.0.1:5001"},
						},
					},
				},
			},

			requests: []request{
				{
					host: "docker.io",
					expectedEndpoints: []image.EndpointEntry{
						{
							Endpoint: "http://127.0.0.1:5001",
						},
						{
							Endpoint: "https://registry-1.docker.io",
						},
					},
				},
				{
					host: "quay.io",
					expectedEndpoints: []image.EndpointEntry{
						{
							Endpoint: "http://127.0.0.1:5001",
						},
						{
							Endpoint: "https://quay.io",
						},
					},
				},
			},
		},
		{
			name: "config with override path",
			config: &mockConfig{
				mirrors: map[string]*cri.RegistryMirrorConfig{
					"docker.io": {
						MirrorEndpoints: []cri.RegistryEndpointConfig{
							{
								EndpointEndpoint:     "https://harbor/v2/registry.docker.io",
								EndpointOverridePath: true,
							},
						},
						MirrorSkipFallback: true,
					},
					"ghcr.io": {
						MirrorEndpoints: []cri.RegistryEndpointConfig{
							{
								EndpointEndpoint:     "https://harbor/v2/registry.ghcr.io",
								EndpointOverridePath: true,
							},
						},
					},
				},
			},

			requests: []request{
				{
					host: "docker.io",
					expectedEndpoints: []image.EndpointEntry{
						{
							Endpoint:     "https://harbor/v2/registry.docker.io",
							OverridePath: true,
						},
					},
				},
				{
					host: "ghcr.io",
					expectedEndpoints: []image.EndpointEntry{
						{
							Endpoint:     "https://harbor/v2/registry.ghcr.io",
							OverridePath: true,
						},
						{
							Endpoint: "https://ghcr.io",
						},
					},
				},
				{
					host: "quay.io",
					expectedEndpoints: []image.EndpointEntry{
						{
							Endpoint: "https://quay.io",
						},
					},
				},
			},
		},
	} {
		suite.Run(tt.name, func() {
			for _, req := range tt.requests {
				suite.Run(req.host, func() {
					endpoints, err := image.RegistryEndpoints(tt.config, req.host)

					suite.Assert().NoError(err)
					suite.Assert().Equal(req.expectedEndpoints, endpoints)
				})
			}
		})
	}
}

func (suite *ResolverSuite) TestPrepareAuth() {
	user, pass, err := image.PrepareAuth(nil, "docker.io", "docker.io")
	suite.Assert().NoError(err)
	suite.Assert().Equal("", user)
	suite.Assert().Equal("", pass)

	user, pass, err = image.PrepareAuth(&cri.RegistryAuthConfig{
		RegistryUsername: "root",
		RegistryPassword: "secret",
	}, "docker.io", "not.docker.io")
	suite.Assert().NoError(err)
	suite.Assert().Equal("", user)
	suite.Assert().Equal("", pass)

	user, pass, err = image.PrepareAuth(&cri.RegistryAuthConfig{
		RegistryUsername: "root",
		RegistryPassword: "secret",
	}, "docker.io", "docker.io")
	suite.Assert().NoError(err)
	suite.Assert().Equal("root", user)
	suite.Assert().Equal("secret", pass)

	user, pass, err = image.PrepareAuth(&cri.RegistryAuthConfig{
		RegistryIdentityToken: "xyz",
	}, "docker.io", "docker.io")
	suite.Assert().NoError(err)
	suite.Assert().Equal("", user)
	suite.Assert().Equal("xyz", pass)

	user, pass, err = image.PrepareAuth(&cri.RegistryAuthConfig{
		RegistryAuth: "dXNlcjE6c2VjcmV0MQ==",
	}, "docker.io", "docker.io")
	suite.Assert().NoError(err)
	suite.Assert().Equal("user1", user)
	suite.Assert().Equal("secret1", pass)

	// base64("supersecrettoken"), no ':' separator
	_, _, err = image.PrepareAuth(&cri.RegistryAuthConfig{
		RegistryAuth: "c3VwZXJzZWNyZXR0b2tlbg==",
	}, "docker.io", "docker.io")
	suite.Assert().EqualError(err, "invalid decoded auth for \"docker.io\": expected \"username:password\" format")
	suite.Assert().NotContains(err.Error(), "supersecrettoken")

	_, _, err = image.PrepareAuth(&cri.RegistryAuthConfig{}, "docker.io", "docker.io")
	suite.Assert().EqualError(err, "invalid auth config for \"docker.io\"")
}

func (suite *ResolverSuite) TestRegistryHosts() {
	registryHosts, err := image.RegistryHosts(&mockConfig{})("docker.io")
	suite.Require().NoError(err)
	suite.Assert().Len(registryHosts, 1)
	suite.Assert().Equal("https", registryHosts[0].Scheme)
	suite.Assert().Equal("registry-1.docker.io", registryHosts[0].Host)
	suite.Assert().Equal("/v2", registryHosts[0].Path)

	cfg := &mockConfig{
		mirrors: map[string]*cri.RegistryMirrorConfig{
			"docker.io": {
				MirrorEndpoints: []cri.RegistryEndpointConfig{
					{EndpointEndpoint: "http://127.0.0.1:5000/docker.io"},
					{EndpointEndpoint: "https://some.host"},
				},
				MirrorSkipFallback: true,
			},
			"ghcr.io": {
				MirrorEndpoints: []cri.RegistryEndpointConfig{
					{
						EndpointEndpoint:     "https://harbor/v2/registry.ghcr.io",
						EndpointOverridePath: true,
					},
				},
				MirrorSkipFallback: true,
			},
		},
	}

	registryHosts, err = image.RegistryHosts(cfg)("docker.io")
	suite.Require().NoError(err)
	suite.Assert().Len(registryHosts, 2)
	suite.Assert().Equal("http", registryHosts[0].Scheme)
	suite.Assert().Equal("127.0.0.1:5000", registryHosts[0].Host)
	suite.Assert().Equal("/docker.io/v2", registryHosts[0].Path)
	suite.Assert().Equal("https", registryHosts[1].Scheme)
	suite.Assert().Equal("some.host", registryHosts[1].Host)
	suite.Assert().Equal("/v2", registryHosts[1].Path)

	registryHosts, err = image.RegistryHosts(cfg)("ghcr.io")
	suite.Require().NoError(err)
	suite.Assert().Len(registryHosts, 1)
	suite.Assert().Equal("https", registryHosts[0].Scheme)
	suite.Assert().Equal("harbor", registryHosts[0].Host)
	suite.Assert().Equal("/v2/registry.ghcr.io", registryHosts[0].Path)

	cfg = &mockConfig{
		mirrors: map[string]*cri.RegistryMirrorConfig{
			"docker.io": {
				MirrorEndpoints:    []cri.RegistryEndpointConfig{{EndpointEndpoint: "https://some.host:123"}},
				MirrorSkipFallback: true,
			},
		},
		auths: map[string]*cri.RegistryAuthConfig{
			"some.host:123": {
				RegistryUsername: "root",
				RegistryPassword: "secret",
			},
		},
		tlses: map[string]*cri.RegistryTLSConfig{
			"some.host:123": {
				TLSCA: []byte(caCertMock),
			},
		},
	}

	registryHosts, err = image.RegistryHosts(cfg)("docker.io")
	suite.Require().NoError(err)
	suite.Assert().Len(registryHosts, 1)
	suite.Assert().Equal("https", registryHosts[0].Scheme)
	suite.Assert().Equal("some.host:123", registryHosts[0].Host)
	suite.Assert().Equal("/v2", registryHosts[0].Path)

	suite.Require().NotNil(registryHosts[0].Authorizer)

	req, err := http.NewRequest(http.MethodGet, "htts://some.host:123/v2", nil) //nolint:noctx
	suite.Require().NoError(err)

	resp := &http.Response{}
	resp.Request = req
	resp.Header = http.Header{}
	resp.Header.Add("WWW-Authenticate", "Basic realm=\"Access to the staging site\", charset=\"UTF-8\"")

	suite.Require().NoError(registryHosts[0].Authorizer.AddResponses(context.Background(), []*http.Response{resp}))
	suite.Require().NoError(registryHosts[0].Authorizer.Authorize(context.Background(), req))

	suite.Assert().Equal("Basic cm9vdDpzZWNyZXQ=", req.Header.Get("Authorization"))
}

func (suite *ResolverSuite) TestResolveTag() {
	resolver := image.NewResolver(&mockConfig{})

	name, desc, err := resolver.Resolve(suite.T().Context(), "ghcr.io/siderolabs/talos:v1.12.0")
	suite.Require().NoError(err)

	suite.Assert().Equal("ghcr.io/siderolabs/talos:v1.12.0", name)
	suite.Assert().Equal(digest.Digest("sha256:342707af87028596549bb68882654f90122cbbaf29cb2a537dfbc8b1b7770898"), desc.Digest)
}

func TestResolverSuite(t *testing.T) {
	t.Parallel()

	suite.Run(t, new(ResolverSuite))
}

const caCertMock = `-----BEGIN CERTIFICATE-----
MIICjTCCAhSgAwIBAgIIdebfy8FoW6gwCgYIKoZIzj0EAwIwfDELMAkGA1UEBhMC
VVMxDjAMBgNVBAgMBVRleGFzMRAwDgYDVQQHDAdIb3VzdG9uMRgwFgYDVQQKDA9T
U0wgQ29ycG9yYXRpb24xMTAvBgNVBAMMKFNTTC5jb20gUm9vdCBDZXJ0aWZpY2F0
aW9uIEF1dGhvcml0eSBFQ0MwHhcNMTYwMjEyMTgxNDAzWhcNNDEwMjEyMTgxNDAz
WjB8MQswCQYDVQQGEwJVUzEOMAwGA1UECAwFVGV4YXMxEDAOBgNVBAcMB0hvdXN0
b24xGDAWBgNVBAoMD1NTTCBDb3Jwb3JhdGlvbjExMC8GA1UEAwwoU1NMLmNvbSBS
b290IENlcnRpZmljYXRpb24gQXV0aG9yaXR5IEVDQzB2MBAGByqGSM49AgEGBSuB
BAAiA2IABEVuqVDEpiM2nl8ojRfLliJkP9x6jh3MCLOicSS6jkm5BBtHllirLZXI
7Z4INcgn64mMU1jrYor+8FsPazFSY0E7ic3s7LaNGdM0B9y7xgZ/wkWV7Mt/qCPg
CemB+vNH06NjMGEwHQYDVR0OBBYEFILRhXMw5zUE044CkvvlpNHEIejNMA8GA1Ud
EwEB/wQFMAMBAf8wHwYDVR0jBBgwFoAUgtGFczDnNQTTjgKS++Wk0cQh6M0wDgYD
VR0PAQH/BAQDAgGGMAoGCCqGSM49BAMCA2cAMGQCMG/n61kRpGDPYbCWe+0F+S8T
kdzt5fxQaxFGRrMcIQBiu77D5+jNB5n5DQtdcj7EqgIwH7y6C+IwJPt8bYBVCpk+
gA0z5Wajs6O7pdWLjwkspl1+4vAHCGht0nxpbl/f5Wpl
-----END CERTIFICATE-----
`

// TestRegistryHostsHTTP1 verifies that the registry pull transport negotiates HTTP/1.1
// even against an HTTP/2-capable server.
//
// containerd's blob fetcher only resumes an interrupted download (with a Range request)
// when the read fails with io.ErrUnexpectedEOF, which HTTP/1.1 reports on a mid-body
// connection close, while HTTP/2 surfaces the same cut as a non-resumable stream error.
func TestRegistryHostsHTTP1(t *testing.T) {
	t.Parallel()

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()

	t.Cleanup(server.Close)

	// control: the server does speak HTTP/2 when the client asks for it
	h2Client := server.Client()
	h2Client.Transport.(*http.Transport).ForceAttemptHTTP2 = true //nolint:errcheck,forcetypeassert

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)

	resp, err := h2Client.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, 2, resp.ProtoMajor, "test server should support HTTP/2")

	hosts, err := image.RegistryHosts(&mockConfig{
		mirrors: map[string]*cri.RegistryMirrorConfig{
			"docker.io": {
				MirrorEndpoints:    []cri.RegistryEndpointConfig{{EndpointEndpoint: server.URL}},
				MirrorSkipFallback: true,
			},
		},
		tlses: trustServer(server),
	})("docker.io")
	require.NoError(t, err)
	require.Len(t, hosts, 1)

	req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)

	resp, err = hosts[0].Client.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, 1, resp.ProtoMajor, "registry transport should negotiate HTTP/1.1")
}

// TestRegistryHostsResponseHeaderLimit verifies that the registry transport keeps the
// response header limit from httpdefaults.PatchTransport: it refuses a response whose
// headers are larger than the limit, and still accepts ordinary ones.
//
// The image reference decides which registry answers, and the parsed headers of each
// response in a redirect/retry chain are held in memory for as long as the request runs.
func TestRegistryHostsResponseHeaderLimit(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name        string
		headerCount int

		expectedError string
	}{
		{
			name:        "sane headers",
			headerCount: 100,
		},
		{
			name:        "huge headers",
			headerCount: 100000,

			expectedError: "server response headers exceeded " + strconv.Itoa(httpdefaults.MaxResponseHeaderBytes) + " bytes",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				for i := range test.headerCount {
					w.Header().Set("X-Header-"+strconv.Itoa(i), "")
				}

				w.WriteHeader(http.StatusOK)
			}))
			t.Cleanup(server.Close)

			hosts, err := image.RegistryHosts(&mockConfig{
				mirrors: map[string]*cri.RegistryMirrorConfig{
					"docker.io": {
						MirrorEndpoints:    []cri.RegistryEndpointConfig{{EndpointEndpoint: server.URL}},
						MirrorSkipFallback: true,
					},
				},
			})("docker.io")
			require.NoError(t, err)
			require.Len(t, hosts, 1)

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/v2/", nil)
			require.NoError(t, err)

			resp, err := hosts[0].Client.Do(req)

			if test.expectedError != "" {
				require.ErrorContains(t, err, test.expectedError)

				return
			}

			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())
			assert.Len(t, resp.Header, test.headerCount+2) // Date and Content-Length
		})
	}
}

// TestRegistryHostsTokenResponseLimit verifies that the registry authorizer refuses
// an oversized token response, and still accepts ordinary ones.
//
// The registry names the token server in its WWW-Authenticate header, and containerd
// decodes the token server's JSON reply without a limit of its own.
func TestRegistryHostsTokenResponseLimit(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name      string
		tokenSize int

		expectedError string
	}{
		{
			name:      "sane token",
			tokenSize: 4 * 1024,
		},
		{
			name:      "huge token",
			tokenSize: 2 * 1024 * 1024,

			// the text of http.MaxBytesError, which says "request" for the response bodies as well
			expectedError: "http: request body too large",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			token := strings.Repeat("a", test.tokenSize)

			var server *httptest.Server

			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/token" {
					assert.NoError(t, json.NewEncoder(w).Encode(map[string]string{"token": token}))

					return
				}

				w.Header().Set("WWW-Authenticate", `Bearer realm="`+server.URL+`/token",service="test"`)
				w.WriteHeader(http.StatusUnauthorized)
			}))
			t.Cleanup(server.Close)

			hosts, err := image.RegistryHosts(&mockConfig{
				mirrors: map[string]*cri.RegistryMirrorConfig{
					"docker.io": {
						MirrorEndpoints:    []cri.RegistryEndpointConfig{{EndpointEndpoint: server.URL}},
						MirrorSkipFallback: true,
					},
				},
			})("docker.io")
			require.NoError(t, err)
			require.Len(t, hosts, 1)

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/v2/", nil)
			require.NoError(t, err)

			resp, err := hosts[0].Client.Do(req)
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())
			require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

			require.NoError(t, hosts[0].Authorizer.AddResponses(t.Context(), []*http.Response{resp}))

			req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/v2/", nil)
			require.NoError(t, err)

			err = hosts[0].Authorizer.Authorize(t.Context(), req)

			if test.expectedError != "" {
				require.ErrorContains(t, err, test.expectedError)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, "Bearer "+token, req.Header.Get("Authorization"))
		})
	}
}
