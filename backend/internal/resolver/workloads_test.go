package resolver

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"weak"

	"legacyscope/internal/measure"
	"legacyscope/internal/model"
)

// workload is a project whose result grows in proportion to its size, although
// many of its parts share the same files, names or tables.
type workload struct {
	name  string
	build func(count int) []Source

	// want returns the expected numbers of the dependencies by type, of the
	// diagnostics by code, and of "VARIABLES" and "COLUMNS".
	want func(count int) numbers
}

type numbers map[string]int

// code contains the text of files by their paths.
type code map[string]string

func (c code) sources() []Source {
	var sources []Source
	for _, path := range slices.Sorted(maps.Keys(c)) {
		sources = append(sources, source(path, c[path]))
	}
	return sources
}

// parts returns a text with the given number of parts. The format can use the
// number of the part several times, with %[1]d.
func parts(count int, format string) string {
	return listOf(count, "", func(i int) string { return fmt.Sprintf(format+"\n", i) })
}

// each adds files. The path and the text are formats like that of parts.
func (c code) each(count int, path, text string) code {
	for i := range count {
		at := strings.NewReplacer("{i}", fmt.Sprint(i), "{next}", fmt.Sprint(i+1), "{around}", fmt.Sprint((i+1)%count), "{10}", fmt.Sprint(i%10), "{3}", fmt.Sprint(i%3)).Replace
		c[at(path)] = at(text)
	}
	return c
}

func (c code) add(path, text string) code {
	c[path] = text
	return c
}

func countsOf(p *ResolvedProject) numbers {
	got := numbers{}
	for _, d := range p.Dependencies {
		got[string(d.Type)]++
	}
	for _, d := range p.Diagnostics {
		got[string(d.Code)]++
	}
	got["VARIABLES"], got["COLUMNS"] = len(p.Variables), len(p.Columns)
	maps.DeleteFunc(got, func(_ string, count int) bool { return count == 0 })
	return got
}

func checkWorkloads(t *testing.T, workloads []workload) {
	t.Helper()
	for _, count := range []int{10, 40} {
		for _, w := range workloads {
			if got, want := countsOf(project(t, w.build(count)...)), w.want(count); !maps.Equal(got, want) {
				t.Errorf("%s with %d parts: got %v, want %v", w.name, count, got, want)
			}
		}
	}
}

const (
	doubtfulConstants = "dcl-c\n  K%d (1);"
	prototypeOfK      = "dcl-pr K{i} extpgm('REAL') end-pr;\n"
	useOfShared       = "/copy SH.rpgleinc\n"
)

// withConstants returns a project with a copybook of constants that can also be
// calls.
func withConstants(count int) code {
	return code{"SH.rpgleinc": parts(count, doubtfulConstants), "REAL.rpgle": ""}
}

// constantTables are projects in which many files share such a copybook, and
// each of them gives a few of its names another meaning (ISSUE-125).
var constantTables = []workload{
	{"Programs", func(n int) []Source {
		return withConstants(n).each(n, "P{i}.rpgle", useOfShared+prototypeOfK).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": n, "SYNTAX_ERROR": n, "VARIABLES": n} }},
	{"Copybooks", func(n int) []Source {
		return withConstants(n).each(n, "C{i}.rpgleinc", useOfShared+prototypeOfK).each(n, "P{i}.rpgle", "/copy C{i}.rpgleinc").sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 2 * n, "SYNTAX_ERROR": n, "VARIABLES": n} }},
	{"Joined", joinedConstants(useOfShared + prototypeOfK), func(n int) numbers { return numbers{"INCLUDES": 2 * n, "SYNTAX_ERROR": n, "VARIABLES": n} }},
	{"JoinedSeveralNames", joinedConstants(useOfShared + prototypeOfK + "dcl-pr K{around} extpgm('REAL') end-pr;\ndcl-pr K{10} extpgm('REAL') end-pr;\n"),
		// In the first ten copybooks, the last prototype repeats the first one.
		func(n int) numbers {
			return numbers{"INCLUDES": 2 * n, "SYNTAX_ERROR": n, "VARIABLES": n, "DUPLICATE_DECLARATION": 10}
		}},
	{"JoinedSameName", joinedConstants(useOfShared + "dcl-pr K1 extpgm('REAL') end-pr;"), func(n int) numbers { return numbers{"INCLUDES": 2 * n, "SYNTAX_ERROR": 1, "VARIABLES": n} }},
	{"JoinedNoPrototype", joinedConstants(useOfShared), func(n int) numbers { return numbers{"INCLUDES": 2 * n, "VARIABLES": n} }},
	{"JoinedUnreachable", func(n int) []Source {
		return append(joinedConstants(useOfShared)(n), source("OTHER.rpgle", parts(n, "dcl-pr K%d extpgm('REAL') end-pr;")))
	}, func(n int) numbers { return numbers{"INCLUDES": 2 * n, "VARIABLES": n} }},
	// Every copybook gives a name to an array. The prototypes come too late.
	{"JoinedArrays", func(n int) []Source {
		c := withConstants(n).each(n, "C{i}.rpgleinc", useOfShared+"dcl-s K{i} char(1) dim(2);")
		return c.add("D.rpgleinc", parts(n, "dcl-pr K%d extpgm('REAL') end-pr;")).add("APP.rpgle", parts(n, "/copy C%d.rpgleinc")+"/copy D.rpgleinc").sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 2*n + 1, "VARIABLES": 2 * n} }},
	// Ten copybooks contain the constants, and every file includes them all.
	{"SeveralShared", func(n int) []Source {
		return severalShared(n).each(n, "P{i}.rpgle", parts(10, "/copy S%d.rpgleinc")+prototypeOfK).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 10 * n, "SYNTAX_ERROR": n, "VARIABLES": n} }},
	{"SeveralSharedInOtherOrder", func(n int) []Source {
		c := severalShared(n)
		for i := range n {
			c[fmt.Sprintf("P%d.rpgle", i)] = listOf(10, "", func(k int) string { return fmt.Sprintf("/copy S%d.rpgleinc\n", (i*(1+k)+k)%10) }) + strings.ReplaceAll(prototypeOfK, "{i}", fmt.Sprint(i))
		}
		return c.sources()
	}, func(n int) numbers {
		// Not every program includes the copybook with its own constant.
		reported := 0
		for i := range n {
			for k := range 10 {
				if (i*(1+k)+k)%10 == i%10 {
					reported++
					break
				}
			}
		}
		return numbers{"INCLUDES": 10 * n, "SYNTAX_ERROR": reported, "VARIABLES": n}
	}},
	// C0 includes D0 and C1, D0 includes C1, too, and so on.
	{"Diamonds", func(n int) []Source {
		c := withConstants(n).each(n, "C{i}.rpgleinc", "/copy D{i}.rpgleinc\n/copy C{next}.rpgleinc").each(n, "D{i}.rpgleinc", "/copy C{next}.rpgleinc\n"+prototypeOfK)
		return c.add(fmt.Sprintf("C%d.rpgleinc", n), useOfShared).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3*n + 1, "SYNTAX_ERROR": n, "VARIABLES": n} }},
	{"Circle", func(n int) []Source {
		return withConstants(n).each(n, "C{i}.rpgleinc", useOfShared+prototypeOfK+"/copy C{around}.rpgleinc").sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 2 * n, "SYNTAX_ERROR": n, "VARIABLES": n, "CIRCULAR_INCLUDE": 1}
	}},
	{"Procedures", func(n int) []Source {
		return withConstants(n).add("APP.rpgle", listOf(n, "", func(i int) string {
			return fmt.Sprintf("dcl-proc P%d;\n/copy SH.rpgleinc\ndcl-pr K%[1]d extpgm('REAL') end-pr;\nend-proc;\n", i)
		})).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": n, "SYNTAX_ERROR": n, "VARIABLES": n} }},
	// The prototypes are in the file around the procedures.
	{"ProceduresInFile", func(n int) []Source {
		c := withConstants(n).each(n, "C{i}.rpgleinc", useOfShared)
		return c.add("APP.rpgle", parts(n, "dcl-pr K%d extpgm('REAL') end-pr;")+parts(n, "dcl-proc P%d;\n/copy C%[1]d.rpgleinc\nend-proc;")).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 2 * n, "SYNTAX_ERROR": n, "VARIABLES": n} }},
	// Each constant contains the name of a program and of a file. Because its
	// value has parentheses, the name is not known.
	{"SymbolicNames", func(n int) []Source {
		c := withConstants(n).each(n, "C{i}.rpgleinc", useOfShared+prototypeOfK).each(n, "P{i}.rpgle", "/copy C{i}.rpgleinc\ndcl-c NAME 'REAL';\ndcl-pr run extpgm(NAME) end-pr;\nrun();\ndcl-ds row extname(K{around}) end-ds;")
		return c.sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 2 * n, "CALLS": n, "SYNTAX_ERROR": n, "VARIABLES": 3 * n, "DYNAMIC_FILE": n}
	}},
	{"ChainBefore", func(n int) []Source {
		c := withConstants(n).each(n, "C{i}.rpgleinc", "/copy C{next}.rpgleinc\n"+prototypeOfK)
		return c.add(fmt.Sprintf("C%d.rpgleinc", n), useOfShared).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": n + 1, "SYNTAX_ERROR": n, "VARIABLES": n} }},
	// The chain ends with a file that includes all copybooks.
	{"ChainAfter", func(n int) []Source {
		c := withConstants(n).each(n, "C{i}.rpgleinc", useOfShared+"dcl-s K{i} char(1) dim(2);").each(n, "A{i}.rpgleinc", "/copy A{next}.rpgleinc\n"+prototypeOfK)
		return c.add(fmt.Sprintf("A%d.rpgleinc", n), parts(n, "/copy C%d.rpgleinc")).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3 * n, "SYNTAX_ERROR": n, "VARIABLES": 2 * n} }},
	{"Depths", func(n int) []Source {
		c := withConstants(n).each(9, "S{i}.rpgleinc", "/copy S{next}.rpgleinc").add("S9.rpgleinc", useOfShared)
		return c.each(n, "C{i}.rpgleinc", "/copy S{10}.rpgleinc\n"+prototypeOfK).add("APP.rpgle", parts(n, "/copy C%d.rpgleinc")).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 2*n + 10, "SYNTAX_ERROR": n, "VARIABLES": n} }},
	// All constants have the same name, and every file adds one.
	{"SameNameInChain", func(n int) []Source {
		c := code{"REAL.rpgle": "", fmt.Sprintf("C%d.rpgleinc", n): ""}.each(n, "C{i}.rpgleinc", "/copy C{next}.rpgleinc\ndcl-c\n  K0 (1);")
		return c.each(n, "P{i}.rpgle", "/copy C{i}.rpgleinc\ndcl-pr K0 extpgm('REAL') end-pr;").sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 2 * n, "SYNTAX_ERROR": n, "VARIABLES": n} }},
}

func joinedConstants(copybook string) func(count int) []Source {
	return func(count int) []Source {
		return withConstants(count).each(count, "C{i}.rpgleinc", copybook).add("APP.rpgle", parts(count, "/copy C%d.rpgleinc")).sources()
	}
}

func severalShared(count int) code {
	c := code{"REAL.rpgle": ""}
	for i := range count {
		c[fmt.Sprintf("S%d.rpgleinc", i%10)] += fmt.Sprintf(doubtfulConstants+"\n", i)
	}
	return c
}

func TestConstantTables(t *testing.T) { checkWorkloads(t, constantTables) }

const prototypeOfHelper = "dcl-pr helper extpgm('REAL') end-pr;"

// sharedTree returns a project with count procedures. Each of them includes a
// copybook of its own, and all of these lead to the same one, which includes
// count others: the leaves, with the given text. Every procedure calls HELPER.
func sharedTree(count int, leaves map[int]string) code {
	c := code{"REAL.rpgle": "", "SH.rpgleinc": parts(count, "/copy L%d.rpgleinc")}
	c.each(count, "C{i}.rpgleinc", useOfShared).each(count, "L{i}.rpgleinc", "")
	for i, text := range leaves {
		c.add(fmt.Sprintf("L%d.rpgleinc", i), text)
	}
	return c.add("APP.rpgle", inProcedures(count, "/copy C%[1]d.rpgleinc\nhelper();"))
}

func inProcedures(count int, text string) string {
	return parts(count, "dcl-proc P%[1]d;\n"+text+"\nend-proc;")
}

func helperAt(at func(count int) int) func(count int) []Source {
	return func(count int) []Source {
		return sharedTree(count, map[int]string{at(count): prototypeOfHelper}).sources()
	}
}

func inTree(calls string) func(count int) numbers {
	return func(count int) numbers { return numbers{"INCLUDES": 3 * count, calls: count} }
}

// includeTrees are projects in which many procedures or programs use names from
// the same tree of copybooks, but do not enter it through the same file
// (ISSUE-034).
var includeTrees = []workload{
	{"AtEnd", helperAt(func(n int) int { return n - 1 }), inTree("CALLS")},
	{"AtStart", helperAt(func(int) int { return 0 }), inTree("CALLS")},
	{"InMiddle", helperAt(func(n int) int { return n / 2 }), inTree("CALLS")},
	{"Missing", func(n int) []Source { return sharedTree(n, nil).sources() }, inTree("UNKNOWN_SYMBOL")},
	{"Unreachable", func(n int) []Source {
		return sharedTree(n, nil).add("OTHER.rpgle", prototypeOfHelper).sources()
	}, inTree("UNKNOWN_SYMBOL")},
	{"Local", func(n int) []Source {
		c := sharedTree(n, map[int]string{n - 1: prototypeOfHelper})
		return c.add("APP.rpgle", inProcedures(n, "/copy C%[1]d.rpgleinc\ndcl-s helper char(1) dim(2);\nhelper(1);\nhelp();")).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3 * n, "VARIABLES": n, "UNKNOWN_SYMBOL": n} }},
	{"ArrayFirst", func(n int) []Source {
		return sharedTree(n, map[int]string{0: "dcl-s helper char(1) dim(2);", n - 1: prototypeOfHelper}).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3 * n, "VARIABLES": 1} }},
	{"ArrayLast", func(n int) []Source {
		return sharedTree(n, map[int]string{0: prototypeOfHelper, n - 1: "dcl-s helper char(1) dim(2);"}).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3 * n, "CALLS": n, "VARIABLES": 1} }},
	{"AmbiguousConstant", func(n int) []Source {
		return sharedTree(n, map[int]string{0: "dcl-c\n  helper (1);", n - 1: prototypeOfHelper}).sources()
	}, func(n int) numbers {
		return numbers{"INCLUDES": 3 * n, "CALLS": n, "VARIABLES": 1, "SYNTAX_ERROR": 1}
	}},
	// Every procedure calls another name.
	{"OwnNames", func(n int) []Source {
		c := sharedTree(n, nil).each(n, "L{i}.rpgleinc", "dcl-pr h{i} extpgm('PGM{i}') end-pr;")
		return c.add("APP.rpgle", inProcedures(n, "/copy C%[1]d.rpgleinc\nh%[1]d();")).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3 * n, "CALLS": n, "UNKNOWN_PROGRAM": n} }},
	{"SeveralNames", func(n int) []Source {
		c := sharedTree(n, map[int]string{n - 1: prototypeOfHelper}).each(n-1, "L{i}.rpgleinc", "dcl-pr h{i} extpgm('REAL') end-pr;")
		return c.add("APP.rpgle", inProcedures(n, "/copy C%[1]d.rpgleinc\nhelper();\nh0();\nh1();\nnone%[1]d();")).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3 * n, "CALLS": 3 * n, "UNKNOWN_SYMBOL": n} }},
	{"Programs", func(n int) []Source {
		c := sharedTree(n, map[int]string{n - 1: prototypeOfHelper}).each(n, "P{i}.rpgle", "/copy C{i}.rpgleinc\nhelper();")
		return c.add("APP.rpgle", "").sources()
	}, inTree("CALLS")},
	{"ProgramsAndProcedures", func(n int) []Source {
		c := sharedTree(n, map[int]string{n - 1: prototypeOfHelper}).each(n, "P{i}.rpgle", "/copy C{i}.rpgleinc\nhelper();")
		return c.sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 4 * n, "CALLS": 2 * n} }},
	// The copybooks of the procedures enter a chain at different places.
	{"Entries", func(n int) []Source {
		c := sharedTree(n, nil).each(n, "L{i}.rpgleinc", "/copy L{next}.rpgleinc").each(n, "C{i}.rpgleinc", "/copy L{i}.rpgleinc")
		delete(c, "SH.rpgleinc")
		return c.add(fmt.Sprintf("L%d.rpgleinc", n), prototypeOfHelper).sources()
	}, inTree("CALLS")},
	{"ChainBefore", func(n int) []Source {
		c := sharedTree(n, map[int]string{n - 1: prototypeOfHelper}).each(n, "S{i}.rpgleinc", "/copy S{next}.rpgleinc")
		return c.each(n, "C{i}.rpgleinc", "/copy S0.rpgleinc").add(fmt.Sprintf("S%d.rpgleinc", n), useOfShared).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 4*n + 1, "CALLS": n} }},
	{"RepeatedIncludes", func(n int) []Source {
		c := sharedTree(n, map[int]string{n - 1: prototypeOfHelper}).each(n, "C{i}.rpgleinc", useOfShared+useOfShared)
		return c.add("SH.rpgleinc", parts(n, "/copy L%[1]d.rpgleinc\n/copy L%[1]d.rpgleinc")).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 5 * n, "CALLS": n} }},
	{"Circle", func(n int) []Source {
		return sharedTree(n, map[int]string{n - 1: prototypeOfHelper, 0: useOfShared, 1: "/copy C0.rpgleinc"}).sources()
	}, func(n int) numbers { return numbers{"INCLUDES": 3*n + 2, "CALLS": n, "CIRCULAR_INCLUDE": 1} }},
	// The files include each other in a ring. Each calls a name that only the
	// one before it declares.
	{"Ring", func(n int) []Source {
		c := code{"REAL.rpgle": ""}.each(n, "P{i}.rpgle", "/copy P{around}.rpgle\ndcl-pr h{around} extpgm('REAL') end-pr;\nh{i}();")
		return c.sources()
	}, func(n int) numbers { return numbers{"INCLUDES": n, "CALLS": n, "CIRCULAR_INCLUDE": 1} }},
	{"DamagedCopybooks", func(n int) []Source {
		c := sharedTree(n, map[int]string{0: "dcl-pr ; end-pr;", 1: "dcl-s helper char(1", n - 1: prototypeOfHelper})
		delete(c, "L2.rpgleinc")
		return append(c.sources(), failed("L2.rpgleinc"))
	}, func(n int) numbers {
		return numbers{"INCLUDES": 3 * n, "CALLS": n, "SYNTAX_ERROR": 2, "INVALID_ENCODING": 1}
	}},
	// The answers for all files of a procedure are joined only once.
	{"OneProcedure", func(n int) []Source {
		c := code{"REAL.rpgle": ""}.each(n, "C{i}.rpgleinc", "dcl-pr h{i} extpgm('REAL') end-pr;")
		return c.add("APP.rpgle", "dcl-proc main;\n"+parts(n, "/copy C%d.rpgleinc")+"\n"+parts(n, "h%d();")+"\nend-proc;").sources()
	}, func(n int) numbers { return numbers{"INCLUDES": n, "CALLS": n} }},
	// The procedures behind the prototypes are in the tree.
	{"ExternalNames", func(n int) []Source {
		c := sharedTree(n, map[int]string{0: "dcl-pr helper extproc('WORK') end-pr;", n - 1: "dcl-proc work;\nend-proc;"})
		return c.sources()
	}, inTree("CALLS")},
}

func TestIncludeTrees(t *testing.T) { checkWorkloads(t, includeTrees) }

const reads = "exec sql select A into :v from "

func ownSchemas(count int) string { return parts(count, "exec sql select * from S%d.T;") }

func onOneLine(count int, statement string) string {
	return listOf(count, " ", func(i int) string { return strings.ReplaceAll(statement, "{i}", fmt.Sprint(i)) }) + "\n"
}

// tablesOfStatements are projects with many statements on one line that name the same
// tables (ISSUE-044). If they were on lines of their own, every one of them would
// have its own dependencies.
var tablesOfStatements = []workload{
	{"OneLine", func(n int) []Source {
		return code{"APP.sqlrpgle": onOneLine(n, reads+"T, U{i};") + ownSchemas(n)}.sources()
	}, func(n int) numbers { return numbers{"READS": 5*n + 2, "AMBIGUOUS_REFERENCE": 2, "COLUMNS": 2*n + 1} }},
	// The candidates are the same, but every statement names one of them as well.
	{"OneLineWithSchemas", func(n int) []Source {
		return code{"APP.sqlrpgle": onOneLine(n, reads+"T, S{i}.T;") + ownSchemas(n)}.sources()
	}, func(n int) numbers { return numbers{"READS": 3*n + 2, "AMBIGUOUS_REFERENCE": 2, "COLUMNS": n + 1} }},
	{"OneLineTwoNames", func(n int) []Source {
		return code{"APP.sqlrpgle": onOneLine(n, reads+"T, V, U{i};") + ownSchemas(n) + strings.ReplaceAll(ownSchemas(n), "T;", "V;")}.sources()
	}, func(n int) numbers { return numbers{"READS": 8*n + 4, "AMBIGUOUS_REFERENCE": 3, "COLUMNS": 3*n + 2} }},
	{"OneLineTwoColumns", func(n int) []Source {
		return code{"APP.sqlrpgle": onOneLine(n, "exec sql select A, B into :v, :w from T, U{i};") + ownSchemas(n)}.sources()
	}, func(n int) numbers { return numbers{"READS": 7*n + 3, "AMBIGUOUS_REFERENCE": 3, "COLUMNS": 4*n + 2} }},
	{"OneLineAllColumns", func(n int) []Source {
		return code{"APP.sqlrpgle": onOneLine(n, "exec sql select * into :v from T, U{i};") + ownSchemas(n)}.sources()
	}, func(n int) numbers { return numbers{"READS": 3*n + 1, "AMBIGUOUS_REFERENCE": 1} }},
	{"OneProcedureEach", func(n int) []Source {
		c := code{"NAMES.rpgle": ownSchemas(10)}.each(n, "P{i}.sqlrpgle", "dcl-proc P;\n"+onOneLine(10, reads+"T, U{i};")+"end-proc;")
		return c.sources()
	}, func(n int) numbers { return numbers{"READS": 42*n + 10, "AMBIGUOUS_REFERENCE": 2 * n, "COLUMNS": 21} }},
}

func TestTablesOfStatements(t *testing.T) { checkWorkloads(t, tablesOfStatements) }

// growingWorkloads says what each group of projects is made for.
var growingWorkloads = []struct {
	name      string
	control   string // the project of the review
	stage     string // where the work could be repeated
	small     int    // size for the check of the memory
	factor    int    // how much larger the larger project is; 16 for pairs, because only then cubic growth is clear
	workloads []workload
}{
	{"constants", "Joined", "BuildEntities", 250, 8, constantTables},
	{"trees", "AtEnd", "ResolveCalls", 500, 8, includeTrees},
	{"statements", "OneLine", "ResolveDatabase", 125, 8, tablesOfStatements},
	{"procedures", "NoCalls", "ResolveCalls", 256, 16, unusedProcedures},
	{"names", "First", "ResolveCalls", 256, 16, sparseNames},
	{"pairs", "InCopybooks", "BuildEntities", 256, 16, pairsOfConstants},
	{"files", "First", "ResolveDatabase", 256, 16, sparseFileNames},
	{"large", "OwnNames", "ResolveCalls", 125, 8, largeFiles},
	{"largeNames", "Constants", "ResolveDatabase", 125, 8, largeFileNames},
}

func (w workload) prepare(t testing.TB, stage string, count int) func() {
	for _, s := range stages {
		if s.name == stage {
			return s.prepare(t, w.build(count))
		}
	}
	t.Fatalf("there is no stage %s", stage)
	return nil
}

func TestMemoryOfWorkloads(t *testing.T) {
	for _, group := range growingWorkloads {
		for _, w := range group.workloads {
			measure.MemoryGrowth(t, group.name+"/"+w.name, group.factor, w.prepare(t, group.stage, group.small), w.prepare(t, group.stage, group.small*group.factor))
		}
	}
}

// The work for the names in a common tree must grow like the project.
func TestWorkOfLookups(t *testing.T) {
	const small, factor = 250, 8
	for _, w := range includeTrees {
		walks, answers := workOfCalls(t, w.build(small), ways[0].choose)
		walksOfLarge, answersOfLarge := workOfCalls(t, w.build(small*factor), ways[0].choose)
		before, after := walks+answers, walksOfLarge+answersOfLarge
		if after > 2*factor*max(before, small) {
			t.Errorf("%s: %d steps, but %d for %d times the size", w.name, before, after, factor)
		}
	}
}

// The order of the files, other analyses at the same time and earlier ones of the
// same project must not matter, and nothing may change the sources.
func TestWorkloadsInAnyOrder(t *testing.T) {
	random := rand.New(rand.NewPCG(9, 9))
	for _, group := range growingWorkloads {
		for _, w := range group.workloads {
			sources := w.build(12)
			before := toJSON(t, sources)
			want := project(t, sources...)
			results := make([]*ResolvedProject, 6)
			var analyses sync.WaitGroup
			for i := range results {
				given := slices.Clone(sources)
				if i > 1 {
					random.Shuffle(len(given), func(a, b int) { given[a], given[b] = given[b], given[a] })
				}
				analyses.Go(func() { results[i], _ = Resolve(given, DefaultConfig()) })
			}
			analyses.Wait()
			for i, got := range results {
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s/%s: analysis %d has another result", group.name, w.name, i)
				}
			}
			if toJSON(t, sources) != before {
				t.Errorf("%s/%s: the sources were changed", group.name, w.name)
			}
		}
	}
}

// Different projects at the same time must not share anything.
func TestDifferentWorkloadsTogether(t *testing.T) {
	type analysis struct {
		name      string
		sources   []Source
		want, got *ResolvedProject
	}
	var all []*analysis
	for _, group := range growingWorkloads {
		for _, w := range group.workloads {
			sources := w.build(30)
			all = append(all, &analysis{group.name + "/" + w.name, sources, project(t, sources...), nil})
		}
	}
	var analyses sync.WaitGroup
	for _, a := range all {
		analyses.Go(func() { a.got, _ = Resolve(a.sources, DefaultConfig()) })
	}
	analyses.Wait()
	for _, a := range all {
		if !reflect.DeepEqual(a.got, a.want) {
			t.Errorf("%s: another result than alone", a.name)
		}
	}
}

// Another program with the same copybook changes nothing for the others.
func TestNewConsumerOfWorkloads(t *testing.T) {
	const added = "ZZ.rpgle"
	for _, w := range constantTables {
		sources := w.build(12)
		if !slices.ContainsFunc(sources, func(s Source) bool { return s.File.Path == "SH.rpgleinc" }) {
			continue
		}
		describe := func(p *ResolvedProject) (lines []string) {
			for _, d := range p.Dependencies {
				if d.Evidence.File != added {
					lines = append(lines, fmt.Sprint(d.Source, d.Type, d.Target, d.Resolution, d.Evidence))
				}
			}
			for _, d := range p.Diagnostics {
				// The constant of the new prototype can get a message.
				if d.Location.File != added && !(d.Code == model.DiagnosticSyntaxError && d.Location.File == "SH.rpgleinc") {
					lines = append(lines, fmt.Sprint(d.Code, d.Message, *d.Location))
				}
			}
			for _, v := range p.Variables {
				lines = append(lines, v.ID)
			}
			return lines
		}
		before := describe(project(t, sources...))
		after := describe(project(t, append(sources, source(added, useOfShared+"dcl-pr K3 extpgm('REAL') end-pr;\nK3();"))...))
		if !slices.Equal(before, after) {
			t.Errorf("%s: got\n%s\nwant\n%s", w.name, strings.Join(after, "\n"), strings.Join(before, "\n"))
		}
	}
}

// Names get their places in the tables in the order of the declarations. This
// must not decide about anything.
func TestOrderOfDeclarationsInWorkloads(t *testing.T) {
	const n = 30
	describe := func(p *ResolvedProject) string {
		var lines []string
		for _, d := range p.Dependencies {
			if d.Type == model.DependencyCalls {
				lines = append(lines, fmt.Sprint(d.Source, d.Target, d.Evidence))
			}
		}
		for _, d := range p.Diagnostics {
			lines = append(lines, fmt.Sprint(d.Code, d.Message))
		}
		for _, v := range p.Variables {
			lines = append(lines, v.ID)
		}
		slices.Sort(lines)
		return strings.Join(lines, "\n")
	}
	build := func(format string, order []int) string {
		return listOf(n, "\n", func(i int) string { return fmt.Sprintf(format, order[i]) })
	}
	want := ""
	for i := range 5 {
		order := rand.New(rand.NewPCG(4, uint64(i))).Perm(n)
		c := sharedTree(n, map[int]string{0: build("dcl-pr h%d extpgm('PGM%[1]d') end-pr;", order), 1: build(doubtfulConstants, order), 2: build("dcl-pr K%d extpgm('REAL') end-pr;", order)})
		got := describe(project(t, c.add("APP.rpgle", inProcedures(n, "/copy C%[1]d.rpgleinc\nh%[1]d();\nK%[1]d();")).sources()...))
		if want == "" {
			want = got
		}
		if got != want || strings.Count(got, "program:PGM") != n || strings.Count(got, "program:REAL") != n {
			t.Errorf("order %d: got\n%s\nwant\n%s", order, got, want)
		}
	}
}

// All tables belong to one analysis. The result does not lead to them or to the
// sources.
func TestWorkloadsAreNotKept(t *testing.T) {
	for _, group := range growingWorkloads {
		result, unit := func() (*ResolvedProject, weak.Pointer[model.ParsedUnit]) {
			sources := group.workloads[0].build(12)
			p, err := Resolve(sources, DefaultConfig())
			if err != nil {
				t.Fatal(err)
			}
			return p, weak.Make(sources[0].Unit)
		}()
		runtime.GC()
		if unit.Value() != nil {
			t.Errorf("%s: the sources are still in memory", group.name)
		}
		runtime.KeepAlive(result)
	}
}

// BenchmarkWorkloads measures every step of the resolver.
func BenchmarkWorkloads(b *testing.B) {
	for _, group := range growingWorkloads {
		for _, w := range group.workloads {
			for count := group.small; count <= 32*group.small; count *= 2 {
				sources := w.build(count)
				for _, stage := range stages {
					b.Run(fmt.Sprintf("%s/%s/%s/%d", group.name, w.name, stage.name, count), func(b *testing.B) {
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
}
