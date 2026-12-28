//go:build repository

package main

import "testing"

// This test compiles all tests of the repository, so it has a tag of its own: an
// error in any package must not look like an error of the tool. The tool makes the
// same comparison before it tests anything.
func TestAllTargetsOfTheRepositoryAreFound(t *testing.T) {
	t.Chdir("../..")
	targets, err := runner{command: command}.discover(t.Context(), []string{"./..."})
	if err != nil || len(targets) == 0 {
		t.Fatalf("%d targets, error %v", len(targets), err)
	}
	t.Logf("%d targets", len(targets))
}
