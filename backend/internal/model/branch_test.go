package model

import "testing"

// Branch 1 contains 2 and 3, and 4 stands next to it.
func TestIsInBranch(t *testing.T) {
	unit := ParsedUnit{Branches: []int{3, 2, 3, 4}}
	for inner, all := range [][]int{{0}, {0, 1}, {0, 1, 2}, {0, 1, 3}, {0, 4}} {
		isAround := map[int]bool{}
		for _, outer := range all {
			isAround[outer] = true
		}
		for outer := range 5 {
			if got := unit.IsInBranch(inner, outer); got != isAround[outer] {
				t.Errorf("branch %d in branch %d: got %t", inner, outer, got)
			}
		}
	}
}
