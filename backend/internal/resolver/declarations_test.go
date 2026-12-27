package resolver

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

func TestDuplicateDeclarations(t *testing.T) {
	const program = "program:A A file:A.rpgle\n"
	for _, tt := range []struct {
		name, text string
		duplicates string // lines
		want       string // entities without the program
	}{
		{"variables", "dcl-s amount packed(11:2);\ndcl-s Amount varchar(50);\ndcl-s amount int(10);", "3 4", "variable:A.AMOUNT AMOUNT program:A VARIABLE packed(11:2) @2"},
		{"constant and variable", "dcl-c a 5;\ndcl-s a ind;", "3", "variable:A.A A program:A CONSTANT - @2"},
		{"parameter and variable", "dcl-proc p;\ndcl-pi *n;\na ind;\nend-pi;\ndcl-s a ind;\nend-proc;", "6", "procedure:A.P P program:A - @2-7\nvariable:A.P.A A procedure:A.P PARAMETER ind @4"},
		{"procedures", "dcl-proc p export;\nend-proc;\ndcl-proc p export;\nend-proc;", "4", "procedure:A.P P program:A P @2-3"},
		{"prototypes", "dcl-pr p;\nend-pr;\ndcl-pr p extproc('x');\nend-pr;", "4", ""},
		{"prototypes for a program", "dcl-pr p extpgm;\nend-pr;\ndcl-pr p extpgm;\nend-pr;", "4", ""},
		{"subfields", "dcl-ds a;\nb ind;\nb char(5);\nend-ds;", "4", "variable:A.A A program:A DATA_STRUCTURE - @2\nvariable:A.A.B B variable:A.A SUBFIELD ind @3"},
		{"subfield without a structure", "dcl-ds *n;\nb ind;\nend-ds;\ndcl-ds *n;\nb char(5);\nend-ds;\ndcl-s b ind;", "6 8", "variable:A.B B program:A SUBFIELD ind @3"},
		{"variable and procedure", "dcl-s p ind;\ndcl-proc p export;\ndcl-s x ind;\nend-proc;", "3", "variable:A.P P program:A VARIABLE ind @2"},
		{"procedure and variable", "dcl-proc p;\nend-proc;\ndcl-s p ind;", "4", "procedure:A.P P program:A - @2-3"},
		{"prototype and variable", "dcl-pr p;\nend-pr;\ndcl-s p ind;", "4", ""},
		{"variable and prototype", "dcl-s p ind;\ndcl-pr p;\nend-pr;", "3", "variable:A.P P program:A VARIABLE ind @2"},

		{"procedure with its prototype", "dcl-pr p;\nend-pr;\ndcl-proc p;\nend-proc;\ndcl-pr q extproc('Q');\nend-pr;\ndcl-proc q;\nend-proc;", "", "procedure:A.P P program:A - @4-5\nprocedure:A.Q Q program:A - @8-9"},
		{"prototype after its procedure", "dcl-proc p;\nend-proc;\ndcl-pr p;\nend-pr;", "", "procedure:A.P P program:A - @2-3"},
		{"two prototypes and a procedure", "dcl-pr p;\nend-pr;\ndcl-pr p;\nend-pr;\ndcl-proc p;\nend-proc;\ndcl-s p ind;", "4 8", "procedure:A.P P program:A - @6-7"},
		{"program and procedure", "dcl-pr p extpgm;\nend-pr;\ndcl-proc p export;\ndcl-s a ind;\nend-proc;", "4", ""},
		{"procedure and program", "dcl-proc p;\nend-proc;\ndcl-pr p extpgm('X');\nend-pr;", "4", "procedure:A.P P program:A - @2-3"},
		{"prototype inside its procedure", "dcl-proc p;\ndcl-pr p extpgm;\nend-pr;\ndcl-s q ind;\nend-proc;", "", "procedure:A.P P program:A - @2-6\nvariable:A.P.Q Q procedure:A.P VARIABLE ind @5"},

		{"global and local", "dcl-s a ind;\ndcl-proc p;\ndcl-s a ind;\nend-proc;", "", "procedure:A.P P program:A - @3-5\nvariable:A.A A program:A VARIABLE ind @2\nvariable:A.P.A A procedure:A.P VARIABLE ind @4"},
		{"fields of different structures", "dcl-ds a;\nx ind;\nend-ds;\ndcl-ds b;\nx ind;\nend-ds;\ndcl-s x ind;", "",
			"variable:A.A A program:A DATA_STRUCTURE - @2\nvariable:A.A.X X variable:A.A SUBFIELD ind @3\nvariable:A.B B program:A DATA_STRUCTURE - @5\nvariable:A.B.X X variable:A.B SUBFIELD ind @6\nvariable:A.X X program:A VARIABLE ind @8"},
		{"name of the file", "dcl-pi A;\nend-pi;\ndcl-s a ind;", "", "variable:A.A A program:A VARIABLE ind @4"},

		// What a duplicate contains is neither declared nor reported.
		{"structures", "dcl-ds a qualified;\nx ind;\nend-ds;\ndcl-ds a qualified;\nx ind;\ny ind;\ny ind;\ndcl-ds z;\nx ind;\nend-ds;\nend-ds;\ndcl-s y ind;", "5",
			"variable:A.A A program:A DATA_STRUCTURE - @2\nvariable:A.A.X X variable:A.A SUBFIELD ind @3\nvariable:A.Y Y program:A VARIABLE ind @13"},
		{"nested structures", "dcl-ds a qualified;\ndcl-ds b;\nx ind;\nend-ds;\ndcl-ds b;\ny ind;\nend-ds;\nz ind;\nend-ds;", "6",
			"variable:A.A A program:A DATA_STRUCTURE - @2\nvariable:A.A.B B variable:A.A DATA_STRUCTURE - @3\nvariable:A.A.B.X X variable:A.A.B SUBFIELD ind @4\nvariable:A.A.Z Z variable:A.A SUBFIELD ind @9"},
		{"content of procedures", "dcl-proc p;\ndcl-s x ind;\nend-proc;\ndcl-proc p;\ndcl-s x char(1);\ndcl-s y ind;\ndcl-ds z;\nx ind;\nend-ds;\nend-proc;\ndcl-proc q;\ndcl-s y ind;\nend-proc;", "5",
			"procedure:A.P P program:A - @2-4\nprocedure:A.Q Q program:A - @12-14\nvariable:A.P.X X procedure:A.P VARIABLE ind @3\nvariable:A.Q.Y Y procedure:A.Q VARIABLE ind @13"},
		{"structure after a variable", "dcl-s a ind;\ndcl-ds a;\nx ind;\nend-ds;", "3", "variable:A.A A program:A VARIABLE ind @2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := build(t, source("A.rpgle", tt.text))
			if got, want := describeEntities(e), strings.TrimSpace(program+tt.want); got != want {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
			var lines []string
			for _, d := range e.Diagnostics {
				lines = append(lines, fmt.Sprint(d.Location.StartLine))
				if d.Code != model.DiagnosticDuplicateDeclaration || d.FileID != "file:A.rpgle" {
					t.Errorf("got %+v", d)
				}
			}
			if got := strings.Join(lines, " "); got != tt.duplicates {
				t.Errorf("got duplicates in the lines %q, want %q", got, tt.duplicates)
			}
		})
	}
}

func TestDuplicateDiagnostic(t *testing.T) {
	const text = "dcl-pr p end-pr;\ndcl-proc p;\nend-proc;\ndcl-proc p;\nend-proc;"
	order := source("ORDER.rpgle", text)
	e := build(t, source("b.rpgleinc", text), order, source("c.rpgle", "dcl-proc p;\nend-proc;"))
	want := model.Diagnostic{Severity: model.SeverityWarning, Code: model.DiagnosticDuplicateDeclaration, Message: `"P" is already declared in line 3. Only the first declaration is used.`,
		MayHideDependencies: true, FileID: "file:ORDER.rpgle", Location: &model.SourceLocation{File: "ORDER.rpgle", StartLine: 5, EndLine: 6}}
	if len(e.Diagnostics) != 2 || !reflect.DeepEqual(e.Diagnostics[0], want) || e.Diagnostics[1].FileID != "file:b.rpgleinc" {
		t.Errorf("got  %s\nwant %s", toJSON(t, e.Diagnostics), toJSON(t, want))
	}
	e.Diagnostics[0].Location.StartLine = 0
	if order.Unit.Declarations[2].Location.StartLine != 5 {
		t.Error("changing a diagnostic changes the input")
	}

	// The status of the file stays the same.
	if status := resolve(t, []Source{order}).Files[0].Status; status != model.SourceStatusParsed {
		t.Errorf("got %s", status)
	}
}

// References in a procedure that is not used have no scope. Nobody can take
// them for references of the first procedure with this name.
func TestScopesOfDuplicates(t *testing.T) {
	order := source("ORDER.rpgle", "dcl-proc p export; a(); end-proc; dcl-proc p export; b(); end-proc; c();")
	e := build(t, order)
	var got []string
	for _, r := range order.Unit.References {
		owner := "-"
		if s := e.symbols.scopeOf(0, r); s != nil {
			owner = s.owner.ID()
		}
		got = append(got, r.Name.Text+" "+owner)
	}
	if want := []string{"A procedure:ORDER.P", "B -", "C program:ORDER"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := describeExports(e.symbols.exports["P"]); got != "procedure:ORDER.P" {
		t.Errorf("got the exports %q", got)
	}
}
