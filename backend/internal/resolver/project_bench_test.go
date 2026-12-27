package resolver

import (
	"fmt"
	"testing"
	"time"

	"legacyscope/internal/model"
)

func smallResolved(int) []Source { return append(smallDatabase(0), smallEntities(0)[1]) }

// usualPrograms has programs of a usual size: each with procedures, variables,
// calls inside of the project and out of it, SQL and a shared copybook.
func usualPrograms(count int) []Source {
	copybook := newFile("copy/common.rpgleinc")
	for i := range 50 {
		copybook.variable(0, fmt.Sprintf("SHARED%d", i), model.VariableKindVariable)
	}
	copybook.prototype("LOG")
	sources := []Source{copybook.Source}
	for i := range count {
		f := newFile(fmt.Sprintf("src/PGM%d.rpgle", i))
		f.include("copy/common.rpgleinc")
		f.programPrototype("NEXT", fmt.Sprintf("PGM%d", (i+1)%count))
		f.programPrototype("OTHER", fmt.Sprintf("EXTERNAL%d", i%100))
		for n := range 5 {
			p := f.procedure(fmt.Sprintf("STEP%d", n))
			for v := range 10 {
				f.variable(p, fmt.Sprintf("FIELD%d", v), model.VariableKindVariable)
			}
			f.call(p, "NEXT")
			f.call(p, "OTHER")
			f.call(p, "UNKNOWN")
			table := []model.NameExpression{literal("", fmt.Sprintf("TABLE%d", (i+n)%200))}
			f.table(model.DependencyReads, table[0])
			for c := range 5 {
				f.column(model.DependencyReads, fmt.Sprintf("COLUMN%d", c), table)
			}
		}
		sources = append(sources, f.Source)
	}
	return sources
}

// manyDependencies has the calls in the opposite order of the report.
func manyDependencies(count int) []Source {
	return perFile(count, func(f declaring, i int) {
		name := fmt.Sprintf("NEXT%d", 99-i%100)
		f.programPrototype(name, fmt.Sprintf("PGM%d", 99-i%100))
		f.call(0, name)
	})
}

func manyDiagnostics(count int) []Source {
	return perFile(count, func(f declaring, i int) {
		f.call(0, fmt.Sprintf("UNKNOWN%d", i))
		location := model.SourceLocation{File: f.Unit.Path, StartLine: 1 + count - i, EndLine: 1 + count - i}
		diagnostic, _ := model.NewDiagnostic(model.DiagnosticUnsupportedSyntax, f.File.ID, &location, "Test.")
		f.Unit.Diagnostics = append(f.Unit.Diagnostics, diagnostic)
	})
}

// sharedCopybooks has programs that all include the same chain of copybooks.
func sharedCopybooks(count int) []Source {
	var sources []Source
	for i := range 100 {
		f := newFile(fmt.Sprintf("copy/C%d.rpgleinc", i))
		f.include(fmt.Sprintf("copy/C%d.rpgleinc", i+1))
		f.prototype(fmt.Sprintf("PROC%d", i))
		sources = append(sources, f.Source)
	}
	sources = append(sources, newFile("copy/C100.rpgleinc").Source)
	for i := range count {
		f := newFile(fmt.Sprintf("PGM%d.rpgle", i))
		f.include("copy/C0.rpgleinc")
		f.call(0, fmt.Sprintf("PROC%d", i%100))
		sources = append(sources, f.Source)
	}
	return sources
}

func emptyProject(int) []Source { return nil }

var resolvedProjects = map[string]struct {
	count int
	build func(count int) []Source
}{
	"Small": {1, smallResolved}, "LargeProject": {1000, usualPrograms}, "ManyDependencies": {100000, manyDependencies}, "ManyDiagnostics": {100000, manyDiagnostics},
	"SharedCopybooks": {1000, sharedCopybooks}, "Empty": {1, emptyProject},
}

func benchmarkResolve(b *testing.B, name string) {
	sources := resolvedProjects[name].build(resolvedProjects[name].count)
	b.ReportAllocs()
	p := &ResolvedProject{}
	for b.Loop() {
		var err error
		if p, err = Resolve(sources, DefaultConfig()); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(len(p.Files)), "files")
	b.ReportMetric(float64(len(p.Dependencies)), "dependencies")
	b.ReportMetric(float64(len(p.Diagnostics)), "diagnostics")
}

func BenchmarkResolveSmall(b *testing.B)            { benchmarkResolve(b, "Small") }
func BenchmarkResolveLargeProject(b *testing.B)     { benchmarkResolve(b, "LargeProject") }
func BenchmarkResolveManyDependencies(b *testing.B) { benchmarkResolve(b, "ManyDependencies") }
func BenchmarkResolveManyDiagnostics(b *testing.B)  { benchmarkResolve(b, "ManyDiagnostics") }
func BenchmarkResolveSharedCopybooks(b *testing.B)  { benchmarkResolve(b, "SharedCopybooks") }
func BenchmarkResolveEmptyProject(b *testing.B)     { benchmarkResolve(b, "Empty") }

// BenchmarkMerge measures only what Resolve adds to its steps.
func BenchmarkMerge(b *testing.B) {
	for _, name := range []string{"LargeProject", "ManyDependencies", "ManyDiagnostics"} {
		b.Run(name, func(b *testing.B) {
			files, entities := builtEntities(b, resolvedProjects[name].build(resolvedProjects[name].count))
			calls, database := ResolveCalls(files, entities, DefaultConfig()), ResolveDatabase(files, entities)
			b.ReportAllocs()
			for b.Loop() {
				p := merge(files, entities, calls, database)
				p.setStatuses()
				p.sort()
				p.number()
			}
		})
	}
}

// TestTimeOfResolve finds projects whose time grows faster than their size.
func TestTimeOfResolve(t *testing.T) {
	const factor = 8
	timeOf := func(sources []Source) time.Duration {
		start := time.Now()
		if _, err := Resolve(sources, DefaultConfig()); err != nil {
			t.Fatal(err)
		}
		return time.Since(start)
	}
	for name, project := range resolvedProjects {
		small, large := project.build(max(1, project.count/4)), project.build(max(1, project.count/4*factor))
		before, after := time.Hour, time.Hour
		grows := true
		for run := 0; run < 5 && grows; run++ {
			before = min(before, timeOf(small))
			after = min(after, timeOf(large))
			// As in TestTimeOfLargeProjects.
			grows = after > 100*time.Millisecond && after > 3*factor*before
		}
		t.Logf("%-17s %s", name, after)
		if grows {
			t.Errorf("%s: %s, but %s for %d times the size", name, before, after, factor)
		}
	}
}

// The projects of the benchmarks must be valid, or the times say nothing.
func TestProjectsOfBenchmarks(t *testing.T) {
	for name, tt := range resolvedProjects {
		p := project(t, tt.build(min(tt.count, 20))...)
		if (len(p.Dependencies) == 0) != (name == "Empty" || name == "ManyDiagnostics") {
			t.Errorf("%s has %d dependencies", name, len(p.Dependencies))
		}
	}
}
