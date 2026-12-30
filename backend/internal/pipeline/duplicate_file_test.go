package pipeline

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// ISSUE-040: a file can be declared once in a scope. Nothing of a later
// declaration is used, not even the name of its table.
func TestDuplicateFiles(t *testing.T) {
	const (
		native    = "UNSUPPORTED_NATIVE_IO"
		duplicate = "DUPLICATE_DECLARATION"
		unknown   = "UNSUPPORTED_SYNTAX"
		first     = "program:APP REFERENCES table:T1 APP.rpgle:2"
	)
	// expect returns a result: dependencies, and a line and a code for each diagnostic.
	expect := func(dependencies string, diagnostics ...string) string {
		var lines []string
		if dependencies != "" {
			lines = append(lines, dependencies)
		}
		for _, d := range diagnostics {
			lines = append(lines, "APP.rpgle:"+d)
		}
		return strings.Join(lines, "\n")
	}
	const t1, t2 = "dcl-f X disk(80) extfile('T1');\n", "dcl-f X disk(80) extfile('T2');\n"
	var tests []fragmentCase
	for _, tt := range []struct{ name, code, want string }{
		{"of the review", t1 + "dcl-f x disk(80) extfile('T2');", expect(first, "2 "+native, "3 "+duplicate, "3 "+native)},
		{"the same twice", "dcl-f A;\ndcl-f A;", expect("program:APP REFERENCES table:A APP.rpgle:2", "2 "+native, "3 "+duplicate, "3 "+native)},
		{"three", t1 + t2 + "dcl-f X extfile('T3');", expect(first, "2 "+native, "3 "+duplicate, "3 "+native, "4 "+duplicate, "4 "+native)},
		{"extdesc", "dcl-f X extdesc('T1') extfile(*extdesc);\ndcl-f X extdesc('T2') extfile(*extdesc);", expect(first, "2 "+native, "3 "+duplicate, "3 "+native)},
		{"extdesc and the declared name", "dcl-f X extdesc('T1') extfile(*extdesc);\ndcl-f X extdesc('T2');", expect(first, "2 "+native, "3 "+duplicate, "3 "+native)},
		{"libraries", "dcl-f X disk(80) extfile('L1/T1');\ndcl-f X disk(80) extfile('L2/T1');", expect("program:APP REFERENCES table:L1.T1 APP.rpgle:2", "2 "+native, "3 "+duplicate, "3 "+native)},
		{"constant", "dcl-c ONE 'T1';\ndcl-c TWO 'T2';\ndcl-f X disk(80) extfile(ONE);\ndcl-f X disk(80) extfile(TWO);",
			expect("program:APP REFERENCES table:T1 APP.rpgle:4", "4 "+native, "5 "+duplicate, "5 "+native)},
		// Nobody looks for the table of a duplicate, so its problems do not matter.
		{"unknown constant", t1 + "dcl-f X disk(80) extfile(UNKNOWN);", expect(first, "2 "+native, "3 "+duplicate, "3 "+native)},
		{"variable", t1 + "dcl-f X disk(80) extfile(name);\ndcl-s name char(10);", expect(first, "2 "+native, "3 "+duplicate, "3 "+native)},
		{"empty constant", t1 + "dcl-f X disk(80) extfile(NONE);\ndcl-c NONE '';", expect(first, "2 "+native, "3 "+duplicate, "3 "+native)},
		{"variable of the first one", "dcl-f X disk(80) extfile(name);\n" + t1 + "dcl-s name char(10);", expect("", "2 DYNAMIC_FILE", "2 "+native, "3 "+duplicate, "3 "+native)},
		{"one line", "dcl-f X disk(80) extfile('T1'); dcl-f Y disk(80) extfile('T3'); dcl-f X disk(80) extfile('T2');",
			expect(first+"\nprogram:APP REFERENCES table:T3 APP.rpgle:2", "2 "+duplicate, "2 "+native)},
		{"several lines", "dcl-f // a\n  X // b\n  disk(80)\n  extfile('T1');\ndcl-f\n\n  x...\n  y extfile('T4');\ndcl-f xY disk(80)\n  extfile('T2');",
			expect("program:APP REFERENCES table:T1 APP.rpgle:2\nprogram:APP REFERENCES table:T4 APP.rpgle:6\nprogram:APP REFERENCES table:XY APP.rpgle:6", "2 "+native, "6 "+native, "10 "+duplicate, "10 "+native)},
		// What cannot be read declares nothing.
		{"first without a name", "dcl-f 'X';\n" + t1, expect("program:APP REFERENCES table:T1 APP.rpgle:3", "2 SYNTAX_ERROR", "3 "+native)},
		{"first is damaged", "dcl-f X wrong;\n" + t1, expect("program:APP REFERENCES table:T1 APP.rpgle:3", "2 SYNTAX_ERROR", "3 "+native)},
		{"first without a semicolon", "dcl-f X\n" + t1, expect("program:APP REFERENCES table:T1 APP.rpgle:3", "2 SYNTAX_ERROR", "3 "+native)},
		{"damaged duplicate", t1 + "dcl-f X wrong;", expect(first, "2 "+native, "3 SYNTAX_ERROR")},
		// These have no table, but they have the name.
		{"display before a table", "dcl-f X workstn;\n" + t1, expect("", "3 "+duplicate, "3 "+native)},
		{"printer before a table", "dcl-f X printer;\n" + t1, expect("", "3 "+duplicate, "3 "+native)},
		{"table before a display", t1 + "dcl-f X workstn;", expect(first, "2 "+native, "3 "+duplicate)},
		{"table before a display with a handler", t1 + "dcl-f X workstn handler('P');", expect(first, "2 "+native, "3 "+duplicate, "3 "+unknown)},
		{"template before a table", "dcl-f X disk template;\n" + t1, expect("", "2 "+unknown, "3 "+duplicate, "3 "+native)},
		{"likefile before a table", "dcl-f X likefile(Y);\n" + t1, expect("", "2 "+unknown, "3 "+duplicate, "3 "+native)},
		{"unreadable name of a duplicate", t1 + "dcl-f X disk(80) extfile('A/B/C');", expect(first, "2 "+native, "3 "+duplicate, "3 "+native, "3 "+unknown)},
		// Conditions are not evaluated, so this is valid code with a wrong duplicate.
		{"two branches", "/if defined(OLD)\n" + t1 + "/else\n" + t2 + "/endif", expect("program:APP REFERENCES table:T1 APP.rpgle:3", "2 CONDITIONAL_COMPILATION", "3 "+native, "5 "+duplicate, "5 "+native)},
		// Scopes.
		{"two procedures", "dcl-proc p;\n" + t1 + "end-proc;\ndcl-proc q;\n" + t2 + "end-proc;", expect("procedure:APP.P REFERENCES table:T1 APP.rpgle:3\nprocedure:APP.Q REFERENCES table:T2 APP.rpgle:6", "3 "+native, "6 "+native)},
		{"global and local", t1 + "dcl-proc p;\n" + t2 + "end-proc;", expect("procedure:APP.P REFERENCES table:T2 APP.rpgle:4\n"+first, "2 "+native, "4 "+native)},
		{"in a procedure", "dcl-proc p;\n" + t1 + t2 + "end-proc;", expect("procedure:APP.P REFERENCES table:T1 APP.rpgle:3", "3 "+native, "4 "+duplicate, "4 "+native)},
		{"in a duplicate of a procedure", "dcl-proc p;\nend-proc;\ndcl-proc p;\n" + t1 + t2 + "end-proc;", expect("", "4 "+duplicate, "5 "+native, "6 "+native)},
		{"in a procedure without a name", "dcl-proc;\n" + t1 + t2 + "end-proc;\n" + t1, expect("program:APP REFERENCES table:T1 APP.rpgle:6", "2 SYNTAX_ERROR", "3 "+native, "4 "+native, "6 "+native)},
		{"after a damaged structure", "dcl-ds s;\n  x char(\nend-ds;\n" + t1 + t2, expect("program:APP REFERENCES table:T1 APP.rpgle:5", "3 SYNTAX_ERROR", "5 "+native, "6 "+duplicate, "6 "+native)},
		{"after an open structure", "dcl-ds s;\n  x char(1);\n" + t1 + t2, expect("program:APP REFERENCES table:T1 APP.rpgle:4", "2 SYNTAX_ERROR", "4 "+native, "5 "+duplicate, "5 "+native)},
		// No source says that a file conflicts with a name of another kind.
		{"variable of the same name", "dcl-s X char(1);\n" + t1, expect("program:APP REFERENCES table:T1 APP.rpgle:3", "3 "+native)},
		{"structure of the same name", t1 + "dcl-ds X extname('T2') end-ds;", expect(first+"\nprogram:APP REFERENCES table:T2 APP.rpgle:3", "2 "+native)},
		{"constant of the same name", "dcl-c X 'T1';\ndcl-f X disk(80) extfile(X);", expect("program:APP REFERENCES table:T1 APP.rpgle:3", "3 "+native)},
		{"procedure of the same name", t1 + "X();\ndcl-proc X;\nend-proc;", expect("program:APP CALLS procedure:APP.X APP.rpgle:3\n"+first, "2 "+native)},
		{"prototype of the same name", t1 + "dcl-pr X extpgm('APP') end-pr;\nX();", expect("program:APP CALLS program:APP APP.rpgle:4\n"+first, "2 "+native)},
	} {
		tests = append(tests, fragmentCase{name: tt.name, files: map[string]string{"APP.rpgle": tt.code}, want: tt.want})
	}
	const inFile = "file:F.rpgleinc REFERENCES table:T1 F.rpgleinc:2\n"
	checkFragments(t, append(tests, []fragmentCase{
		{name: "in a copybook", files: map[string]string{"APP.rpgle": "/copy F.rpgleinc", "F.rpgleinc": t1 + t2},
			want: inFile + "program:APP INCLUDES file:F.rpgleinc APP.rpgle:2\nF.rpgleinc:2 " + native + "\nF.rpgleinc:3 " + duplicate + "\nF.rpgleinc:3 " + native},
		{name: "copybook of two programs", files: map[string]string{"APP.rpgle": "/copy F.rpgleinc", "OTHER.rpgle": "/copy F.rpgleinc", "F.rpgleinc": t1},
			want: inFile + "program:APP INCLUDES file:F.rpgleinc APP.rpgle:2\nprogram:OTHER INCLUDES file:F.rpgleinc OTHER.rpgle:2\nF.rpgleinc:2 " + native},
		{name: "copybook included twice", files: map[string]string{"APP.rpgle": "/copy F.rpgleinc\n/copy F.rpgleinc\ndcl-proc p;\n/copy F.rpgleinc\nend-proc;", "F.rpgleinc": t1},
			want: inFile + "procedure:APP.P INCLUDES file:F.rpgleinc APP.rpgle:5\nprogram:APP INCLUDES file:F.rpgleinc APP.rpgle:2\nprogram:APP INCLUDES file:F.rpgleinc APP.rpgle:3\nF.rpgleinc:2 " + native},
		// The file has several readings, but the declarations exist once.
		{name: "copybook at a wrong place, too", files: map[string]string{"APP.rpgle": "/copy F.rpgleinc", "OTHER.rpgle": "dcl-ds s;\n/copy F.rpgleinc\nend-ds;", "F.rpgleinc": t1 + t2 + "x char(1);"},
			want: inFile + "program:APP INCLUDES file:F.rpgleinc APP.rpgle:2\nprogram:OTHER INCLUDES file:F.rpgleinc OTHER.rpgle:3\nF.rpgleinc:2 " + native + "\nF.rpgleinc:3 " + duplicate + "\nF.rpgleinc:3 " + native + "\nF.rpgleinc:4 UNKNOWN_SYMBOL\nOTHER.rpgle:3 SYNTAX_ERROR"},
		// As for variables, only the declarations of one file are compared.
		{name: "copybook and program", files: map[string]string{"APP.rpgle": "/copy F.rpgleinc\n" + t2, "F.rpgleinc": t1},
			want: inFile + "program:APP INCLUDES file:F.rpgleinc APP.rpgle:2\nprogram:APP REFERENCES table:T2 APP.rpgle:3\nAPP.rpgle:3 " + native + "\nF.rpgleinc:2 " + native},
	}...))
}

// Every message names the declaration that is used, not another duplicate.
func TestMessagesOfDuplicateFiles(t *testing.T) {
	const code = "**FREE\ndcl-s other char(1);\ndcl-f X workstn;\ndcl-f x workstn;\ndcl-f X workstn;"
	var got []string
	for _, d := range resolveFiles(t, map[string]string{"APP.rpgle": code}).Diagnostics {
		got = append(got, fmt.Sprint(d.Location.StartLine, " ", d.Message))
	}
	const message = ` "X" is already declared in line 3. Only the first declaration is used.`
	if want := []string{"4" + message, "5" + message}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A table that only a duplicate names does not exist, so it cannot make the
// names of other statements ambiguous.
func TestDuplicateFileIsNotAmbiguous(t *testing.T) {
	const query = "exec sql select O.ID into :id from ORDERS O where O.STATE = 'A';\nexec sql select ID into :id from ORDERS;\n"
	files := map[string]string{
		"APP.rpgle":   "**FREE\ndcl-f X disk(80) extfile('LOG');\ndcl-f X disk(80) extfile('ARCHIVE/ORDERS');\n" + query,
		"OTHER.rpgle": "**FREE\n" + query,
	}
	result := resolveFiles(t, files)
	const want = `program:APP READS column:ORDERS.ID APP.rpgle:4
program:APP READS column:ORDERS.ID APP.rpgle:5
program:APP READS table:ORDERS APP.rpgle:4
program:APP READS table:ORDERS APP.rpgle:5
program:APP REFERENCES column:ORDERS.STATE APP.rpgle:4
program:APP REFERENCES table:LOG APP.rpgle:2
program:OTHER READS column:ORDERS.ID OTHER.rpgle:2
program:OTHER READS column:ORDERS.ID OTHER.rpgle:3
program:OTHER READS table:ORDERS OTHER.rpgle:2
program:OTHER READS table:ORDERS OTHER.rpgle:3
program:OTHER REFERENCES column:ORDERS.STATE OTHER.rpgle:2
APP.rpgle:2 UNSUPPORTED_NATIVE_IO
APP.rpgle:3 DUPLICATE_DECLARATION
APP.rpgle:3 UNSUPPORTED_NATIVE_IO`
	if got := describeResult(result); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if len(result.Tables) != 2 || len(result.Columns) != 2 {
		t.Errorf("got the tables %v and the columns %v", result.Tables, result.Columns)
	}
	for _, d := range result.Dependencies {
		if isFile := d.Target == "table:LOG"; d.Resolution != model.ResolutionExact || d.AllColumns != isFile {
			t.Errorf("got %+v", d)
		}
	}
	project := writeProject(t, files)
	for target, affected := range map[string]string{"table:ORDERS": "program:APP program:OTHER", "column:ORDERS.ID": "program:APP program:OTHER", "table:LOG": "program:APP"} {
		got, err := Analyze(project, Options{Target: &target})
		noError(t, err)
		var items []string
		for _, item := range got.Impact.Items {
			items = append(items, item.EntityID)
		}
		if strings.Join(items, " ") != affected {
			t.Errorf("%s: got %v, want %s", target, items, affected)
		}
	}
	if result, err := Analyze(project, Options{Target: new("table:ARCHIVE.ORDERS")}); err == nil {
		t.Errorf("the table of the duplicate is a target: %+v", result.Impact)
	}
}
