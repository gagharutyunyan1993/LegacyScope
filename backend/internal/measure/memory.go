// Package measure checks in tests how much memory and time a function needs.
// Only tests import it. The rules are described in docs/testing.md.
package measure

import (
	"math"
	"runtime"
	"testing"
)

// Allocated returns the size and the number of the heap objects that a function
// allocates, whether they are still in use or not. Unlike the time, this does
// not depend on the speed of the computer or on other processes.
//
// Work in the background of the same process, and pools that the garbage
// collector has emptied, can only add something, so the smallest of several
// runs counts. Tests that call it must not run in parallel with others.
func Allocated(f func()) (bytes, objects uint64) {
	bytes, objects = math.MaxUint64, math.MaxUint64
	for range 3 {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		f()
		runtime.ReadMemStats(&after)
		bytes = min(bytes, after.TotalAlloc-before.TotalAlloc)
		objects = min(objects, after.Mallocs-before.Mallocs)
	}
	return bytes, objects
}

// MemoryGrowth reports an error if the memory grows clearly faster than the
// input, which is factor times as large for the second function.
func MemoryGrowth(t testing.TB, name string, factor int, small, large func()) {
	t.Helper()
	smallBytes, smallObjects := Allocated(small)
	largeBytes, largeObjects := Allocated(large)
	// Lists and maps grow in steps, which can double the memory.
	limit := 2 * uint64(factor)
	t.Logf("%-30s %12d bytes %10d objects, %12d bytes %10d objects", name, smallBytes, smallObjects, largeBytes, largeObjects)
	if largeBytes > limit*smallBytes || largeObjects > limit*smallObjects {
		t.Errorf("%s: %d bytes in %d objects, but %d bytes in %d objects for %d times the size", name, smallBytes, smallObjects, largeBytes, largeObjects, factor)
	}
}
