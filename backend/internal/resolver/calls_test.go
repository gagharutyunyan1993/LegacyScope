package resolver

import (
	"fmt"
	"math/rand/v2"
	"path"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// call resolves the calls of a project and checks what must be true for any
// project: nothing that was found before is changed, the order of the files
// has no influence, no dependency or diagnostic occurs twice, and sources and
// targets exist.
func call(t testing.TB, sources ...Source) *Calls {
	t.Helper()
	files := resolvedFiles(t, sources)
	entities, err := BuildEntities(files)
	if err != nil {
		t.Fatal(err)
	}
	exports := func() string {
		var lines []string
		for name, symbols := range entities.symbols.exports {
			line := name + ": " + describeExports(symbols)
			for _, s := range symbols[len(symbols):cap(symbols)] {
				line += fmt.Sprintf(" %t", s == nil) // nothing was written behind the list
			}
			lines = append(lines, line)
		}
		slices.Sort(lines)
		return strings.Join(append(lines, describeExports(entities.symbols.symbolicExports)), "\n")
	}
	for name, symbols := range entities.symbols.exports {
		entities.symbols.exports[name] = append(make([]*symbol, 0, len(symbols)+2), symbols...)
	}
	before := toJSON(t, files) + toJSON(t, entities) + exports()
	calls := ResolveCalls(files, entities, DefaultConfig())
	if toJSON(t, files)+toJSON(t, entities)+exports() != before {
		t.Fatal("the input was changed")
	}
	shuffled := slices.Clone(sources)
	rand.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	otherFiles := resolvedFiles(t, shuffled)
	otherEntities, _ := BuildEntities(otherFiles)
	if other := ResolveCalls(otherFiles, otherEntities, DefaultConfig()); toJSON(t, other) != toJSON(t, calls) {
		t.Fatalf("the order of the files changes the result:\n%s\n%s", describeCalls(calls), describeCalls(other))
	}

	known, external := map[string]bool{}, map[string]bool{}
	for _, file := range files.Files {
		known[file.ID] = file.Role != nil && *file.Role == model.SourceRoleCopybook
	}
	for _, p := range entities.Programs {
		known[p.ID] = true
	}
	for _, p := range entities.Procedures {
		known[p.ID] = true
	}
	addExternal := func(id string, fits bool) {
		if known[id] || external[id] || !fits {
			t.Fatalf("wrong external entity %s", id)
		}
		external[id] = true
	}
	for _, p := range calls.Programs {
		addExternal(p.ID, p.External && p.FileID == nil && p.ID == model.ProgramID(p.Name))
	}
	for _, p := range calls.Procedures {
		addExternal(p.ID, p.External && p.OwnerID == nil && p.ExternalName == nil && p.Location == nil && p.ID == model.ExternalProcedureID(p.Name))
	}
	seen, used := map[model.Dependency]bool{}, map[string]bool{}
	for _, d := range calls.Dependencies {
		key := d
		key.Resolution = ""
		if seen[key] || !known[d.Source] || !known[d.Target] && !external[d.Target] || strings.HasPrefix(d.Target, "file:") ||
			d.ID != "" || d.Type != model.DependencyCalls || d.AllColumns || d.Resolution != model.ResolutionExact && d.Resolution != model.ResolutionAmbiguous {
			t.Fatalf("wrong dependency %+v\n%s", d, describeCalls(calls))
		}
		seen[key], used[d.Target] = true, true
	}
	for id := range external {
		if !used[id] {
			t.Fatalf("nobody calls %s", id)
		}
	}
	problems := map[string]bool{}
	for _, d := range calls.Diagnostics {
		key := toJSON(t, d)
		if problems[key] || d.ID != "" || d.Location == nil || d.FileID != model.FileID(d.Location.File) {
			t.Fatalf("wrong diagnostic %s", key)
		}
		problems[key] = true
	}
	return calls
}

func describeDependencies(dependencies []model.Dependency) string {
	var lines []string
	for _, d := range dependencies {
		lines = append(lines, fmt.Sprintf("%s:%d %s -> %s %s", path.Base(d.Evidence.File), d.Evidence.StartLine, d.Source, d.Target, d.Resolution))
	}
	return strings.Join(lines, "\n")
}

func describeCalls(calls *Calls) string {
	text := describeDependencies(calls.Dependencies)
	for _, d := range calls.Diagnostics {
		text += fmt.Sprintf("\n%s:%d %s", path.Base(d.Location.File), d.Location.StartLine, d.Code)
	}
	return strings.TrimSpace(text)
}

type callCase struct {
	name    string
	sources []Source
	want    string // one line for each dependency, then one for each diagnostic
}

func checkCalls(t *testing.T, tests []callCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := describeCalls(call(t, tt.sources...)); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// The first file is always A.rpgle.
func a(text string, others ...Source) []Source {
	return append([]Source{source("A.rpgle", text)}, others...)
}

func TestNoCalls(t *testing.T) {
	checkCalls(t, []callCase{
		{"nothing", nil, ""},
		{"no unit", []Source{failed("A.rpgle"), skipped("b.cbl"), limited("c.rpgle")}, ""},
		{"prototype that is not used", a("dcl-pr p end-pr; dcl-pr q extpgm('Q') end-pr; dcl-pr r extpgm(x) end-pr;"), ""},
		{"arrays", a("dcl-s v char(1) dim(5);\ndcl-c c 'X';\ndcl-pi A;\n  parm char(1) dim(5);\nend-pi;\ndcl-ds row dim(5) qualified;\nend-ds;\ndcl-ds *n;\n  free char(1) dim(5);\nend-ds;\nx = v(1) + c(1) + parm(1) + row(1) + free(1);"), ""},
		{"subfield", a("dcl-ds row;\n  items char(1) dim(10);\nend-ds;\nx = items(1);"), ""},
		{"local array hides a procedure", a("dcl-proc p;\n  dcl-s q char(1) dim(5);\n  x = q(1);\nend-proc;\ndcl-proc q;\nend-proc;"), ""},
		{"local variable hides a prototype", a("dcl-pr q extpgm('B');\nend-pr;\ndcl-proc p;\n  dcl-pi *n;\n    q char(1) dim(5);\n  end-pi;\n  x = q(1);\nend-proc;", source("B.rpgle", "")), ""},
		{"array in a copybook", a("/copy b.rpgleinc\nx = v(1) + items(1);", source("b.rpgleinc", "dcl-s v ind dim(5);\ndcl-ds row;\nitems ind dim(5);\nend-ds;")), ""},
		{"procedure that is a duplicate", a("dcl-pr q extpgm('B');\nend-pr;\ndcl-proc p;\nend-proc;\ndcl-proc p;\n  q();\n  none();\nend-proc;", source("B.rpgle", "")), ""},
	})
}

func TestCallsOfProcedures(t *testing.T) {
	checkCalls(t, []callCase{
		{"same file", a("p();\ndcl-proc p;\nend-proc;"), "A.rpgle:2 program:A -> procedure:A.P EXACT"},
		{"recursion", a("dcl-proc p;\n  p();\nend-proc;"), "A.rpgle:3 procedure:A.P -> procedure:A.P EXACT"},
		{"procedure with its prototype", a("dcl-pr p;\nend-pr;\np();\ndcl-proc p;\nend-proc;", source("B.rpgle", "dcl-proc p export;\nend-proc;")), "A.rpgle:4 program:A -> procedure:A.P EXACT"},
		{"copybook with its own procedure", a("/copy b.rpgleinc", source("b.rpgleinc", "p();\ndcl-proc p;\n  p();\nend-proc;")),
			"b.rpgleinc:2 file:b.rpgleinc -> procedure:@b.rpgleinc:P EXACT\nb.rpgleinc:4 procedure:@b.rpgleinc:P -> procedure:@b.rpgleinc:P EXACT"},
		{"procedure in a copybook", a("/copy b.rpgleinc\np();", source("b.rpgleinc", "dcl-proc p;\nend-proc;")), "A.rpgle:3 program:A -> procedure:@b.rpgleinc:P EXACT"},
		{"prototype and exported procedure", a("dcl-pr p;\nend-pr;\np();", source("B.rpgle", "dcl-proc p export;\nend-proc;")), "A.rpgle:4 program:A -> procedure:B.P EXACT"},
		{"prototype in a copybook behind another one", a("/copy b.rpgleinc\np();", source("b.rpgleinc", "/copy c.rpgleinc"), source("c.rpgleinc", "dcl-pr p;\nend-pr;"), source("D.rpgle", "dcl-proc p export;\nend-proc;")), "A.rpgle:3 program:A -> procedure:D.P EXACT"},
		{"first of two copybooks", a("/copy b.rpgleinc\n/copy c.rpgleinc\np();", source("b.rpgleinc", "dcl-pr p extproc('first');\nend-pr;"), source("c.rpgleinc", "dcl-pr p extproc('second');\nend-pr;"),
			source("D.rpgle", "dcl-proc first export;\n dcl-pi *n extproc(*dclcase) end-pi;\nend-proc;\ndcl-proc second export;\n dcl-pi *n extproc(*dclcase) end-pi;\nend-proc;")), "A.rpgle:4 program:A -> procedure:D.FIRST EXACT"},
		{"external names keep their case", a("dcl-pr p extproc('roundAmount');\nend-pr;\ndcl-pr q extproc('ROUNDAMOUNT');\nend-pr;\np();\nq();",
			source("B.rpgle", "dcl-proc x export;\n dcl-pi *n extproc('roundAmount') end-pi;\nend-proc;\ndcl-proc roundAmount export;\nend-proc;")), "A.rpgle:6 program:A -> procedure:B.X EXACT\nA.rpgle:7 program:A -> procedure:B.ROUNDAMOUNT EXACT"},
		{"several exported procedures", a("dcl-pr p;\nend-pr;\np();\np();", source("C.rpgle", "dcl-proc p export;\nend-proc;"), source("B.rpgle", "dcl-proc p export;\nend-proc;"), source("D.rpgle", "dcl-proc p;\nend-proc;")),
			"A.rpgle:4 program:A -> procedure:B.P AMBIGUOUS\nA.rpgle:4 program:A -> procedure:C.P AMBIGUOUS\nA.rpgle:5 program:A -> procedure:B.P AMBIGUOUS\nA.rpgle:5 program:A -> procedure:C.P AMBIGUOUS\nA.rpgle:4 AMBIGUOUS_REFERENCE\nA.rpgle:5 AMBIGUOUS_REFERENCE"},

		// A prototype in a procedure is found first, but the procedure it describes
		// can be in the file or in what it includes.
		{"local prototype for a procedure of the file", a("dcl-proc p;\n  dcl-pr q;\n  end-pr;\n  q();\nend-proc;\ndcl-proc q;\nend-proc;", source("B.rpgle", "dcl-proc q export;\nend-proc;")), "A.rpgle:5 procedure:A.P -> procedure:A.Q EXACT"},
		{"local prototype for an exported procedure of the file", a("dcl-proc p;\n  dcl-pr q extproc('z');\n  end-pr;\n  q();\nend-proc;\ndcl-proc x export;\n  dcl-pi *n extproc('z') end-pi;\nend-proc;", source("B.rpgle", "dcl-proc x export;\n  dcl-pi *n extproc('z') end-pi;\nend-proc;")), "A.rpgle:5 procedure:A.P -> procedure:A.X EXACT"},
		{"local prototype for another procedure", a("dcl-proc p;\n  dcl-pr q extproc('z');\n  end-pr;\n  q();\nend-proc;\ndcl-proc q;\nend-proc;\ndcl-proc z;\nend-proc;", source("B.rpgle", "dcl-proc x export;\n  dcl-pi *n extproc('z') end-pi;\nend-proc;")), "A.rpgle:5 procedure:A.P -> procedure:B.X EXACT"},
		{"local prototype hides a global one", a("dcl-pr q extpgm('B');\nend-pr;\ndcl-proc p;\n  dcl-pr q extpgm('C');\n  end-pr;\n  q();\nend-proc;\nq();", source("B.rpgle", ""), source("C.rpgle", "")), "A.rpgle:7 procedure:A.P -> program:C EXACT\nA.rpgle:9 program:A -> program:B EXACT"},
		{"prototype and procedure in different copybooks", a("/copy b.rpgleinc\n/copy c.rpgleinc\np();", source("b.rpgleinc", "dcl-pr p;\nend-pr;"), source("c.rpgleinc", "dcl-proc p;\nend-proc;"), source("D.rpgle", "dcl-proc p export;\nend-proc;")), "A.rpgle:4 program:A -> procedure:@c.rpgleinc:P EXACT"},
		{"the same prototype in two programs", a("/copy b.rpgleinc\n/copy c.rpgleinc\np();", source("b.rpgleinc", "dcl-pr p;\nend-pr;"), source("c.rpgleinc", "dcl-proc p export;\nend-proc;"), source("D.rpgle", "/copy b.rpgleinc\np();"), source("e.rpgleinc", "dcl-proc p export;\nend-proc;")),
			"A.rpgle:4 program:A -> procedure:@c.rpgleinc:P EXACT\nD.rpgle:3 program:D -> procedure:@c.rpgleinc:P AMBIGUOUS\nD.rpgle:3 program:D -> procedure:@e.rpgleinc:P AMBIGUOUS\nD.rpgle:3 AMBIGUOUS_REFERENCE"},
		{"nearest copybook", a("/copy b.rpgleinc\n/copy c.rpgleinc\ndcl-pr q extproc('Z') end-pr;\nq();", source("b.rpgleinc", "dcl-proc x export; dcl-pi *n extproc('Z') end-pi; end-proc;"), source("c.rpgleinc", "dcl-proc z; end-proc;"), source("D.rpgle", "dcl-proc z export; end-proc;")),
			"A.rpgle:5 program:A -> procedure:@b.rpgleinc:X EXACT"},
		{"file that was not analyzed", a("dcl-proc b;\n  dcl-pr q end-pr;\n  q();\nend-proc;\ndcl-proc q; end-proc;", failed("0.rpgle"), source("C.rpgle", "dcl-proc q export; end-proc;")), "A.rpgle:4 procedure:A.B -> procedure:A.Q EXACT"},
		{"duplicates are not candidates", a("dcl-pr p extpgm('A') end-pr;\ndcl-proc p; end-proc;\ndcl-proc q; end-proc; dcl-proc q; end-proc;\ndcl-proc r;\n  dcl-pr q end-pr;\n  dcl-pr p end-pr;\n  q();\n  p();\nend-proc;", source("B.rpgle", "dcl-proc p export;\nend-proc;")),
			"A.rpgle:8 procedure:A.R -> procedure:A.Q EXACT\nA.rpgle:9 procedure:A.R -> procedure:B.P EXACT"},
		{"two procedures of one file with the same external name", a("dcl-pr q extproc('z');\nend-pr;\nq();\ndcl-proc x export;\n  dcl-pi *n extproc('z') end-pi;\nend-proc;\ndcl-proc y export;\n  dcl-pi *n extproc('z') end-pi;\nend-proc;"),
			"A.rpgle:4 program:A -> procedure:A.X AMBIGUOUS\nA.rpgle:4 program:A -> procedure:A.Y AMBIGUOUS\nA.rpgle:4 AMBIGUOUS_REFERENCE"},
		// The search for LAST has gone through all files before that for Z.
		{"two procedures of a file that was searched before", a("/copy b.rpgleinc\n/copy c.rpgleinc\ndcl-pr q extproc('z') end-pr;\nx = last(1);\nq();", source("c.rpgleinc", "dcl-s last ind dim(5);"), source("b.rpgleinc", "dcl-proc x export; dcl-pi *n extproc('z') end-pi; end-proc;\ndcl-proc y export; dcl-pi *n extproc('z') end-pi; end-proc;")),
			"A.rpgle:6 program:A -> procedure:@b.rpgleinc:X AMBIGUOUS\nA.rpgle:6 program:A -> procedure:@b.rpgleinc:Y AMBIGUOUS\nA.rpgle:6 AMBIGUOUS_REFERENCE"},
	})
}

func TestCallsOfPrograms(t *testing.T) {
	checkCalls(t, []callCase{
		{"name", a("dcl-pr pay extpgm('PAYMENT');\nend-pr;\npay();", source("lib/Payment.pgm.rpgle", "")), "A.rpgle:4 program:A -> program:PAYMENT EXACT"},
		{"name of the prototype", a("dcl-pr b extpgm;\nend-pr;\nb();", source("B.rpgle", "")), "A.rpgle:4 program:A -> program:B EXACT"},
		{"after a duplicate", a("dcl-pr b extpgm end-pr;\ndcl-proc p; end-proc;\ndcl-proc p; b(); end-proc;\ndcl-proc q; b(); end-proc;", source("B.rpgle", "")), "A.rpgle:5 procedure:A.Q -> program:B EXACT"},
		{"other case", a("dcl-pr b extpgm('payment ');\nend-pr;\nb();", source("PAYMENT.rpgle", "")), "A.rpgle:4 program:A -> program:PAYMENT EXACT"},
		{"library", a("dcl-pr b extpgm('FINANCE/PAYMENT');\nend-pr;\nb();", source("OTHER/PAYMENT.rpgle", "")), "A.rpgle:4 program:A -> program:PAYMENT EXACT"},
		{"itself", a("dcl-pr again extpgm('A');\nend-pr;\nagain();"), "A.rpgle:4 program:A -> program:A EXACT"},
		{"each other", a("dcl-pr b extpgm;\nend-pr;\nb();", source("B.rpgle", "dcl-pr a extpgm;\nend-pr;\na();")), "A.rpgle:4 program:A -> program:B EXACT\nB.rpgle:4 program:B -> program:A EXACT"},
		{"several programs", a("dcl-pr pay extpgm('PAYMENT');\nend-pr;\npay();", source("libb/PAYMENT.rpgle", ""), source("liba/PAYMENT.rpgle", ""), failed("libc/PAYMENT.rpgle"), source("payment.rpgleinc", "")),
			"A.rpgle:4 program:A -> program:PAYMENT@liba/PAYMENT.rpgle AMBIGUOUS\nA.rpgle:4 program:A -> program:PAYMENT@libb/PAYMENT.rpgle AMBIGUOUS\nA.rpgle:4 AMBIGUOUS_REFERENCE"},
		{"procedures do not count", a("dcl-pr b extpgm;\nend-pr;\nb();", source("B.rpgle", "dcl-proc b export;\nend-proc;")), "A.rpgle:4 program:A -> program:B EXACT"},
		{"programs do not count", a("dcl-pr b;\nend-pr;\nb();", source("B.rpgle", ""), source("C.rpgle", "dcl-proc b export;\nend-proc;")), "A.rpgle:4 program:A -> procedure:C.B EXACT"},
	})
}

func TestUnknownSymbols(t *testing.T) {
	checkCalls(t, []callCase{
		{"name of a file", a("calculateTotal();", source("CALCULATETOTAL.rpgle", "dcl-proc calculateTotal export;\nend-proc;")), "A.rpgle:2 UNKNOWN_SYMBOL"},
		{"qualified structure", a("dcl-ds row qualified;\n  items ind dim(5);\n  dcl-ds part;\n    deep ind dim(5);\n  end-ds;\nend-ds;\nx = items(1);\nx = deep(1);"), "A.rpgle:8 UNKNOWN_SYMBOL\nA.rpgle:9 UNKNOWN_SYMBOL"},
		{"name of another procedure", a("dcl-proc p;\n  dcl-s v ind dim(5);\n  dcl-pr q extpgm('A') end-pr;\nend-proc;\nx = v(1);\nq();"), "A.rpgle:6 UNKNOWN_SYMBOL\nA.rpgle:7 UNKNOWN_SYMBOL"},
		{"cycle of copybooks", a("/copy b.rpgleinc\nq();", source("b.rpgleinc", "/copy c.rpgleinc"), source("c.rpgleinc", "/copy b.rpgleinc\n/copy A.rpgle"), source("D.rpgle", "dcl-pr q extpgm('A') end-pr;")), "A.rpgle:3 UNKNOWN_SYMBOL"},
		{"name in the including program", a("dcl-pr q extpgm('A') end-pr;\n/copy b.rpgleinc", source("b.rpgleinc", "q();")), "b.rpgleinc:2 UNKNOWN_SYMBOL"},
		{"copybook that was not parsed", a("/copy b.rpgleinc\nq();", failed("b.rpgleinc")), "A.rpgle:3 UNKNOWN_SYMBOL"},
	})
	calls := call(t, a("x = one(1) + two(2);\nx = one(1);")...)
	var got []string
	for _, d := range calls.Diagnostics {
		got = append(got, fmt.Sprintf("%d %s", d.Location.StartLine, d.Message))
	}
	const message = ` is used like a call, but no declaration of it is visible here.`
	if want := []string{`2 "ONE"` + message, `2 "TWO"` + message, `3 "ONE"` + message}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestRepeatedCalls(t *testing.T) {
	const text = "dcl-pr b extpgm;\nend-pr;\ndcl-pr again extpgm('B');\nend-pr;\ndcl-pr c;\nend-pr;\n"
	sources := []Source{source("B.rpgle", ""), source("x/C.rpgle", "dcl-proc c export;\nend-proc;"), source("y/C.rpgle", "dcl-proc c export;\nend-proc;")}
	checkCalls(t, []callCase{
		{"in one statement", a(text+"x = b(1) + b(2) + c(1) + c(2) + none(1) + none(2);", sources...),
			"A.rpgle:8 program:A -> program:B EXACT\nA.rpgle:8 program:A -> procedure:C@x/C.rpgle:C AMBIGUOUS\nA.rpgle:8 program:A -> procedure:C@y/C.rpgle:C AMBIGUOUS\nA.rpgle:8 AMBIGUOUS_REFERENCE\nA.rpgle:8 UNKNOWN_SYMBOL"},
		{"in one line", a(text+"b(); b(); again();", sources...), "A.rpgle:8 program:A -> program:B EXACT"},
		{"in different lines", a(text+"b();\nb();\nagain();", sources...), "A.rpgle:8 program:A -> program:B EXACT\nA.rpgle:9 program:A -> program:B EXACT\nA.rpgle:10 program:A -> program:B EXACT"},
		{"in different procedures of one line", a("dcl-pr b extpgm;\nend-pr;\ndcl-proc p; b(); end-proc; dcl-proc q; b(); end-proc;", sources...), "A.rpgle:4 procedure:A.P -> program:B EXACT\nA.rpgle:4 procedure:A.Q -> program:B EXACT"},
		// The prototype fits two procedures, and one of them is also called directly.
		{"exact and ambiguous", a("dcl-pr q extproc('z') end-pr;\nr = q(1) + x(1);\nr = x(1) + q(1);\ndcl-proc x export; dcl-pi *n extproc('z') end-pi; end-proc;\ndcl-proc y export; dcl-pi *n extproc('z') end-pi; end-proc;"),
			"A.rpgle:3 program:A -> procedure:A.X EXACT\nA.rpgle:3 program:A -> procedure:A.Y AMBIGUOUS\nA.rpgle:4 program:A -> procedure:A.X EXACT\nA.rpgle:4 program:A -> procedure:A.Y AMBIGUOUS\nA.rpgle:3 AMBIGUOUS_REFERENCE\nA.rpgle:4 AMBIGUOUS_REFERENCE"},
	})
}

func TestMessagesOfAmbiguousCalls(t *testing.T) {
	calls := call(t, a("dcl-pr pay extpgm('B') end-pr;\ndcl-pr c end-pr;\npay();\nc();", source("x/B.rpgle", "dcl-proc c export; end-proc;"), source("y/B.rpgle", "dcl-proc c export; end-proc;"), source("z/B.rpgle", ""))...)
	want := []string{`The call of "PAY" matches 3 programs. All of them are taken as called.`, `The call of "C" matches 2 procedures. All of them are taken as called.`}
	if len(calls.Diagnostics) != 2 || calls.Diagnostics[0].Message != want[0] || calls.Diagnostics[1].Message != want[1] {
		t.Errorf("got %s", toJSON(t, calls.Diagnostics))
	}
}

func TestEvidenceOfCalls(t *testing.T) {
	order := source("src/ORDER.rpgle", "dcl-pr b extpgm;\nend-pr;\nx = 1 +\n  b(1);")
	calls := call(t, order, source("B.rpgle", ""))
	want := model.Dependency{Source: "program:ORDER", Target: "program:B", Type: model.DependencyCalls, Resolution: model.ResolutionExact, Evidence: model.SourceLocation{File: "src/ORDER.rpgle", StartLine: 4, EndLine: 5}}
	if len(calls.Dependencies) != 1 || calls.Dependencies[0] != want {
		t.Errorf("got %s", toJSON(t, calls.Dependencies))
	}
}
