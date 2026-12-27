//go:build performance

package sql

import (
	"testing"

	"legacyscope/internal/measure"
)

func TestPerformanceRepetitions(t *testing.T) {
	const factor = 8
	small, large := repetitions(50<<10), repetitions(factor*50<<10)
	for name, text := range large {
		measure.TimeGrowth(t, name, factor, func() { Parse(small[name], testLocation, nil) }, func() { Parse(text, testLocation, nil) })
	}
}
