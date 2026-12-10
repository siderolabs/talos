// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

// Package hugepages resizes persistent hugepage pools.
//
// The kernel allocates the pool one page at a time when the pool size is written,
// and it stops early if the writing thread has a signal pending, keeping the pages
// allocated so far and still reporting a successful write.
// machined (PID 1) receives signals all the time (e.g. SIGCHLD), so a single write
// might silently leave the pool smaller than requested.
package hugepages

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// IsPoolSize reports whether the path is a persistent hugepage pool size knob:
// /proc/sys/vm/nr_hugepages, /proc/sys/vm/nr_hugepages_mempolicy, or one of
// the nr_hugepages files under /sys (global or per NUMA node).
func IsPoolSize(path string) bool {
	switch filepath.Base(path) {
	case "nr_hugepages", "nr_hugepages_mempolicy":
		return true
	default:
		return false
	}
}

// Knob reads and writes the pool size.
type Knob interface {
	Write(value string) error
	Read() (string, error)
}

// FileKnob is a Knob backed by a file under /proc/sys or /sys.
type FileKnob string

// Write implements Knob.
func (k FileKnob) Write(value string) error {
	return os.WriteFile(string(k), []byte(value), 0o644)
}

// Read implements Knob.
func (k FileKnob) Read() (string, error) {
	data, err := os.ReadFile(string(k))

	return string(data), err
}

// Resize sets the pool size to the value, writing it again while the pool keeps growing.
//
// Each interrupted write allocates at least one more page, so the loop terminates;
// if a write doesn't grow the pool, the memory isn't available, and Resize returns an error.
func Resize(knob Knob, value string) error {
	target, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil {
		// not a page count, let the kernel validate it
		return knob.Write(value)
	}

	var previous uint64

	for attempt := 0; ; attempt++ {
		if err = knob.Write(value); err != nil {
			return err
		}

		data, err := knob.Read()
		if err != nil {
			return err
		}

		current, err := strconv.ParseUint(strings.TrimSpace(data), 10, 64)
		if err != nil {
			return fmt.Errorf("error parsing hugepages pool size %q: %w", strings.TrimSpace(data), err)
		}

		// the pool might stay above the target when shrinking it if the pages are in use,
		// the kernel handles that by turning them into surplus pages
		if current >= target {
			return nil
		}

		if attempt > 0 && current <= previous {
			return fmt.Errorf("requested %d hugepages, but only %d could be allocated", target, current)
		}

		previous = current
	}
}
