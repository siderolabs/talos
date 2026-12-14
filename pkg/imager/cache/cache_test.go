// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cache_test

import (
	"archive/tar"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/imager/cache"
)

func TestGenerateReusesUncompressedLayer(t *testing.T) {
	var layerData bytes.Buffer

	tarWriter := tar.NewWriter(&layerData)
	require.NoError(t, tarWriter.WriteHeader(&tar.Header{
		Name: "file",
		Mode: 0o644,
		Size: 4,
	}))
	_, err := tarWriter.Write([]byte("data"))
	require.NoError(t, err)
	require.NoError(t, tarWriter.Close())

	layer := static.NewLayer(layerData.Bytes(), types.OCILayer)
	image, err := mutate.AppendLayers(empty.Image, layer)
	require.NoError(t, err)

	digest, err := layer.Digest()
	require.NoError(t, err)

	var layerPulls atomic.Int32

	registryHandler := registry.New()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet && strings.HasSuffix(request.URL.Path, "/blobs/"+digest.String()) {
			layerPulls.Add(1)
		}

		registryHandler.ServeHTTP(writer, request)
	}))
	t.Cleanup(server.Close)

	ref, err := name.NewTag(strings.TrimPrefix(server.URL, "http://")+"/test/image:latest", name.Insecure)
	require.NoError(t, err)
	require.NoError(t, remote.Write(ref, image))

	tempDir := t.TempDir()
	layerCachePath := filepath.Join(tempDir, "layers")
	firstCachePath := filepath.Join(tempDir, "first")
	secondCachePath := filepath.Join(tempDir, "second")

	for _, destination := range []string{firstCachePath, secondCachePath} {
		require.NoError(t, cache.Generate(
			[]string{ref.String()},
			[]string{"linux/amd64"},
			true,
			layerCachePath,
			destination,
			true,
			false,
		))
	}

	require.Equal(t, int32(1), layerPulls.Load())

	blobName := strings.ReplaceAll(digest.String(), ":", "-")

	for _, destination := range []string{firstCachePath, secondCachePath} {
		actual, err := os.ReadFile(filepath.Join(destination, "blob", blobName))
		require.NoError(t, err)
		require.True(t, bytes.Equal(layerData.Bytes(), actual), "cached layer bytes changed")
	}
}

func TestGenerateRefetchesTruncatedCachedLayer(t *testing.T) {
	var layerData bytes.Buffer

	tarWriter := tar.NewWriter(&layerData)
	require.NoError(t, tarWriter.WriteHeader(&tar.Header{
		Name: "file",
		Mode: 0o644,
		Size: 4,
	}))
	_, err := tarWriter.Write([]byte("data"))
	require.NoError(t, err)
	require.NoError(t, tarWriter.Close())

	layer := static.NewLayer(layerData.Bytes(), types.OCILayer)
	image, err := mutate.AppendLayers(empty.Image, layer)
	require.NoError(t, err)

	digest, err := layer.Digest()
	require.NoError(t, err)

	var layerPulls atomic.Int32

	registryHandler := registry.New()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet && strings.HasSuffix(request.URL.Path, "/blobs/"+digest.String()) {
			layerPulls.Add(1)
		}

		registryHandler.ServeHTTP(writer, request)
	}))
	t.Cleanup(server.Close)

	ref, err := name.NewTag(strings.TrimPrefix(server.URL, "http://")+"/test/image:latest", name.Insecure)
	require.NoError(t, err)
	require.NoError(t, remote.Write(ref, image))

	tempDir := t.TempDir()
	layerCachePath := filepath.Join(tempDir, "layers")

	generate := func(destination string) {
		require.NoError(t, cache.Generate(
			[]string{ref.String()},
			[]string{"linux/amd64"},
			true,
			layerCachePath,
			destination,
			true,
			false,
		))
	}

	generate(filepath.Join(tempDir, "first"))
	require.Equal(t, int32(1), layerPulls.Load())

	// simulate an interrupted download which left an empty file behind
	cachedLayerPath := filepath.Join(layerCachePath, digest.String())
	require.NoError(t, os.Truncate(cachedLayerPath, 0))

	secondCachePath := filepath.Join(tempDir, "second")
	generate(secondCachePath)
	require.Equal(t, int32(2), layerPulls.Load())

	actual, err := os.ReadFile(filepath.Join(secondCachePath, "blob", strings.ReplaceAll(digest.String(), ":", "-")))
	require.NoError(t, err)
	require.True(t, bytes.Equal(layerData.Bytes(), actual), "cached layer bytes changed")

	cached, err := os.ReadFile(cachedLayerPath)
	require.NoError(t, err)
	require.True(t, bytes.Equal(layerData.Bytes(), cached), "layer cache was not repaired")

	entries, err := os.ReadDir(layerCachePath)
	require.NoError(t, err)
	require.Len(t, entries, 1, "temporary files left in the layer cache")
}

func TestGenerateReproducible(t *testing.T) {
	t.Setenv("SOURCE_DATE_EPOCH", "1700000000")

	layer := static.NewLayer([]byte("data"), types.OCILayer)
	image, err := mutate.AppendLayers(empty.Image, layer)
	require.NoError(t, err)

	registryHandler := registry.New()
	server := httptest.NewServer(registryHandler)
	t.Cleanup(server.Close)

	ref, err := name.NewTag(strings.TrimPrefix(server.URL, "http://")+"/test/image:latest", name.Insecure)
	require.NoError(t, err)
	require.NoError(t, remote.Write(ref, image))

	tempDir := t.TempDir()

	indexes := make([]string, 0, 2)

	for _, destination := range []string{filepath.Join(tempDir, "first"), filepath.Join(tempDir, "second")} {
		require.NoError(t, cache.Generate(
			[]string{ref.String()},
			[]string{"linux/amd64"},
			false,
			filepath.Join(tempDir, "layers"),
			destination,
			false,
			false,
		))

		index, err := os.ReadFile(filepath.Join(destination, "index.json"))
		require.NoError(t, err)

		indexes = append(indexes, string(index))
	}

	require.Equal(t, indexes[0], indexes[1], "image cache index is not reproducible")
}

func TestGenerateRetriesRegistryErrors(t *testing.T) {
	// go-containerregistry retries 5xx itself before returning the error to the image cache.
	const transportAttempts = 3

	for _, test := range []struct {
		status   int
		requests int32
	}{
		{http.StatusUnauthorized, 1},
		{http.StatusForbidden, 1},
		{http.StatusNotFound, 1},
		// the image cache retries once the transport gives up, and stops on the following 404
		{http.StatusInternalServerError, transportAttempts + 1},
	} {
		t.Run(http.StatusText(test.status), func(t *testing.T) {
			var manifestRequests atomic.Int32

			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				if strings.Contains(request.URL.Path, "/manifests/") {
					if manifestRequests.Add(1) <= transportAttempts {
						writer.WriteHeader(test.status)
					} else {
						writer.WriteHeader(http.StatusNotFound)
					}
				}
			}))
			t.Cleanup(server.Close)

			ref := strings.TrimPrefix(server.URL, "http://") + "/test/image:missing"

			errCh := make(chan error, 1)

			go func() {
				errCh <- cache.Generate([]string{ref}, []string{"linux/amd64"}, true /* insecure */, "", filepath.Join(t.TempDir(), "cache"), true /* flat */, false /* cosign */)
			}()

			select {
			case err := <-errCh:
				require.Error(t, err)
			case <-time.After(30 * time.Second):
				t.Fatalf("image cache generation is still retrying after HTTP %d", test.status)
			}

			require.Equal(t, test.requests, manifestRequests.Load())
		})
	}
}
