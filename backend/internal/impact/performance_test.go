//go:build performance

package impact

import (
	"testing"

	"legacyscope/internal/measure"
)

// The chains are longer than in the benchmarks, because the result, which has
// to be quadratic, is not built.
func TestPerformanceSearch(t *testing.T) {
	const factor = 8
	search := func(name string, size int) func() {
		g, target := shape(t, name, size)
		begin, err := startOf(g, target)
		if err != nil {
			t.Fatal(err)
		}
		return func() { newSearch(g, begin).run() }
	}
	for name := range shapes {
		size := max(shapes[name].size, 50000)
		if name == "ManyPaths" {
			size = 50000 // the project of the benchmark is larger
		}
		measure.TimeGrowth(t, name, factor, search(name, size/factor), search(name, size))
	}
}
