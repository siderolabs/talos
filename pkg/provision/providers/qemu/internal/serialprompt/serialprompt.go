// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package serialprompt watches the VM serial output for a firmware prompt.
package serialprompt

import "bytes"

// Watcher is an io.Writer which reports each occurrence of Prompt, also when it is split across writes.
//
// Reports never block: one which finds Hit full is dropped.
type Watcher struct {
	Prompt []byte
	Hit    chan<- struct{}

	tail []byte
}

// Write implements io.Writer.
func (w *Watcher) Write(p []byte) (int, error) {
	w.tail = append(w.tail, p...)

	if bytes.Contains(w.tail, w.Prompt) {
		select {
		case w.Hit <- struct{}{}:
		default:
		}

		w.tail = w.tail[:0]
	}

	// keep only what can still be the start of a prompt split across writes
	if keep := len(w.Prompt) - 1; len(w.tail) > keep {
		w.tail = append(w.tail[:0], w.tail[len(w.tail)-keep:]...)
	}

	return len(p), nil
}
