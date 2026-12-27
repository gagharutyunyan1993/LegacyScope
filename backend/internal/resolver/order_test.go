package resolver

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// What stands twice in one line is one dependency and one problem.
func TestRepetitionsInProject(t *testing.T) {
	const twice = "exec sql include %[1]s; exec sql include %[1]s;"
	p := project(t, a(fmt.Sprintf(twice, "b")+"\n"+fmt.Sprintf(twice, "none")+"\nx(); x();\nexec sql delete from T; exec sql delete from T;\ndcl-proc p; "+fmt.Sprintf(twice, "b")+" end-proc;", source("b.rpgleinc", ""))...)
	lines := strings.Split(describeProject(p), "\n")
	slices.Sort(lines)
	want := `A.rpgle PROGRAM_SOURCE PARSED
A.rpgle:2 program:A INCLUDES file:b.rpgleinc EXACT
A.rpgle:3 UNRESOLVED_INCLUDE
A.rpgle:4 UNKNOWN_SYMBOL
A.rpgle:5 program:A DELETES table:T EXACT
A.rpgle:6 procedure:A.P INCLUDES file:b.rpgleinc EXACT
b.rpgleinc COPYBOOK PARSED`
	if got := strings.Join(lines, "\n"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func shuffled(sources []Source) []Source {
	sources = slices.Clone(sources)
	rand.Shuffle(len(sources), func(i, j int) { sources[i], sources[j] = sources[j], sources[i] })
	return sources
}

// The status depends on the diagnostics of all steps, but only on those of the
// file itself.
func TestStatusesOfProject(t *testing.T) {
	for _, tt := range []struct {
		name    string
		sources []Source
		want    string // files and diagnostics
	}{
		{"nothing", a("x = 1;"), "A.rpgle PROGRAM_SOURCE PARSED"},
		{"empty extname", a("dcl-c NAME '';\ndcl-ds R extname(NAME) end-ds;"), "A.rpgle PROGRAM_SOURCE PARTIAL\nA.rpgle:3 UNSUPPORTED_SYNTAX"},
		{"member in extname", a("dcl-ds R extname(N) end-ds;\ndcl-c N 'LIB/F(M)';"), "A.rpgle PROGRAM_SOURCE PARTIAL\nA.rpgle:2 UNSUPPORTED_SYNTAX"},
		{"empty extpgm", a("dcl-c NAME '';\ndcl-pr runIt extpgm(NAME) end-pr;\nrunIt();"), "A.rpgle PROGRAM_SOURCE PARTIAL\nA.rpgle:4 UNSUPPORTED_SYNTAX"},
		{"empty extproc", a("dcl-c NAME '';\ndcl-pr runIt extproc(NAME) end-pr;\nrunIt();"), "A.rpgle PROGRAM_SOURCE PARTIAL\nA.rpgle:4 UNSUPPORTED_SYNTAX"},
		{"empty name of an export", a("dcl-c NAME '';\ndcl-proc p export; dcl-pi *n extproc(NAME) end-pi; end-proc;"), "A.rpgle PROGRAM_SOURCE PARTIAL\nA.rpgle:3 UNSUPPORTED_SYNTAX"},
		{"dynamic call", a("dcl-s NAME char(10);\ndcl-pr runIt extpgm(NAME) end-pr;\nrunIt();"), "A.rpgle PROGRAM_SOURCE PARSED\nA.rpgle:4 DYNAMIC_CALL"},
		{"dynamic SQL", a("exec sql execute immediate :text;"), "A.rpgle PROGRAM_SOURCE PARSED\nA.rpgle:2 DYNAMIC_SQL"},
		{"dynamic file", a("dcl-s NAME char(10);\ndcl-ds R extname(NAME) end-ds;"), "A.rpgle PROGRAM_SOURCE PARSED\nA.rpgle:3 DYNAMIC_FILE"},
		{"unknown program", a("dcl-pr runIt extpgm end-pr;\nrunIt();"), "A.rpgle PROGRAM_SOURCE PARSED\nA.rpgle:3 UNKNOWN_PROGRAM"},
		{"unknown symbol", a("runIt();"), "A.rpgle PROGRAM_SOURCE PARSED\nA.rpgle:2 UNKNOWN_SYMBOL"},
		{"ambiguous column", a("exec sql select X into :x from T, U;"), "A.rpgle PROGRAM_SOURCE PARSED\nA.rpgle:2 AMBIGUOUS_REFERENCE"},
		{"syntax error", a("dcl-s = ;"), "A.rpgle PROGRAM_SOURCE PARTIAL\nA.rpgle:2 SYNTAX_ERROR"},
		{"SQL", a("exec sql merge into T;"), "A.rpgle PROGRAM_SOURCE PARTIAL\nA.rpgle:2 UNSUPPORTED_SQL"},
		{"native file", a("dcl-f F;"), "A.rpgle PROGRAM_SOURCE PARTIAL\nA.rpgle:2 UNSUPPORTED_NATIVE_IO"},

		// A copybook and the programs that include it do not influence each other.
		{"problem in a copybook", a("/copy b.rpgleinc", source("b.rpgleinc", "dcl-c NAME '';\ndcl-ds R extname(NAME) end-ds;")), "A.rpgle PROGRAM_SOURCE PARSED\nb.rpgleinc COPYBOOK PARTIAL\nb.rpgleinc:3 UNSUPPORTED_SYNTAX"},
		{"error in a copybook", a("/copy b.rpgleinc", source("b.rpgleinc", "dcl-s = ;")), "A.rpgle PROGRAM_SOURCE PARSED\nb.rpgleinc COPYBOOK PARTIAL\nb.rpgleinc:2 SYNTAX_ERROR"},
		{"call through a copybook", a("/copy b.rpgleinc\nrunIt();", source("b.rpgleinc", "dcl-c NAME '';\ndcl-pr runIt extpgm(NAME) end-pr;")), "A.rpgle PROGRAM_SOURCE PARTIAL\nb.rpgleinc COPYBOOK PARSED\nA.rpgle:3 UNSUPPORTED_SYNTAX"},
		{"skipped and failed", []Source{failed("A.rpgle"), skipped("b.cbl"), limited("c.rpgle").found(model.DiagnosticSyntaxError)}, "A.rpgle - FAILED\nb.cbl - SKIPPED\nc.rpgle - SKIPPED\nfile:A.rpgle INVALID_ENCODING\nfile:b.cbl UNSUPPORTED_LANGUAGE\nfile:c.rpgle UNSUPPORTED_FORMAT"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := project(t, tt.sources...)
			p.Dependencies = nil
			if got := describeProject(p); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

// A diagnostic does not change a file that was not parsed.
func TestStatusOfUnparsedFiles(t *testing.T) {
	for _, status := range []model.SourceStatus{model.SourceStatusFailed, model.SourceStatusSkipped} {
		if p := project(t, unparsed("A.rpgle", status, model.DiagnosticSyntaxError)); p.Files[0].Status != status {
			t.Errorf("got %s, want %s", p.Files[0].Status, status)
		}
	}
}

func TestOrderOfDiagnostics(t *testing.T) {
	at := func(file string, start, end int, code model.DiagnosticCode, message string) model.Diagnostic {
		d, _ := model.NewDiagnostic(code, "file:"+file, &model.SourceLocation{File: file, StartLine: start, EndLine: end}, message)
		return d
	}
	whole, _ := model.NewDiagnostic(model.DiagnosticUnsupportedSyntax, "file:B.rpgle", nil, "z")
	want := []model.Diagnostic{
		at("A.rpgle", 9, 9, model.DiagnosticUnsupportedSyntax, "z"),
		whole,
		at("B.rpgle", 1, 5, model.DiagnosticUnsupportedSyntax, "z"),
		at("B.rpgle", 2, 2, model.DiagnosticUnsupportedSyntax, "z"),
		at("B.rpgle", 2, 3, model.DiagnosticDynamicSQL, "z"),
		at("B.rpgle", 2, 3, model.DiagnosticUnsupportedSyntax, "x"),
		at("B.rpgle", 2, 3, model.DiagnosticUnsupportedSyntax, "y"),
		at("B.rpgle", 10, 10, model.DiagnosticDynamicSQL, "a"),
	}
	first, second := parsed("A.rpgle"), parsed("B.rpgle")
	first.Unit.Diagnostics = want[:1]
	second.Unit.Diagnostics = append(slices.Clone(want[1:]), want[1], want[3], want[5]) // some of them twice
	slices.Reverse(second.Unit.Diagnostics)
	got := project(t, first, second).Diagnostics
	for i := range want {
		want[i].ID = fmt.Sprintf("diag:%d", i+1)
	}
	if toJSON(t, got) != toJSON(t, want) {
		t.Errorf("got %s, want %s", toJSON(t, got), toJSON(t, want))
	}
}

func TestOrderOfDependencies(t *testing.T) {
	p := project(t, a("/copy c.rpgleinc\n/copy b.rpgleinc\n/copy c.rpgleinc\ndcl-pr q extpgm end-pr;\nq();\nexec sql select B, A into :b, :a from T;\nexec sql\n select A into :a from T;",
		source("b.rpgleinc", ""), source("c.rpgleinc", "exec sql delete from T;"), source("Z.rpgle", "exec sql delete from T;"))...)
	var got []string
	for _, d := range p.Dependencies {
		got = append(got, fmt.Sprintf("%s %s %s %s %d-%d", d.ID, d.Source, d.Type, d.Target, d.Evidence.StartLine, d.Evidence.EndLine))
	}
	want := `dep:1 file:c.rpgleinc DELETES table:T 2-2
dep:2 program:A CALLS program:Q 6-6
dep:3 program:A INCLUDES file:b.rpgleinc 3-3
dep:4 program:A INCLUDES file:c.rpgleinc 2-2
dep:5 program:A INCLUDES file:c.rpgleinc 4-4
dep:6 program:A READS column:T.A 7-7
dep:7 program:A READS column:T.A 8-9
dep:8 program:A READS column:T.B 7-7
dep:9 program:A READS table:T 7-7
dep:10 program:A READS table:T 8-9
dep:11 program:Z DELETES table:T 2-2`
	if got := strings.Join(got, "\n"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// Files are sorted by identifier, which can differ from the order of the
// paths, because some characters are escaped in it.
func TestOrderOfFiles(t *testing.T) {
	for _, names := range [][2]string{{"a%.rpgle", "a&.rpgle"}, {"a:.rpgle", "a;.rpgle"}, {"a@.rpgle", "a0.rpgle"}, {"B.rpgle", "a.rpgle"}} {
		p := project(t, parsed(names[0]), parsed(names[1]))
		if p.Files[0].ID >= p.Files[1].ID {
			t.Errorf("got %s before %s", p.Files[0].ID, p.Files[1].ID)
		}
	}
}
