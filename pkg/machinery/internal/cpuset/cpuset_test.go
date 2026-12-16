// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package cpuset_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/siderolabs/talos/pkg/machinery/internal/cpuset"
)

func TestIsSubsetOf(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		s1, s2   cpuset.CPUSet
		expected bool
	}{
		{cpuset.New(), cpuset.New(), true},
		{cpuset.New(5), cpuset.New(5), true},
		{cpuset.New(), cpuset.New(1, 2, 3, 4, 5), true},
		{cpuset.New(2, 3), cpuset.New(1, 2, 3, 4, 5), true},
		{cpuset.New(5), cpuset.New(), false},
		{cpuset.New(6), cpuset.New(5), false},
	} {
		assert.Equal(t, test.expected, test.s1.IsSubsetOf(test.s2), "%s in %s", test.s1, test.s2)
	}
}

func TestOperations(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		s1, s2                          cpuset.CPUSet
		union, intersection, difference []int
	}{
		{cpuset.New(), cpuset.New(), []int{}, []int{}, []int{}},
		{cpuset.New(), cpuset.New(5), []int{5}, []int{}, []int{}},
		{cpuset.New(5), cpuset.New(), []int{5}, []int{}, []int{5}},
		{cpuset.New(5), cpuset.New(5), []int{5}, []int{5}, []int{}},
		{cpuset.New(1, 2, 3, 4, 5), cpuset.New(5), []int{1, 2, 3, 4, 5}, []int{5}, []int{1, 2, 3, 4}},
		{cpuset.New(1, 2), cpuset.New(3, 4, 5), []int{1, 2, 3, 4, 5}, []int{}, []int{1, 2}},
		{cpuset.New(1, 2, 3), cpuset.New(3, 4, 5), []int{1, 2, 3, 4, 5}, []int{3}, []int{1, 2}},
	} {
		assert.Equal(t, test.union, test.s1.Union(test.s2).List(), "%s | %s", test.s1, test.s2)
		assert.Equal(t, test.intersection, test.s1.Intersection(test.s2).List(), "%s & %s", test.s1, test.s2)
		assert.Equal(t, test.difference, test.s1.Difference(test.s2).List(), "%s - %s", test.s1, test.s2)
	}
}

func TestOperationsDoNotMutate(t *testing.T) {
	t.Parallel()

	s1, s2 := cpuset.New(1, 2, 3), cpuset.New(3, 4)

	s1.Union(s2)
	s1.Intersection(s2)
	s1.Difference(s2)

	assert.Equal(t, []int{1, 2, 3}, s1.List())
	assert.Equal(t, []int{3, 4}, s2.List())
}

func TestString(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		set      cpuset.CPUSet
		expected string
	}{
		{cpuset.New(), ""},
		{cpuset.New(5), "5"},
		{cpuset.New(5, 4, 3, 2, 1), "1-5"},
		{cpuset.New(1, 2, 3, 5, 6, 8), "1-3,5-6,8"},
	} {
		assert.Equal(t, test.expected, test.set.String())
	}
}

func TestParse(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		list     string
		expected []int
	}{
		{"", []int{}},
		{"5", []int{5}},
		{"1,2,3,4,5", []int{1, 2, 3, 4, 5}},
		{"1-5", []int{1, 2, 3, 4, 5}},
		{"1-2,3-5", []int{1, 2, 3, 4, 5}},
		{"5,4,3,2,1", []int{1, 2, 3, 4, 5}},
		{"3-6,1-5", []int{1, 2, 3, 4, 5, 6}},
		{"3-3,5-5", []int{3, 5}},
	} {
		set, err := cpuset.Parse(test.list)
		require.NoError(t, err, test.list)

		assert.Equal(t, test.expected, set.List(), test.list)
	}

	for _, list := range []string{
		"nonnumeric", "non-numeric", "no,numbers", "0-a", "a-0", "0,a", "a,0", "1-2,a,3-5",
		"0,", "0,,", ",3", ",,3", "0,,3",
		"-1", "1-", "1,2-,3", "1,-2,3", "-1--2", "--1", "1--",
		"3-0", "0--3",
	} {
		set, err := cpuset.Parse(list)
		assert.Error(t, err, "%q parsed as %q", list, set)
	}
}
