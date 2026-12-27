//go:build performance

package report

import (
	"io"
	"testing"
	"time"

	"legacyscope/internal/measure"
)

// Eight times as much data must not take much more than eight times as long.
func TestPerformanceReport(t *testing.T) {
	limit := func(small time.Duration) time.Duration { return 30*small + time.Millisecond }
	for name, create := range growingResults {
		write := func(size int) func() {
			result := create(size)
			return func() {
				if err := Write(io.Discard, &result); err != nil {
					t.Fatal(err)
				}
			}
		}
		measure.Time(t, name, write(5000), write(40_000), limit)
	}
}
