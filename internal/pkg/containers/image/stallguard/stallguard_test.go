// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package stallguard_test

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/internal/pkg/containers/image/stallguard"
)

func get(t *testing.T, idleTimeout time.Duration, handler http.HandlerFunc) io.Reader {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	client := &http.Client{
		Transport: stallguard.NewRoundTripper(&http.Transport{DisableKeepAlives: true}, idleTimeout),
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
	require.NoError(t, err)

	resp, err := client.Do(req)
	require.NoError(t, err)

	t.Cleanup(func() { resp.Body.Close() }) //nolint:errcheck

	return resp.Body
}

func TestBodyReadStalls(t *testing.T) {
	t.Parallel()

	body := get(t, 100*time.Millisecond, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("partial")) //nolint:errcheck
		w.(http.Flusher).Flush()   //nolint:errcheck,forcetypeassert

		// go silent until the client gives up
		<-r.Context().Done()
	})

	data, err := io.ReadAll(body)

	var netErr net.Error

	require.ErrorAs(t, err, &netErr)
	assert.True(t, netErr.Timeout(), "expected a timeout error, got %v", err)
	assert.Equal(t, "partial", string(data))
}

func TestBodyReadProgressResetsTimeout(t *testing.T) {
	t.Parallel()

	const (
		idleTimeout = 500 * time.Millisecond
		interval    = idleTimeout / 5
		writes      = 10
	)

	// the whole transfer outlasts a single idle window without ever tripping it
	body := get(t, idleTimeout, func(w http.ResponseWriter, _ *http.Request) {
		for range writes {
			time.Sleep(interval)

			w.Write([]byte("x"))     //nolint:errcheck
			w.(http.Flusher).Flush() //nolint:errcheck,forcetypeassert
		}
	})

	data, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Len(t, data, writes)
}

func TestBodySlowConsumer(t *testing.T) {
	t.Parallel()

	const idleTimeout = 100 * time.Millisecond

	body := get(t, idleTimeout, func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("hello")) //nolint:errcheck
	})

	buf := make([]byte, 1)

	_, err := io.ReadFull(body, buf)
	require.NoError(t, err)

	// time spent between the reads doesn't count as a stall
	time.Sleep(3 * idleTimeout)

	data, err := io.ReadAll(body)
	require.NoError(t, err)
	assert.Equal(t, "ello", string(data))
}
