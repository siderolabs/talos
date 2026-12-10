// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package hugepages_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/kernel/internal/hugepages"
)

// pool mimics the kernel pool size knob: each write grows the pool by at most
// grants[i] pages (an interrupted allocation), the last grant repeats.
type pool struct {
	grants []uint64
	size   uint64
	writes int
}

func (p *pool) Write(value string) error {
	target, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return os.ErrInvalid
	}

	grant := p.grants[min(p.writes, len(p.grants)-1)]
	p.writes++

	if target <= p.size {
		p.size = target

		return nil
	}

	p.size = min(target, p.size+grant)

	return nil
}

func (p *pool) Read() (string, error) {
	return strconv.FormatUint(p.size, 10) + "\n", nil
}

func TestIsPoolSize(t *testing.T) {
	t.Parallel()

	for path, expected := range map[string]bool{
		"/proc/sys/vm/nr_hugepages":                                                 true,
		"/proc/sys/vm/nr_hugepages_mempolicy":                                       true,
		"/proc/sys/vm/nr_overcommit_hugepages":                                      false,
		"/sys/kernel/mm/hugepages/hugepages-2048kB/nr_hugepages":                    true,
		"/sys/devices/system/node/node0/hugepages/hugepages-1048576kB/nr_hugepages": true,
		"/proc/sys/vm/swappiness":                                                   false,
	} {
		assert.Equal(t, expected, hugepages.IsPoolSize(path), path)
	}
}

func TestResize(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name  string
		value string
		start uint64

		grants []uint64

		expectedSize   uint64
		expectedWrites int
		expectedError  string
	}{
		{
			name:           "allocated at once",
			value:          "1024",
			grants:         []uint64{1024},
			expectedSize:   1024,
			expectedWrites: 1,
		},
		{
			name:           "interrupted allocations",
			value:          "1024\n",
			grants:         []uint64{86, 1, 500},
			expectedSize:   1024,
			expectedWrites: 4,
		},
		{
			name:           "not enough memory",
			value:          "1024",
			grants:         []uint64{86, 0},
			expectedSize:   86,
			expectedWrites: 2,
			expectedError:  "requested 1024 hugepages, but only 86 could be allocated",
		},
		{
			name:           "no memory at all",
			value:          "1024",
			grants:         []uint64{0},
			expectedSize:   0,
			expectedWrites: 2,
			expectedError:  "requested 1024 hugepages, but only 0 could be allocated",
		},
		{
			name:           "shrink",
			value:          "0",
			start:          1024,
			grants:         []uint64{0},
			expectedSize:   0,
			expectedWrites: 1,
		},
		{
			name:           "invalid value",
			value:          "foo",
			start:          10,
			grants:         []uint64{0},
			expectedSize:   10,
			expectedWrites: 0,
			expectedError:  os.ErrInvalid.Error(),
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			p := &pool{grants: test.grants, size: test.start}

			err := hugepages.Resize(p, test.value)

			if test.expectedError != "" {
				require.EqualError(t, err, test.expectedError)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, test.expectedSize, p.size)
			assert.Equal(t, test.expectedWrites, p.writes)
		})
	}
}

func TestFileKnob(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "nr_hugepages")

	require.NoError(t, hugepages.Resize(hugepages.FileKnob(path), "16"))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "16", string(data))

	err = hugepages.Resize(hugepages.FileKnob(filepath.Join(t.TempDir(), "missing", "nr_hugepages")), "16")
	assert.True(t, errors.Is(err, os.ErrNotExist))
}
