package impact

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"legacyscope/internal/graph"
	"legacyscope/internal/model"
)

// lines builds the text of a project; the dependencies get the numbers 1, 2 and
// so on.
type lines struct {
	strings.Builder
	count int
}

func (l *lines) depends(source, target string) {
	l.count++
	fmt.Fprintf(l, "%d %s -> %s\n", l.count, source, target)
}

func smallProject(int) (string, string) {
	return "1 procedure:A.P -> program:T\n2 program:A -> procedure:A.P\n3 program:B -> program:A\n4 program:B -> table:X", "program:T"
}

// largeProject has five times as many dependencies as entities, counting the
// files. All its programs reach the target within a few steps.
func largeProject(size int) (string, string) {
	l, programs := &lines{}, size/10
	for i := range size {
		l.depends(fmt.Sprintf("program:%d", i%programs), fmt.Sprintf("program:%d", int(int64(i)*7919%int64(programs))/(1+i/programs)))
	}
	return l.String(), "program:0"
}

func deepChain(size int) (string, string) {
	l := &lines{}
	for i := range size {
		l.depends(fmt.Sprintf("program:%d", i+1), fmt.Sprintf("program:%d", i))
	}
	return l.String(), "program:0"
}

func wideGraph(size int) (string, string) {
	l := &lines{}
	for i := range size {
		l.depends(fmt.Sprintf("program:%d", size-i), "program:0")
	}
	return l.String(), "program:0"
}

func circular(size int) (string, string) {
	l := &lines{}
	for i := range size {
		l.depends(fmt.Sprintf("program:%d", (i+1)%size), fmt.Sprintf("program:%d", i))
	}
	return l.String(), "program:0"
}

// manyPaths has layers of ten programs that all call each program of the next
// layer, so the number of paths is a power of ten.
func manyPaths(size int) (string, string) {
	l := &lines{}
	for i := range size {
		l.depends(fmt.Sprintf("program:%d", 10+i/10), fmt.Sprintf("program:%d", i/100*10+i%10))
	}
	return l.String(), "program:0"
}

func parallelEdges(size int) (string, string) {
	l := &lines{}
	for range size {
		l.depends("program:A", "program:0")
	}
	return l.String(), "program:0"
}

func allColumns(size int) (string, string) {
	l := &lines{}
	for i := range size {
		all := ""
		if i%2 == 0 {
			all = " *"
		}
		l.depends(fmt.Sprintf("program:%d", i), "table:T"+all)
	}
	return l.String(), "column:T.NEW"
}

func manyProcedures(size int) (string, string) {
	l := &lines{}
	for i := range size {
		l.depends(fmt.Sprintf("procedure:A.P%d", i), "program:0")
		l.depends(fmt.Sprintf("procedure:0.P%d", i), fmt.Sprintf("procedure:A.P%d", size-1-i))
		l.depends("program:B", fmt.Sprintf("procedure:0.P%d", i))
	}
	return l.String(), "program:0"
}

var shapes = map[string]struct {
	size  int
	build func(size int) (project, target string)
}{
	"Small": {1, smallProject}, "Large": {500000, largeProject}, "DeepChain": {2000, deepChain}, "WideGraph": {50000, wideGraph}, "Circular": {2000, circular},
	"ManyPaths": {100000, manyPaths}, "AllColumns": {50000, allColumns}, "ManyProcedures": {10000, manyProcedures}, "ParallelEdges": {10000, parallelEdges},
}

func shape(t testing.TB, name string, size int) (*graph.Graph, string) {
	project, target := shapes[name].build(size)
	return build(t, input(project)), target
}

// benchmarkImpact measures the whole analysis and, separately, the search
// without the result. Together, the paths of a chain are as long as the square
// of its length, but the search does not copy them.
func benchmarkImpact(b *testing.B, name string) {
	g, target := shape(b, name, shapes[name].size)
	begin, err := startOf(g, target)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("search", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			newSearch(g, begin).run()
		}
	})
	b.Run("result", func(b *testing.B) {
		s := newSearch(g, begin)
		s.run()
		b.ReportAllocs()
		for b.Loop() {
			s.items()
		}
	})
	b.Run("analyze", func(b *testing.B) {
		b.ReportAllocs()
		var result *model.ImpactResult
		for b.Loop() {
			result = analyze(b, g, target)
		}
		steps := 0
		for _, item := range result.Items {
			steps += len(item.Path)
		}
		b.ReportMetric(float64(g.NodeCount()), "nodes")
		b.ReportMetric(float64(g.EdgeCount()), "edges")
		b.ReportMetric(float64(len(result.Items)), "items")
		b.ReportMetric(float64(steps), "steps")
	})
}

func BenchmarkImpactSmall(b *testing.B)          { benchmarkImpact(b, "Small") }
func BenchmarkImpactLarge(b *testing.B)          { benchmarkImpact(b, "Large") }
func BenchmarkImpactDeepChain(b *testing.B)      { benchmarkImpact(b, "DeepChain") }
func BenchmarkImpactWideGraph(b *testing.B)      { benchmarkImpact(b, "WideGraph") }
func BenchmarkImpactCircular(b *testing.B)       { benchmarkImpact(b, "Circular") }
func BenchmarkImpactManyPaths(b *testing.B)      { benchmarkImpact(b, "ManyPaths") }
func BenchmarkImpactAllColumns(b *testing.B)     { benchmarkImpact(b, "AllColumns") }
func BenchmarkImpactManyProcedures(b *testing.B) { benchmarkImpact(b, "ManyProcedures") }
func BenchmarkImpactParallelEdges(b *testing.B)  { benchmarkImpact(b, "ParallelEdges") }

// TestTimeOfSearch finds projects for which the time of the search grows
// faster than their size. The chains are longer here, because the result, which
// has to be quadratic, is not built.
func TestTimeOfSearch(t *testing.T) {
	const factor = 8
	timeOf := func(g *graph.Graph, target string) time.Duration {
		begin, err := startOf(g, target)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		newSearch(g, begin).run()
		return time.Since(start)
	}
	for name := range shapes {
		size := max(shapes[name].size, 50000)
		if name == "ManyPaths" {
			size = 50000 // the project of the benchmark is larger
		}
		smallGraph, target := shape(t, name, size/factor)
		largeGraph, _ := shape(t, name, size)
		before, after := time.Hour, time.Hour
		grows := true
		for run := 0; run < 5 && grows; run++ {
			before = min(before, timeOf(smallGraph, target))
			after = min(after, timeOf(largeGraph, target))
			// Sorting and the caches of the processor cost more than in proportion.
			grows = after > 100*time.Millisecond && after > 3*factor*before
		}
		t.Logf("%-15s %s", name, after)
		if grows {
			t.Errorf("%s: %s, but %s for %d times the size", name, before, after, factor)
		}
	}
}

// The projects of the benchmarks must have the size that they claim.
func TestShapes(t *testing.T) {
	for name, want := range map[string][3]int{ // nodes, edges and items
		"Small": {8, 4, 3}, "Large": {100000, 500000, 49999}, "DeepChain": {4002, 2000, 2000}, "WideGraph": {100002, 50000, 50000}, "Circular": {4000, 2000, 1999},
		"ManyPaths": {20020, 100000, 10000}, "AllColumns": {100001, 50000, 25000}, "ManyProcedures": {20006, 30000, 10002}, "ParallelEdges": {4, 10000, 1},
	} {
		g, target := shape(t, name, shapes[name].size)
		if got := [3]int{g.NodeCount(), g.EdgeCount(), len(analyze(t, g, target).Items)}; got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

// The race detector finds out whether an analysis changes the graph.
func TestConcurrentAnalysis(t *testing.T) {
	in, diagnostics := readSample(t, "08-circular-dependencies")
	g := build(t, in)
	targets, _ := targetsOf(in)
	want := map[string]string{}
	for _, target := range targets {
		want[target] = describe(analyze(t, g, target))
	}
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			for range 20 {
				for _, target := range targets {
					if result, err := Analyze(g, diagnostics, target); err != nil || describe(result) != want[target] {
						t.Errorf("%s: another result or error %v", target, err)
					}
				}
			}
		})
	}
	group.Wait()
}
