package main

import (
	"slices"
	"strings"
)

type testPath struct {
	path string
	side int
}

type decision struct {
	path  string
	edges [2]*decision
}
type coverage struct {
	root  *decision
	nodes map[decision]*decision
}

var complete = &decision{}

type memoKey struct {
	node *decision
	test int
}

func (c *coverage) add(tests []testPath, guarded bool) bool {
	slices.SortFunc(tests, func(a, b testPath) int { return strings.Compare(a.path, b.path) })
	if c.nodes == nil {
		c.nodes = map[decision]*decision{}
	}
	memo := map[memoKey]*decision{}
	var merge func(*decision, int) *decision
	merge = func(prev *decision, i int) *decision {
		if i == len(tests) || prev == complete {
			return complete
		}
		key := memoKey{prev, i}
		if seen, ok := memo[key]; ok {
			return seen
		}
		test := tests[i]
		next := decision{test.path, [2]*decision{prev, prev}}
		if prev != nil && prev.path <= test.path {
			next = *prev
		}
		if next.path < test.path {
			for j, edge := range next.edges {
				next.edges[j] = merge(edge, i)
			}
		} else {
			next.edges[test.side] = merge(next.edges[test.side], i+1)
		}
		result := next.edges[0]
		if result != next.edges[1] {
			result = c.nodes[next]
			if result == nil {
				result = &next
				c.nodes[next] = result
			}
		}
		memo[key] = result
		return result
	}
	next := merge(c.root, 0)
	if c.root == next {
		return false
	}
	if !guarded {
		c.root = next
	}
	return true
}
