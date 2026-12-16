// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

/*
Copyright 2017 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Package cpuset is the subset of k8s.io/utils/cpuset that machinery uses.
//
// We want to avoid dependency of machinery on Kubernetes packages.
package cpuset

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// CPUSet is an immutable set of CPU IDs.
type CPUSet struct {
	elems map[int]struct{}
}

// New returns a new CPUSet containing the supplied elements.
func New(cpus ...int) CPUSet {
	s := CPUSet{elems: make(map[int]struct{}, len(cpus))}

	for _, c := range cpus {
		s.elems[c] = struct{}{}
	}

	return s
}

// IsEmpty returns true if there are zero elements in this set.
func (s CPUSet) IsEmpty() bool {
	return len(s.elems) == 0
}

// Contains returns true if the supplied element is present in this set.
func (s CPUSet) Contains(cpu int) bool {
	_, found := s.elems[cpu]

	return found
}

// IsSubsetOf returns true if the supplied set contains all the elements of this set.
func (s CPUSet) IsSubsetOf(s2 CPUSet) bool {
	for cpu := range s.elems {
		if !s2.Contains(cpu) {
			return false
		}
	}

	return true
}

// Union returns a new set with the elements of both sets.
func (s CPUSet) Union(s2 CPUSet) CPUSet {
	r := New()

	maps.Copy(r.elems, s.elems)
	maps.Copy(r.elems, s2.elems)

	return r
}

// Intersection returns a new set with the elements present in both sets.
func (s CPUSet) Intersection(s2 CPUSet) CPUSet {
	return s.filter(s2.Contains)
}

// Difference returns a new set with the elements of this set not present in the supplied set.
func (s CPUSet) Difference(s2 CPUSet) CPUSet {
	return s.filter(func(cpu int) bool { return !s2.Contains(cpu) })
}

func (s CPUSet) filter(predicate func(int) bool) CPUSet {
	r := New()

	for cpu := range s.elems {
		if predicate(cpu) {
			r.elems[cpu] = struct{}{}
		}
	}

	return r
}

// List returns the sorted elements of this set.
func (s CPUSet) List() []int {
	result := slices.AppendSeq(make([]int, 0, len(s.elems)), maps.Keys(s.elems))
	slices.Sort(result)

	return result
}

// String returns the set in canonical Linux CPU list format.
//
// See: http://man7.org/linux/man-pages/man7/cpuset.7.html#FORMATS
func (s CPUSet) String() string {
	elems := s.List()

	var ranges []string

	for i := 0; i < len(elems); {
		start := i

		for i+1 < len(elems) && elems[i+1] == elems[i]+1 {
			i++
		}

		if start == i {
			ranges = append(ranges, strconv.Itoa(elems[i]))
		} else {
			ranges = append(ranges, fmt.Sprintf("%d-%d", elems[start], elems[i]))
		}

		i++
	}

	return strings.Join(ranges, ",")
}

// Parse constructs a new set from a Linux CPU list formatted string.
//
// See: http://man7.org/linux/man-pages/man7/cpuset.7.html#FORMATS
func Parse(s string) (CPUSet, error) {
	result := New()

	if s == "" {
		return result, nil
	}

	for r := range strings.SplitSeq(s, ",") {
		startStr, endStr, isRange := strings.Cut(r, "-")

		start, err := strconv.Atoi(startStr)
		if err != nil {
			return New(), err
		}

		end := start

		if isRange {
			if end, err = strconv.Atoi(endStr); err != nil {
				return New(), err
			}

			if start > end {
				return New(), fmt.Errorf("invalid range %q (%d > %d)", r, start, end)
			}
		}

		for e := start; e <= end; e++ {
			result.elems[e] = struct{}{}
		}
	}

	return result, nil
}
