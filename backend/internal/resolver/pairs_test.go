package resolver

import (
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// The projects in this file have two groups of k copybooks, A0, A1, ... and B0,
// B1, ..., and something for every pair of them. Each copybook declares k names.
// The tables of a pair would contain k names too, so all of them together would
// be much larger than the project. count is the number of the pairs.

const (
	filesOfPair   = "/copy A{i}.rpgleinc\n/copy B{j}.rpgleinc\n"
	copybookPair  = "C{i}Q{j}.rpgleinc"
	procedureHere = "dcl-proc h{j};\nend-proc;\n"
)

// names returns a text for each of the names of a copybook. The formats of this
// file use {i} and {j} for the numbers of the copybooks or of the names.
func names(k int, text string) string {
	return listOf(k, "", func(j int) string { return strings.ReplaceAll(text, "{j}", fmt.Sprint(j)) })
}

func ofPair(text string, i, j int) string {
	return strings.NewReplacer("{i}", fmt.Sprint(i), "{j}", fmt.Sprint(j)).Replace(text)
}

func ofPairs(k int, text string) string {
	return listOf(k*k, "", func(p int) string { return ofPair(text, p/k, p%k) })
}

func side(count int) int { return int(math.Sqrt(float64(count))) }

// pairs returns the copybooks with the given text for each name, and a program.
func pairs(k int, inA, inB, program string) code {
	c := code{"REAL.rpgle": "", "OTHER.rpgle": "", "APP.rpgle": program}
	return c.each(k, "A{i}.rpgleinc", names(k, inA)).each(k, "B{i}.rpgleinc", names(k, inB))
}

// withCopybooks adds a copybook for each pair, and lets the program include it.
func (c code) withCopybooks(k int) code {
	for p := range k * k {
		c.add(ofPair(copybookPair, p/k, p%k), ofPair(filesOfPair, p/k, p%k))
	}
	c["APP.rpgle"] = ofPairs(k, "/copy "+copybookPair+"\n") + c["APP.rpgle"]
	return c
}

// procedureOfPair returns a procedure for each pair.
func procedureOfPair(k int, text string) string {
	return ofPairs(k, "dcl-proc P{i}Q{j};\n"+text+"\nend-proc;\n")
}

func plus(n numbers, others numbers) numbers {
	n = maps.Clone(n)
	for name, count := range others {
		n[name] += count
	}
	return n
}

// unusedProcedures are projects with many procedures in copybooks, and few or
// no calls that could mean one of them (ISSUE-126).
var unusedProcedures = []workload{
	unused("NoCalls", "", func(int) numbers { return nil }),
	unused("ProgramCall", "dcl-pr p extpgm('REAL') end-pr;\np();", func(int) numbers { return numbers{"CALLS": 1} }),
	{"LocalCalls", func(n int) []Source {
		k := side(n)
		return pairs(k, procedureHere, procedureHere, "dcl-proc local;\nend-proc;\n"+names(k, "local();\n")).withCopybooks(k).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3 * side(n) * side(n), "CALLS": side(n)} }},
	{"UnknownNames", func(n int) []Source {
		k := side(n)
		return pairs(k, procedureHere, procedureHere, names(k, "none{j}();\n")).withCopybooks(k).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3 * side(n) * side(n), "UNKNOWN_SYMBOL": side(n)} }},
	{"Arrays", func(n int) []Source {
		k := side(n)
		return pairs(k, procedureHere, procedureHere, "dcl-s list char(1) dim(9);\n"+names(k, "list(1);\n")).withCopybooks(k).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3 * side(n) * side(n), "VARIABLES": 1} }},
	unused("ProcedureCall", "dcl-pr p extproc('H1') end-pr;\np();", func(int) numbers { return numbers{"CALLS": 1} }),
	unused("SymbolicName", "dcl-c target 'H1';\ndcl-pr p extproc(target) end-pr;\np();", func(int) numbers { return numbers{"CALLS": 1, "VARIABLES": 1} }),
	{"SymbolicExport", func(n int) []Source {
		c := pairs(side(n), procedureHere, procedureHere, "dcl-c target 'WORK';\n"+exportOf("target")).withCopybooks(side(n))
		return c.add("USER.rpgle", callOfWork).sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 3 * side(n) * side(n), "CALLS": 1, "VARIABLES": 1}
	}},
	{"AmbiguousExport", func(n int) []Source {
		c := pairs(side(n), procedureHere, procedureHere, exportOf("'WORK'")).withCopybooks(side(n))
		return c.add("SECOND.rpgle", exportOf("'WORK'")).add("USER.rpgle", callOfWork).sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 3 * side(n) * side(n), "CALLS": 2, "AMBIGUOUS_REFERENCE": 1}
	}},
	// The copybooks A form a circle.
	{"Circle", func(n int) []Source {
		k := side(n)
		c := pairs(k, procedureHere, procedureHere, "dcl-pr p extproc('H1') end-pr;\np();").withCopybooks(k)
		return c.each(k, "A{i}.rpgleinc", "/copy A{around}.rpgleinc\n"+names(k, procedureHere)).sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 3*side(n)*side(n) + side(n), "CALLS": 1, "CIRCULAR_INCLUDE": 1}
	}},
	// The program calls everything, but its files need to be searched only once.
	{"AllNames", func(n int) []Source {
		k := side(n)
		return pairs(k, procedureHere, procedureHere, names(k, "h{j}();\n")).withCopybooks(k).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3 * side(n) * side(n), "CALLS": side(n)} }},
	{"LastFile", func(n int) []Source {
		k := side(n)
		c := pairs(k, procedureHere, procedureHere, names(k, "g{j}();\n")).withCopybooks(k)
		return c.add(fmt.Sprintf("B%d.rpgleinc", k-1), names(k, "dcl-proc g{j};\nend-proc;\n")).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3 * side(n) * side(n), "CALLS": side(n)} }},
	{"RandomGraph", func(n int) []Source {
		random := rand.New(rand.NewPCG(uint64(n), 126))
		c := code{"APP.rpgle": "/copy C0.rpgleinc"}
		for i := range n {
			text := fmt.Sprintf("dcl-proc h%d;\nend-proc;\n", i)
			for range 3 {
				if i < n-1 {
					text += fmt.Sprintf("/copy C%d.rpgleinc\n", i+1+random.IntN(n-1-i))
				}
			}
			c.add(fmt.Sprintf("C%d.rpgleinc", i), text)
		}
		return c.sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3*(n-1) + 1} }},
}

const callOfWork = "dcl-pr w extproc('WORK') end-pr;\nw();"

func exportOf(name string) string {
	return "dcl-proc inner export;\ndcl-pi *n extproc(" + name + ") end-pi;\nend-proc;\n"
}

func unused(name, program string, want func(k int) numbers) workload {
	return workload{name, func(n int) []Source {
		return pairs(side(n), procedureHere, procedureHere, program).withCopybooks(side(n)).sources()
	}, func(n int) numbers { return plus(numbers{"INCLUDES": 3 * side(n) * side(n)}, want(side(n))) }}
}

const (
	toReal   = "dcl-pr h{j} extpgm('REAL') end-pr;\n"
	toOther  = "dcl-pr h{j} extpgm('OTHER') end-pr;\n"
	leadsOut = "dcl-pr g{j} extpgm('OTHER') end-pr;\n" // a name that nothing calls
)

// sparseNames are projects in which each of many procedures needs one of the
// many names that its copybooks declare (ISSUE-127).
var sparseNames = []workload{
	sparse("First", toReal, toOther, filesOfPair+"h{j}();", numbers{"CALLS": 1}),
	sparse("Second", leadsOut, toReal, filesOfPair+"h{j}();", numbers{"CALLS": 1}),
	{"Nowhere", func(n int) []Source {
		k := side(n)
		c := pairs(k, leadsOut, leadsOut, procedureOfPair(k, filesOfPair+"h{j}();"))
		return c.add("D.rpgle", names(k, toReal)).sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 2 * side(n) * side(n), "UNKNOWN_SYMBOL": side(n) * side(n)}
	}},
	sparse("OtherOrder", toOther, toReal, "/copy B{j}.rpgleinc\n/copy A{i}.rpgleinc\nh{j}();", numbers{"CALLS": 1}),
	sparse("ArrayFirst", "dcl-s h{j} char(1) dim(2);\n", toOther, filesOfPair+"h{j}(1);", numbers{"VARIABLES": 1}),
	sparse("ConstantFirst", doubtfulHere, toReal, filesOfPair+"h{j}(1);", numbers{"CALLS": 1, "VARIABLES": 1, "SYNTAX_ERROR": 1}),
	sparse("Repeated", toReal, toOther, filesOfPair+strings.Repeat("h{j}();\n", 20), numbers{"CALLS": 20}),
	moreFiles("ThreeFiles", 1),
	moreFiles("TenFiles", 8),
	// Each procedure calls all names, so its answers are worth preparing.
	{"AllNames", func(n int) []Source {
		k := side(n)
		return pairs(k, leadsOut, toReal, parts(k, "dcl-proc P%[1]d;\n/copy A%[1]d.rpgleinc\n/copy B%[1]d.rpgleinc\n"+names(k, "h{j}();\n")+"end-proc;")).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 2 * side(n), "CALLS": side(n) * side(n)} }},
	{"ThroughCopybook", func(n int) []Source {
		k := side(n)
		c := pairs(k, leadsOut, toReal, "").withCopybooks(k)
		return c.add("APP.rpgle", procedureOfPair(k, "/copy "+copybookPair+"\nh{j}();")).sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 3 * side(n) * side(n), "CALLS": side(n) * side(n)}
	}},
	// Every copybook includes one for each of its names.
	{"OwnTrees", func(n int) []Source {
		k := side(n)
		c := pairs(k, "", "", procedureOfPair(k, filesOfPair+"h{j}();"))
		for i := range k {
			c.each(k, fmt.Sprintf("A%dL{i}.rpgleinc", i), strings.ReplaceAll(leadsOut, "{j}", "{i}")).each(k, fmt.Sprintf("B%dL{i}.rpgleinc", i), strings.ReplaceAll(toReal, "{j}", "{i}"))
			c.add(fmt.Sprintf("A%d.rpgleinc", i), parts(k, fmt.Sprintf("/copy A%dL%%d.rpgleinc", i))).add(fmt.Sprintf("B%d.rpgleinc", i), parts(k, fmt.Sprintf("/copy B%dL%%d.rpgleinc", i)))
		}
		return c.sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 4 * side(n) * side(n), "CALLS": side(n) * side(n)}
	}},
	{"CommonTree", func(n int) []Source {
		k := side(n)
		c := pairs(k, "", "", procedureOfPair(k, filesOfPair+"h{j}();")).each(k, "A{i}.rpgleinc", useOfShared+names(k, leadsOut)).each(k, "B{i}.rpgleinc", useOfShared+names(k, leadsOut))
		return c.add("SH.rpgleinc", parts(k, "/copy L%d.rpgleinc")).each(k, "L{i}.rpgleinc", strings.ReplaceAll(toReal, "{j}", "{i}")).sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 2*side(n)*side(n) + 3*side(n), "CALLS": side(n) * side(n)}
	}},
	circleOf("CircleOneDeclaration", func(k int) string { return "" }),
	circleOf("CircleManyDeclarations", func(k int) string { return names(k, toOther) }),
	{"ExternalNames", func(n int) []Source {
		k := side(n)
		return pairs(k, "dcl-proc g{j};\nend-proc;\n", procedureHere, procedureOfPair(k, filesOfPair+"dcl-pr p extproc('H{j}') end-pr;\np();")).sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 2 * side(n) * side(n), "CALLS": side(n) * side(n)}
	}},
	sparse("SameFiles", leadsOut, toReal, "/copy A0.rpgleinc\n/copy B0.rpgleinc\nh{j}();", numbers{"CALLS": 1}),
}

// sparse returns a project with a procedure for each pair. Its two directives
// need not be in the numbers for one pair.
func sparse(name, inA, inB, procedure string, each numbers) workload {
	return workload{name, func(n int) []Source {
		k := max(side(n), 3)
		return pairs(k, inA, inB, procedureOfPair(k, procedure)).sources()
	}, func(n int) numbers {
		want := plus(numbers{"INCLUDES": 2}, each)
		for name := range want {
			want[name] *= side(n) * side(n)
		}
		return want
	}}
}

// moreFiles returns a project in which other copybooks come first.
func moreFiles(name string, count int) workload {
	return workload{name, func(n int) []Source {
		k := side(n)
		return pairs(k, leadsOut, toReal, procedureOfPair(k, parts(count, "/copy X%d.rpgleinc")+filesOfPair+"h{j}();")).each(count, "X{i}.rpgleinc", names(k, leadsOut)).sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": (count + 2) * side(n) * side(n), "CALLS": side(n) * side(n)}
	}}
}

// circleOf returns a project in which the copybooks A form a circle. The first
// one declares the names of the calls, the others contain the given text.
func circleOf(name string, others func(k int) string) workload {
	return workload{name, func(n int) []Source {
		k := side(n)
		c := pairs(k, "", leadsOut, procedureOfPair(k, "/copy B{j}.rpgleinc\n/copy A{i}.rpgleinc\nh{j}();"))
		c.each(k, "A{i}.rpgleinc", "/copy A{around}.rpgleinc\n"+others(k))
		return c.add("A0.rpgleinc", "/copy A1.rpgleinc\n"+names(k, toReal)).sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 2*side(n)*side(n) + side(n), "CALLS": side(n) * side(n), "CIRCULAR_INCLUDE": 1}
	}}
}

// sparseFileNames are the same for the constants that name a file.
var sparseFileNames = []workload{
	fileNames("First", nameOfTable, nameOfOther),
	fileNames("Second", "dcl-c g{j} 'NONE';\n", nameOfTable),
}

const (
	nameOfTable = "dcl-c h{j} 'T{j}';\n"
	nameOfOther = "dcl-c h{j} 'OTHER';\n"
)

func fileNames(name, inA, inB string) workload {
	// Without extdesc, the name of the file itself is a reference as well.
	return workload{name, func(n int) []Source {
		k := side(n)
		return pairs(k, inA, inB, procedureOfPair(k, filesOfPair+"dcl-f f disk extfile(h{j});")).sources()
	}, func(n int) numbers {
		count := side(n) * side(n)
		return numbers{"INCLUDES": 2 * count, "REFERENCES": 2 * count, "UNSUPPORTED_NATIVE_IO": count, "VARIABLES": 2 * count}
	}}
}

// pairsOfConstants are projects in which the copybooks A contain constants that
// can be calls. The prototypes are in the copybooks B (ISSUE-128).
var pairsOfConstants = []workload{
	{"InCopybooks", func(n int) []Source {
		k := side(n)
		return pairs(k, doubtfulHere, toReal, "").withCopybooks(k).sources()
	}, func(n int) numbers {
		count := side(n) * side(n)
		return numbers{"INCLUDES": 3 * count, "VARIABLES": count, "SYNTAX_ERROR": count}
	}},
	sparse("InProcedures", doubtfulHere, toReal, filesOfPair, numbers{"VARIABLES": 1, "SYNTAX_ERROR": 1}),
	// An array comes first, so nobody can call the names.
	{"BehindArrays", func(n int) []Source {
		k := side(n)
		c := pairs(k, doubtfulHere, toReal, "").withCopybooks(k).add("D.rpgleinc", names(k, "dcl-s h{j} char(1) dim(2);\n"))
		for p := range k * k {
			path := ofPair(copybookPair, p/k, p%k)
			c[path] = "/copy D.rpgleinc\n" + c[path]
		}
		return c.sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 4 * side(n) * side(n), "VARIABLES": side(n)*side(n) + side(n)}
	}},
	{"OnePrototype", func(n int) []Source {
		k := side(n)
		return pairs(k, doubtfulHere, doubtfulHere, "dcl-pr h1 extpgm('REAL') end-pr;").withCopybooks(k).sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 3 * side(n) * side(n), "VARIABLES": 2 * side(n) * side(n), "SYNTAX_ERROR": 2 * side(n)}
	}},
}

const doubtfulHere = "dcl-c\n  h{j} (1);\n"

func TestPairsOfConstants(t *testing.T) { checkWorkloads(t, pairsOfConstants) }

func TestUnusedProcedures(t *testing.T) { checkWorkloads(t, unusedProcedures) }

// ISSUE-126: only a call of a procedure behind a prototype needs to know which
// file with such a procedure is the nearest one.
func TestProceduresAreNotSearched(t *testing.T) {
	needed := map[string]bool{"ProcedureCall": true, "SymbolicName": true, "Circle": true}
	for _, w := range unusedProcedures {
		files, entities := builtEntities(t, w.build(25))
		r := newCallResolver(files, entities, DefaultConfig())
		for i, reading := range files.Readings {
			r.resolveCalls(i, reading.Unit.References)
		}
		if walks, answers := r.modules.work(); (walks+answers > 0) != needed[w.name] {
			t.Errorf("%s: got %d and %d steps, want some: %t", w.name, walks, answers, needed[w.name])
		}
	}
}

func TestSparseFileNames(t *testing.T) {
	checkWorkloads(t, sparseFileNames)
	for _, w := range sparseFileNames {
		for _, d := range project(t, w.build(25)...).Dependencies {
			_, name, _ := strings.Cut(d.Source, "Q")
			if d.Type == model.DependencyReferences && d.Target != "table:F" && d.Target != "table:T"+name {
				t.Errorf("%s: %s refers to %s", w.name, d.Source, d.Target)
			}
		}
	}
}

func TestSparseNames(t *testing.T) {
	checkWorkloads(t, sparseNames)
	for _, w := range sparseNames {
		wrong := "program:OTHER"
		if w.name == "CircleManyDeclarations" {
			wrong = "program:REAL" // except for the procedures that begin with A0
		}
		for _, d := range project(t, w.build(25)...).Dependencies {
			isFirst := wrong == "program:REAL" && strings.Contains(d.Source, ".P0Q")
			if d.Type == model.DependencyCalls && (d.Target == wrong) != isFirst {
				t.Errorf("%s: %s calls %s", w.name, d.Source, d.Target)
			}
		}
	}
}

func BenchmarkPairs(b *testing.B) {
	for _, control := range []workload{unusedProcedures[0], sparseNames[0], pairsOfConstants[0]} {
		for _, k := range []int{16, 32, 64, 96, 128} {
			sources := control.build(k * k)
			for _, stage := range stages {
				b.Run(fmt.Sprintf("%s/%s/%d", control.name, stage.name, k), func(b *testing.B) {
					run := stage.prepare(b, sources)
					b.ReportAllocs()
					for b.Loop() {
						run()
					}
				})
			}
		}
	}
}
