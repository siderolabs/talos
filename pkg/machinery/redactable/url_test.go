// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package redactable_test

import (
	"errors"
	"fmt"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/constants"
	"github.com/siderolabs/talos/pkg/machinery/redactable"
)

func TestRedactURL(t *testing.T) {
	t.Parallel()

	const r = constants.Redacted

	for _, test := range []struct {
		name     string
		in       string
		expected string
		redacted bool
	}{
		{
			name: "plain URL",
			in:   "https://example.com/manifests/cni.yaml",
		},
		{
			name: "URL is not normalized",
			in:   "HTTPS://Example.com/a%2fb/../cni.yaml",
		},
		{
			name: "IPv6 host",
			in:   "https://[::1]:8443/cni.yaml",
		},
		{
			name: "empty query",
			in:   "https://example.com/cni.yaml?",
		},
		{
			name: "plain name",
			in:   "cni",
		},
		{
			name:     "user and password",
			in:       "https://user:hunter2@example.com/cni.yaml",
			expected: "https://" + r + "@example.com/cni.yaml",
			redacted: true,
		},
		{
			name:     "token as the user name",
			in:       "https://ghp_token@raw.githubusercontent.com/org/repo/main/cni.yaml",
			expected: "https://" + r + "@raw.githubusercontent.com/org/repo/main/cni.yaml",
			redacted: true,
		},
		{
			name:     "token parameter",
			in:       "https://example.com/cni.yaml?token=s3cret",
			expected: "https://example.com/cni.yaml?token=" + r,
			redacted: true,
		},
		{
			name: "pre-signed URL",
			in: "https://bucket.s3.amazonaws.com/cni.yaml?X-Amz-Algorithm=AWS4-HMAC-SHA256" +
				"&X-Amz-Credential=AKIA%2F20261215&X-Amz-Signature=deadbeef",
			expected: "https://bucket.s3.amazonaws.com/cni.yaml?X-Amz-Algorithm=" + r +
				"&X-Amz-Credential=" + r + "&X-Amz-Signature=" + r,
			redacted: true,
		},
		{
			name:     "bare query parameter",
			in:       "https://example.com/cni.yaml?s3cret&a=b",
			expected: "https://example.com/cni.yaml?" + r + "&a=" + r,
			redacted: true,
		},
		{
			name:     "fragment",
			in:       "https://example.com/cni.yaml#s3cret",
			expected: "https://example.com/cni.yaml#" + r,
			redacted: true,
		},
		{
			name:     "everything at once",
			in:       "https://user:pass@example.com:8443/cni.yaml?token=s3cret#frag",
			expected: "https://" + r + "@example.com:8443/cni.yaml?token=" + r + "#" + r,
			redacted: true,
		},
		{
			name: "forced getter without credentials",
			in:   "https::https://example.com/cni.yaml",
		},
		{
			name:     "forced getter with credentials",
			in:       "https::https://example.com/cni.yaml?token=s3cret",
			expected: "https::https://example.com/cni.yaml?token=" + r,
			redacted: true,
		},
		{
			name:     "opaque URL",
			in:       "user:s3cret@example.com/cni.yaml",
			expected: r,
			redacted: true,
		},
		{
			name:     "unparsable URL",
			in:       "https://example.com/%zz?token=s3cret",
			expected: r,
			redacted: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			expected := test.expected
			if !test.redacted {
				expected = test.in
			}

			actual, redacted := redactable.RedactURL(test.in)

			assert.Equal(t, expected, actual)
			assert.Equal(t, test.redacted, redacted)
		})
	}
}

func TestRedactURLError(t *testing.T) {
	t.Parallel()

	t.Run("parse error", func(t *testing.T) {
		t.Parallel()

		// what url.Parse returns for this URL (built by hand, as staticcheck rejects parsing an invalid URL literal)
		err := redactable.RedactURLError(&url.Error{
			Op:  "parse",
			URL: "https://user:s3cret@example.com:port/?token=s3cret",
			Err: errors.New(`invalid port ":port" after host`),
		})

		assert.EqualError(t, err, `parse "REDACTED": invalid port ":port" after host`)
	})

	t.Run("client error", func(t *testing.T) {
		t.Parallel()

		// the net/http client hides the password, but not the user name or the query
		err := redactable.RedactURLError(&url.Error{
			Op:  "Get",
			URL: "https://s3cret:***@example.com/config?token=s3cret",
			Err: errors.New("connection refused"),
		})

		err = fmt.Errorf("download failed: %w", err)

		assert.EqualError(t, err, `download failed: Get "https://REDACTED@example.com/config?token=REDACTED": connection refused`)

		urlErr, isURLErr := errors.AsType[*url.Error](err)
		require.True(t, isURLErr, "the error type is kept")
		assert.Equal(t, "https://REDACTED@example.com/config?token=REDACTED", urlErr.URL)
	})

	t.Run("other error", func(t *testing.T) {
		t.Parallel()

		other := errors.New("not a URL error")

		assert.Same(t, other, redactable.RedactURLError(other))
	})
}
