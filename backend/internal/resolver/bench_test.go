package resolver

import (
	"fmt"
	"testing"
	"time"
)

// smallProject has one program and nine copybooks in a common structure.
func smallProject(int) []Source {
	sources := []Source{parsed("QRPGLESRC/ORDER.sqlrpgle", "**/QCPYSRC/COPY0.*", "copybooks/copy1.rpgleinc", "**/LIB/QCPYSRC/COPY2.*|**/QCPYSRC/COPY2.*", "**/QCPYSRC/NONE.*")}
	for i := range 9 {
		directory := []string{"QCPYSRC", "copybooks", "LIB/QCPYSRC"}[i%3]
		sources = append(sources, parsed(fmt.Sprintf("%s/COPY%d.rpgleinc", directory, i), fmt.Sprintf("**/QCPYSRC/COPY%d.*", (i/3+1)*3)))
	}
	return sources
}

// largeProject has nine programs for each copybook. Each program includes ten
// of them.
func largeProject(count int) []Source {
	var sources []Source
	copybooks := count / 10
	for i := range count {
		if i < copybooks {
			sources = append(sources, parsed(fmt.Sprintf("LIB%d/QCPYSRC/COPY%d.rpgleinc", i%7, i), fmt.Sprintf("**/QCPYSRC/COPY%d.*", i/2)))
			continue
		}
		var directives []string
		for k := range 10 {
			directives = append(directives, fmt.Sprintf("**/LIB%d/QCPYSRC/COPY%d.*|**/QCPYSRC/COPY%[2]d.*", k, (i*k+k)%copybooks))
		}
		sources = append(sources, parsed(fmt.Sprintf("APP%d/QRPGLESRC/PGM%d.rpgle", i%13, i), directives...))
	}
	return sources
}

// chain has files that include the next one. The last one includes the file
// with the given number, if there is one.
func chain(count, last int) []Source {
	var sources []Source
	for i := range count {
		next := i + 1
		if next == count {
			next = last
		}
		sources = append(sources, limited(fmt.Sprintf("src/F%d.rpgle", i), fmt.Sprintf("src/F%d.*", next)))
	}
	return append(sources, parsed("src/START.rpgle", "src/f0.rpgle"))
}

func deepChain(count int) []Source { return chain(count, count) }
func circular(count int) []Source  { return chain(count, 0) }

// manyIncludes has one file with many directives for a few copybooks.
func manyIncludes(count int) []Source {
	var directives []string
	for i := range count {
		directives = append(directives, fmt.Sprintf("**/LIB/QCPYSRC/COPY%d.*|**/QCPYSRC/COPY%[1]d.*", i%100))
	}
	sources := []Source{parsed("ORDER.rpgle", directives...)}
	for i := range 90 {
		sources = append(sources, parsed(fmt.Sprintf("QCPYSRC/COPY%d.rpgleinc", i)))
	}
	return sources
}

// ambiguous has a copybook with the same name in many libraries and a program
// for each of them. Ten programs do not say which one they mean.
func ambiguous(count int) []Source {
	var sources []Source
	for i := range count / 2 {
		sources = append(sources, parsed(fmt.Sprintf("LIB%d/QCPYSRC/COMMON.rpgleinc", i)), parsed(fmt.Sprintf("LIB%d/QRPGLESRC/PGM.rpgle", i), fmt.Sprintf("**/LIB%d/QCPYSRC/COMMON.*|**/QCPYSRC/COMMON.*", i)))
	}
	for i := range 10 {
		sources = append(sources, parsed(fmt.Sprintf("A%d.rpgle", i), "**/NONE/QCPYSRC/COMMON.*|**/QCPYSRC/COMMON.*"))
	}
	return sources
}

// manyDots has names with many dots, which are found under many names.
func manyDots(count int) []Source {
	var sources []Source
	for i := range count / 10 {
		sources = append(sources, parsed(fmt.Sprintf("A.B.C.D.E.F.G.H.I.J%d.rpgle", i), fmt.Sprintf("A.B.C.D.E.F.G.H.I.J%d.*", i+1)))
	}
	return sources
}

var projects = []struct {
	name  string
	build func(count int) []Source
}{
	{"Small", smallProject}, {"Large", largeProject}, {"DeepChain", deepChain}, {"Circular", circular}, {"ManyIncludes", manyIncludes}, {"Ambiguous", ambiguous}, {"ManyDots", manyDots},
}

func BenchmarkResolver(b *testing.B) {
	for _, project := range projects {
		b.Run(project.name, func(b *testing.B) {
			sources := project.build(10000)
			b.ReportAllocs()
			links := 0
			for b.Loop() {
				result, err := ResolveIncludes(sources)
				if err != nil {
					b.Fatal(err)
				}
				links = len(result.Includes)
			}
			b.ReportMetric(float64(links), "links")
		})
	}
}

// TestTimeOfLargeProjects finds projects whose time grows faster than their
// size.
func TestTimeOfLargeProjects(t *testing.T) {
	const factor = 8
	timeOf := func(sources []Source) time.Duration {
		start := time.Now()
		if _, err := ResolveIncludes(sources); err != nil {
			t.Fatal(err)
		}
		return time.Since(start)
	}
	for _, project := range projects {
		small, large := project.build(5000), project.build(5000*factor)
		// Other work of the computer can make a run longer, so only the shortest
		// one counts.
		before, after := time.Hour, time.Hour
		grows := true
		for run := 0; run < 5 && grows; run++ {
			before = min(before, timeOf(small))
			after = min(after, timeOf(large))
			// Quadratic growth means 64 times as long. Short times are not exact.
			grows = after > 100*time.Millisecond && after > 3*factor*before
		}
		t.Logf("%-15s %6d files %s", project.name, len(large), after)
		if grows {
			t.Errorf("%s: %s for %d files, but %s for %d files", project.name, before, len(small), after, len(large))
		}
	}
}
