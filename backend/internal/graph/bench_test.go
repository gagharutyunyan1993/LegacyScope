package graph

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"legacyscope/internal/model"
)

// project returns a project with the given numbers of entities and
// dependencies. A tenth of the entities are programs, and just as many are
// procedures. The rest are variables, tables and columns. The numbers of the
// dependencies are mixed, so that they have to be sorted.
func project(nodes, edges int) Input {
	in := Input{Files: []model.SourceFile{{ID: "file:A.rpgle", Path: "A.rpgle", Role: new(model.SourceRoleProgramSource), Status: model.SourceStatusParsed}}}
	programs := max(1, nodes/10)
	for i := range programs {
		in.Programs = append(in.Programs, model.Program{ID: fmt.Sprintf("program:P%d", i), FileID: new("file:A.rpgle")})
		in.Procedures = append(in.Procedures, model.Procedure{ID: fmt.Sprintf("procedure:P%d.MAIN", i), OwnerID: new(in.Programs[i].ID)})
	}
	tables := max(1, programs/10)
	for i := range tables {
		in.Tables = append(in.Tables, model.DatabaseTable{ID: fmt.Sprintf("table:T%d", i)})
	}
	for i := range programs {
		in.Columns = append(in.Columns, model.DatabaseColumn{ID: fmt.Sprintf("column:T%d.C%d", i%tables, i), TableID: in.Tables[i%tables].ID})
	}
	for i := len(nodesOf(in)); i < nodes; i++ {
		in.Variables = append(in.Variables, model.Variable{ID: fmt.Sprintf("variable:P%d.V%d", i%programs, i), OwnerID: in.Programs[i%programs].ID})
	}
	for i := range edges {
		d := dependency(1+int(int64(i)*7919%int64(edges)), in.Procedures[i%programs].ID, in.Programs[(i*31+1)%programs].ID)
		switch i % 3 {
		case 1:
			d.Type, d.Target = model.DependencyReads, in.Tables[i%tables].ID
		case 2:
			d.Type, d.Target = model.DependencyUpdates, in.Columns[(i*17)%programs].ID
		}
		in.Dependencies = append(in.Dependencies, d)
	}
	return in
}

func dependency(number int, source, target string) model.Dependency {
	return model.Dependency{ID: model.DependencyID(number), Source: source, Target: target, Type: model.DependencyCalls, Resolution: model.ResolutionExact,
		Evidence: model.SourceLocation{File: "A.rpgle", StartLine: number, EndLine: number}}
}

func smallProject(int) Input       { return project(30, 50) }
func largeProject(size int) Input  { return project(size/5, size) }
func manyEdges(size int) Input     { return project(1000, size) }
func isolatedNodes(size int) Input { return project(size, 0) }
func nestedVariables(size int) Input { // each one contains the next one
	in := project(1, 0)
	owner := in.Programs[0].ID
	for i := range size {
		in.Variables = append(in.Variables, model.Variable{ID: fmt.Sprintf("variable:%d", size-i), OwnerID: owner})
		owner = in.Variables[i].ID
	}
	return in
}

// parallelEdges has only dependencies between the same two programs.
func parallelEdges(size int) Input {
	in := project(20, 0)
	for i := range size {
		in.Dependencies = append(in.Dependencies, dependency(size-i, in.Programs[0].ID, in.Programs[1].ID))
	}
	return in
}

var shapes = map[string]struct {
	size  int
	build func(size int) Input
}{
	"Small": {1, smallProject}, "Large": {500000, largeProject}, "ManyEdges": {500000, manyEdges}, "ParallelEdges": {500000, parallelEdges},
	"IsolatedNodes": {100000, isolatedNodes}, "NestedVariables": {100000, nestedVariables},
}

func benchmarkBuild(b *testing.B, name string) {
	in := shapes[name].build(shapes[name].size)
	b.ReportAllocs()
	var g *Graph
	for b.Loop() {
		g = build(b, in)
	}
	b.ReportMetric(float64(g.NodeCount()), "nodes")
	b.ReportMetric(float64(g.EdgeCount()), "edges")
}

func BenchmarkBuildSmall(b *testing.B)         { benchmarkBuild(b, "Small") }
func BenchmarkBuildLarge(b *testing.B)         { benchmarkBuild(b, "Large") }
func BenchmarkBuildManyEdges(b *testing.B)     { benchmarkBuild(b, "ManyEdges") }
func BenchmarkBuildParallelEdges(b *testing.B) { benchmarkBuild(b, "ParallelEdges") }
func BenchmarkBuildIsolatedNodes(b *testing.B) { benchmarkBuild(b, "IsolatedNodes") }

// benchmarkLookup asks a small and a large graph for one entity after the
// other. The time for one question must not depend on the size of the graph.
func benchmarkLookup(b *testing.B, ids func(Input) []string, ask func(*Graph, string) int) {
	for _, size := range []int{5000, 500000} {
		b.Run(fmt.Sprintf("edges=%d", size), func(b *testing.B) {
			in := largeProject(size)
			g, all := build(b, in), ids(in)
			b.ReportAllocs()
			i, found := 0, 0
			for b.Loop() {
				found += ask(g, all[i%len(all)])
				i += 7919
			}
			b.ReportMetric(float64(found)/float64(b.N), "found/op")
		})
	}
}

func BenchmarkLookupNode(b *testing.B) {
	benchmarkLookup(b, nodesOf, func(g *Graph, id string) int {
		_, ok := g.Node(id)
		return map[bool]int{true: 1}[ok]
	})
}

func BenchmarkLookupDependency(b *testing.B) {
	benchmarkLookup(b, func(in Input) []string {
		var all []string
		for _, d := range in.Dependencies {
			all = append(all, d.ID)
		}
		return all
	}, func(g *Graph, id string) int {
		_, ok := g.Dependency(id)
		return map[bool]int{true: 1}[ok]
	})
}

func programsOf(in Input) []string {
	var all []string
	for _, p := range in.Programs {
		all = append(all, p.ID)
	}
	return all
}

func proceduresOf(in Input) []string {
	var all []string
	for _, p := range in.Procedures {
		all = append(all, p.ID)
	}
	return all
}

func BenchmarkIncoming(b *testing.B) {
	benchmarkLookup(b, programsOf, func(g *Graph, id string) int { return len(g.Incoming(id)) })
}

func BenchmarkOutgoing(b *testing.B) {
	benchmarkLookup(b, proceduresOf, func(g *Graph, id string) int { return len(g.Outgoing(id)) })
}

// manyMembers has a program with procedures and a table with columns.
func manyMembers(count int) Input {
	in := project(1, 0)
	in.Procedures, in.Columns = nil, nil
	for i := range count {
		in.Procedures = append(in.Procedures, model.Procedure{ID: fmt.Sprintf("procedure:%d", i), OwnerID: new(in.Programs[0].ID)})
		in.Columns = append(in.Columns, model.DatabaseColumn{ID: fmt.Sprintf("column:%d", i), TableID: in.Tables[0].ID})
	}
	return in
}

// BenchmarkOtherMembers asks for members that such an owner cannot have.
func BenchmarkOtherMembers(b *testing.B) {
	for _, count := range []int{1000, 10000, 100000} {
		in := manyMembers(count)
		g := build(b, in)
		b.Run(fmt.Sprintf("Columns/members=%d", count), func(b *testing.B) {
			for b.Loop() {
				g.Columns(in.Programs[0].ID)
			}
		})
		b.Run(fmt.Sprintf("Procedures/members=%d", count), func(b *testing.B) {
			for b.Loop() {
				g.Procedures(in.Tables[0].ID)
			}
		})
	}
}

// The time of an empty answer must not depend on the number of other members.
// Going through all of them takes hundreds of milliseconds here.
func TestTimeOfOtherMembers(t *testing.T) {
	in := manyMembers(100000)
	g := build(t, in)
	if len(g.Procedures(in.Programs[0].ID)) != 100000 || len(g.Columns(in.Tables[0].ID)) != 100000 {
		t.Fatal("the members are missing")
	}
	best := time.Hour
	for range 5 {
		start := time.Now()
		for range 1000 {
			if len(g.Columns(in.Programs[0].ID))+len(g.Procedures(in.Tables[0].ID)) != 0 {
				t.Fatal("got members of another kind")
			}
		}
		best = min(best, time.Since(start))
	}
	if best > 50*time.Millisecond {
		t.Errorf("1000 empty answers of each kind take %s", best)
	}
}

// TestTimeOfBuild finds projects whose time grows faster than their size.
func TestTimeOfBuild(t *testing.T) {
	const factor = 8
	timeOf := func(in Input) time.Duration {
		start := time.Now()
		build(t, in)
		return time.Since(start)
	}
	for name, shape := range shapes {
		small, large := shape.build(max(1, shape.size/factor)), shape.build(shape.size)
		before, after := time.Hour, time.Hour
		grows := true
		for run := 0; run < 5 && grows; run++ {
			before = min(before, timeOf(small))
			after = min(after, timeOf(large))
			// Sorting and the caches of the processor cost more than in proportion.
			grows = after > 100*time.Millisecond && after > 3*factor*before
		}
		t.Logf("%-16s %s", name, after)
		if grows {
			t.Errorf("%s: %s, but %s for %d times the size", name, before, after, factor)
		}
	}
}

// The projects of the benchmarks must have the size that they claim.
func TestShapes(t *testing.T) {
	for name, want := range map[string][2]int{"Small": {30, 50}, "Large": {100000, 500000}, "ManyEdges": {1000, 500000}, "ParallelEdges": {20, 500000}, "IsolatedNodes": {100000, 0}} {
		g := build(t, shapes[name].build(shapes[name].size))
		if got := [2]int{g.NodeCount(), g.EdgeCount()}; got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
	in := project(200, 300)
	slices.SortFunc(in.Dependencies, func(a, b model.Dependency) int { return a.Evidence.StartLine - b.Evidence.StartLine })
	checkGraph(t, build(t, in), in)
}
