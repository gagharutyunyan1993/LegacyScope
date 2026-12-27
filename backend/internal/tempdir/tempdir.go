// Package tempdir creates temporary directories for tests. Only tests import
// it.
package tempdir

import (
	"os"
	"testing"
	"time"
)

// patience is the time after which the cleanup gives up.
const patience = 5 * time.Second

// New returns a new directory that is removed after the test. On Windows, other
// programs such as a virus scanner can hold a new file for some milliseconds,
// and the directory then counts as not empty although all files are deleted.
// Unlike t.TempDir, the cleanup waits for them, but not forever: a file that the
// test leaves open is an error.
func New(t testing.TB) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "legacyscope")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanUp(t, func() error { return os.RemoveAll(dir) }, patience) })
	return dir
}

// cleanUp calls remove until it succeeds or the time is over, but at least once.
func cleanUp(t testing.TB, remove func() error, patience time.Duration) {
	t.Helper()
	start := time.Now()
	err := remove()
	for err != nil && time.Since(start) < patience {
		time.Sleep(5 * time.Millisecond)
		err = remove()
	}
	if err != nil {
		t.Error(err)
	}
}
