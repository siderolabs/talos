// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package serialprompt_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/siderolabs/talos/pkg/provision/providers/qemu/internal/serialprompt"
)

func TestWatcher(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		writes []string
		hits   int
	}{
		{name: "none", writes: []string{"Press F1", "1 to clear"}, hits: 0},
		{name: "single write", writes: []string{"...Press F12 to clear the TPM"}, hits: 1},
		{name: "split", writes: []string{"Press F", "1", "2 to clear"}, hits: 1},
		{name: "byte by byte", writes: []string{"P", "r", "e", "s", "s", " ", "F", "1", "2", " "}, hits: 1},
		{name: "twice", writes: []string{"Press F12 ", "noise", "Press F12 "}, hits: 2},
		{name: "partial prefix", writes: []string{"Press F1", "1 Press F12"}, hits: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			hit := make(chan struct{}, 8)
			w := &serialprompt.Watcher{Prompt: []byte("Press F12 "), Hit: hit}

			for _, s := range test.writes {
				n, err := w.Write([]byte(s))
				assert.NoError(t, err)
				assert.Equal(t, len(s), n)
			}

			assert.Len(t, hit, test.hits)
		})
	}
}
