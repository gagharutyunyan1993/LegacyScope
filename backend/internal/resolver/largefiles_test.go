package resolver

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// The projects in this file have one or two copybooks with n names each, and
// procedures that need one or a few of them (ISSUE-129). Answers for all names
// of such a copybook are a lot of work for a search that ends in the first file.

const (
	bigFile     = "/copy BIG.rpgleinc\n"
	secondFile  = "/copy SECOND.rpgleinc\n"
	proceduresN = 3 // for each name
)

// takingTurns returns procedures with the given text. {j} is the number of one
// of the names. All of them take turns.
func takingTurns(count, names int, text string) string {
	return listOf(count, "", func(p int) string {
		return fmt.Sprintf("dcl-proc P%d;\n%s\nend-proc;\n", p, strings.ReplaceAll(text, "{j}", fmt.Sprint(p%names)))
	})
}

// large returns a project with these texts for each name, and with the same text
// for each procedure.
func large(name, inBig, inSecond, procedure string, each numbers) workload {
	return workload{name, func(n int) []Source {
		c := code{"REAL.rpgle": "", "OTHER.rpgle": "", "BIG.rpgleinc": names(n, inBig), "SECOND.rpgleinc": names(n, inSecond)}
		return c.add("APP.rpgle", takingTurns(proceduresN*n, n, procedure)).sources()
	}, func(n int) numbers {
		want := numbers{}
		for name, count := range each {
			want[name] = proceduresN * n * count
		}
		return want
	}}
}

var largeFiles = []workload{
	large("OwnNames", toReal, "", bigFile+"h{j}();", numbers{"INCLUDES": 1, "CALLS": 1}),
	// The file with the procedures also includes many others.
	{"ExternalNames", func(n int) []Source {
		c := code{"BIG.rpgleinc": parts(n, "/copy E%d.rpgleinc") + names(n, procedureHere)}.each(n, "E{i}.rpgleinc", "")
		return c.add("APP.rpgle", takingTurns(26, 1, bigFile+"dcl-pr p extproc('H{j}') end-pr;\np();")).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": n + 26, "CALLS": 26} }},
	large("OneName", toReal, "", bigFile+"h0();", numbers{"INCLUDES": 1, "CALLS": 1}),
	{"LastName", func(n int) []Source {
		return code{"REAL.rpgle": "", "BIG.rpgleinc": names(n, toReal)}.add("APP.rpgle", takingTurns(proceduresN*n, n, bigFile+fmt.Sprintf("h%d();", n-1))).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": proceduresN * n, "CALLS": proceduresN * n} }},
	{"FewProcedures", func(n int) []Source {
		return code{"REAL.rpgle": "", "BIG.rpgleinc": names(n, toReal)}.add("APP.rpgle", takingTurns(3, n, bigFile+"h{j}();")).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3, "CALLS": 3} }},
	// The names are only declared in a file that the procedures do not include.
	{"Missing", func(n int) []Source {
		c := code{"REAL.rpgle": "", "OTHER.rpgle": "", "BIG.rpgleinc": names(n, leadsOut), "ELSEWHERE.rpgleinc": names(n, toReal)}
		return c.add("APP.rpgle", takingTurns(proceduresN*n, n, bigFile+"h{j}();")).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": proceduresN * n, "UNKNOWN_SYMBOL": proceduresN * n} }},
	large("LastFile", leadsOut, toReal, bigFile+secondFile+"h{j}();", numbers{"INCLUDES": 2, "CALLS": 1}),
	large("Repeated", toReal, "", bigFile+strings.Repeat("h{j}();\n", 5), numbers{"INCLUDES": 1, "CALLS": 5}),
	// Half of the names are in both copybooks. The first one decides.
	{"Overlapping", func(n int) []Source {
		c := code{"REAL.rpgle": "", "OTHER.rpgle": "", "BIG.rpgleinc": names(n, toReal)}
		c.add("SECOND.rpgleinc", listOf(n, "", func(j int) string { return strings.ReplaceAll(toOther, "{j}", fmt.Sprint(n/2+j)) }))
		return c.add("APP.rpgle", takingTurns(proceduresN*n, n/2+n, bigFile+secondFile+"h{j}();")).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 2 * proceduresN * n, "CALLS": proceduresN * n} }},
	large("Disjoint", toReal, leadsOut, bigFile+secondFile+"h{j}();\ng{j}();", numbers{"INCLUDES": 2, "CALLS": 2}),
	inCircle("CircleSameNames", toOther, "h{j}();", 1),
	inCircle("CircleOtherNames", leadsOut, "h{j}();\ng{j}();", 2),
	{"SymbolicNames", func(n int) []Source {
		c := code{"REAL.rpgle": "", "BIG.rpgleinc": names(n, "dcl-c h{j} 'REAL';\n")}
		return c.add("APP.rpgle", takingTurns(proceduresN*n, n, bigFile+"dcl-pr p extpgm(h{j}) end-pr;\np();")).sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": proceduresN * n, "CALLS": proceduresN * n, "VARIABLES": n}
	}},
	// The procedures reach the same two copybooks through sixteen others.
	{"ManyWays", func(n int) []Source {
		c := code{"REAL.rpgle": "", "OTHER.rpgle": "", "BIG.rpgleinc": names(n, toReal), "SECOND.rpgleinc": names(n, toOther)}
		c.each(16, "W{i}.rpgleinc", bigFile+secondFile+"dcl-pr h{i} extpgm('REAL') end-pr;\n")
		return c.add("APP.rpgle", listOf(proceduresN*n, "", func(p int) string {
			return fmt.Sprintf("dcl-proc P%d;\n/copy W%d.rpgleinc\nh%d();\nend-proc;\n", p, p%16, p%n)
		})).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 32 + proceduresN*n, "CALLS": proceduresN * n} }},
}

// inCircle returns a project in which the two copybooks include each other.
// Procedures begin with one or the other.
func inCircle(name, inSecond, calls string, count int) workload {
	return workload{name, func(n int) []Source {
		c := code{"REAL.rpgle": "", "OTHER.rpgle": "", "BIG.rpgleinc": secondFile + names(n, toReal), "SECOND.rpgleinc": bigFile + names(n, inSecond)}
		return c.add("APP.rpgle", listOf(proceduresN*n, "", func(p int) string {
			return fmt.Sprintf("dcl-proc P%d;\n%s%s\nend-proc;\n", p, [2]string{bigFile, secondFile}[p%2], strings.ReplaceAll(calls, "{j}", fmt.Sprint(p%n)))
		})).sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 2 + proceduresN*n, "CALLS": count * proceduresN * n, "CIRCULAR_INCLUDE": 1}
	}}
}

// largeFileNames is the same for the constants that name a file.
var largeFileNames = []workload{
	{"Constants", func(n int) []Source {
		return code{"BIG.rpgleinc": names(n, nameOfTable)}.add("APP.rpgle", takingTurns(proceduresN*n, n, bigFile+"dcl-f f disk extfile(h{j});")).sources()
	}, func(n int) numbers {
		// Without extdesc, the name of the file itself is a reference as well.
		return numbers{"INCLUDES": proceduresN * n, "REFERENCES": 2 * proceduresN * n, "UNSUPPORTED_NATIVE_IO": proceduresN * n, "VARIABLES": n}
	}},
}

func TestLargeFiles(t *testing.T) {
	checkWorkloads(t, largeFiles)
	checkWorkloads(t, largeFileNames)
	const n = 20
	for _, w := range largeFiles {
		for _, d := range project(t, w.build(n)...).Dependencies {
			if d.Type != model.DependencyCalls {
				continue
			}
			var p int
			if _, err := fmt.Sscanf(d.Source, "procedure:APP.P%d", &p); err != nil {
				t.Fatalf("%s: %s calls %s", w.name, d.Source, d.Target)
			}
			want := "program:REAL"
			switch w.name {
			case "ExternalNames":
				want = "procedure:@BIG.rpgleinc:H0"
			case "Overlapping":
				if p%(n+n/2) >= n {
					want = "program:OTHER"
				}
			case "CircleSameNames":
				if p%2 == 1 {
					want = "program:OTHER"
				}
			case "Disjoint", "CircleOtherNames": // both
				continue
			}
			if d.Target != want {
				t.Errorf("%s: %s calls %s, want %s", w.name, d.Source, d.Target, want)
			}
		}
	}
}

// All ways find the same constants for the names of files, with bounded work.
func TestWaysOfFileNames(t *testing.T) {
	for _, w := range slices.Concat(largeFileNames, sparseFileNames) {
		for _, count := range []int{1, 32, 1024} {
			files, entities := builtEntities(t, w.build(count))
			var work [3]int
			var want []*symbol
			for i, way := range ways {
				l := newLookup(entities.symbols, namesOfFiles(files))
				way.choose(l.nearest)
				var got []*symbol
				for n, reading := range files.Readings {
					for _, reference := range reading.Unit.References {
						if reference.TargetKind == model.TargetTable && reference.Name.Kind == model.NameSymbol {
							s, _ := l.find(l.scopes[n][reference.Owner], firstPart(reference.Name.Text))
							got = append(got, s)
						}
					}
				}
				walks, answers := l.nearest.work()
				if work[i] = walks + answers; i == 0 {
					want = got
				} else if !slices.Equal(got, want) {
					t.Errorf("%s with %d names: %s alone finds something else", w.name, count, way.name)
				}
			}
			if len(want) == 0 || slices.Contains(want, nil) {
				t.Errorf("%s with %d names: a constant is missing", w.name, count)
			}
			if both, best := work[0], min(work[1], work[2]); both > 9*best/4+500 {
				t.Errorf("%s with %d names: %d steps, but only %d with walks and %d with prepared answers", w.name, count, both, work[1], work[2])
			}
		}
	}
}

// randomLargeFiles returns a few files that include each other at random, each
// with up to 400 names. Any of them can also be the only one of its kind.
func randomLargeFiles(random *rand.Rand) []Source {
	c := code{"REAL.rpgle": "", "OTHER.rpgle": ""}
	count, all := 1+random.IntN(8), 1+random.IntN(600)
	include := func(most int) string {
		return listOf(random.IntN(most+1), "", func(int) string { return fmt.Sprintf("/copy C%d.rpgleinc\n", random.IntN(count)) })
	}
	for i := range count {
		text := include(3)
		for _, name := range random.Perm(all)[:random.IntN(min(all, 400)+1)] {
			text += ofPair([2]string{toReal, toOther}[random.IntN(2)], 0, name)
		}
		c.add(fmt.Sprintf("C%d.rpgleinc", i), text)
	}
	c.add("APP.rpgle", include(2)+listOf(random.IntN(200), "", func(p int) string {
		calls := listOf(1+random.IntN(3), "", func(int) string { return fmt.Sprintf("h%d();\n", random.IntN(all)) })
		return fmt.Sprintf("dcl-proc P%d;\n%s%send-proc;\n", p, include(3), calls)
	}))
	return c.sources()
}

// BenchmarkLargeFiles also shows the steps of both ways and the nodes of tables.
func BenchmarkLargeFiles(b *testing.B) {
	for _, w := range largeFiles[:2] {
		for _, n := range []int{32, 128, 1024, 4096, 16384} {
			files, entities := builtEntities(b, w.build(n))
			for _, way := range ways {
				b.Run(fmt.Sprintf("%s/%s/%d", w.name, way.name, n), func(b *testing.B) {
					var r *callResolver
					b.ReportAllocs()
					for b.Loop() {
						r = newCallResolver(files, entities, DefaultConfig())
						way.choose(r.nearest)
						way.choose(r.modules)
						for i, reading := range files.Readings {
							r.resolveCalls(i, reading.Unit.References)
						}
					}
					walks, answers, nodes := 0, 0, 0
					for _, n := range []*nearest{r.nearest, r.modules} {
						w, a := n.work()
						walks, answers = walks+w, answers+a
						if n.answers.parts != nil {
							nodes += n.answers.first.nodes + n.answers.either.nodes
						}
					}
					b.ReportMetric(float64(walks), "walk-steps")
					b.ReportMetric(float64(answers), "answer-steps")
					b.ReportMetric(float64(nodes), "nodes")
				})
			}
		}
	}
}
