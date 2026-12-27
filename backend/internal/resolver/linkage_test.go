package resolver

import (
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

func TestExternalPrograms(t *testing.T) {
	calls := call(t, a("dcl-pr pay extpgm('BILLING/Payment');\nend-pr;\npay();\npay();\ndcl-pr again extpgm('PAYMENT');\nend-pr;\nx = again(1) + pay(2);", source("B.rpgle", "dcl-pr payment extpgm;\nend-pr;\npayment();"))...)
	want := `A.rpgle:4 program:A -> program:PAYMENT EXACT
A.rpgle:5 program:A -> program:PAYMENT EXACT
A.rpgle:8 program:A -> program:PAYMENT EXACT
B.rpgle:4 program:B -> program:PAYMENT EXACT
A.rpgle:4 UNKNOWN_PROGRAM
A.rpgle:5 UNKNOWN_PROGRAM
A.rpgle:8 UNKNOWN_PROGRAM
B.rpgle:4 UNKNOWN_PROGRAM`
	if got := describeCalls(calls); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if want := []model.Program{{ID: "program:PAYMENT", Name: "PAYMENT", External: true}}; !slices.Equal(calls.Programs, want) || calls.Procedures != nil {
		t.Errorf("got %s", toJSON(t, calls))
	}
	if got, want := calls.Diagnostics[0].Message, "Program PAYMENT is called, but its source is not in the project."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// The message names files that could contain the program.
func TestProgramsThatWereNotAnalyzed(t *testing.T) {
	const text = "dcl-pr b extpgm end-pr;\nb();"
	const start = "Program B is called, but no analyzed file defines it. "
	for _, tt := range []struct {
		others []Source
		want   string
	}{
		{[]Source{skipped("old/b.cbl")}, start + `"old/b.cbl" has the same name, but was not analyzed.`},
		{[]Source{failed("B.rpgle"), skipped("a/B.pgm.clle")}, start + `"B.rpgle" and "a/B.pgm.clle" have the same name, but were not analyzed.`},
		{[]Source{skipped("d/B.cbl"), skipped("c/B.cbl"), limited("b/B.rpgle"), failed("e/B.rpgle")}, start + `"b/B.rpgle" and 3 other files have the same name, but were not analyzed.`},
		{[]Source{failed("B.rpgleinc"), skipped("BB.cbl"), skipped("B/A.cbl"), source("c.rpgleinc", "/copy x/B.rpg"), skipped("x/B.rpg")}, "Program B is called, but its source is not in the project."},
	} {
		calls := call(t, a(text, tt.others...)...)
		if len(calls.Diagnostics) != 1 || calls.Diagnostics[0].Code != model.DiagnosticUnknownProgram || calls.Diagnostics[0].Message != tt.want || len(calls.Programs) != 1 || len(calls.Dependencies) != 1 {
			t.Errorf("got %s, want %s", toJSON(t, calls), tt.want)
		}
	}
}

func TestExternalProcedures(t *testing.T) {
	calls := call(t, a("dcl-pr mail extproc('sendMail') end-pr;\ndcl-pr other1 extproc('SENDMAIL') end-pr;\ndcl-pr plain end-pr;\nmail();\nmail();\nother1();\nplain();",
		source("C.rpgle", "dcl-pr mail extproc('sendMail') end-pr;\nmail();"), source("B.rpgle", "dcl-proc sendMail export; end-proc;\ndcl-proc plain; end-proc;"), source("PLAIN.rpgle", ""))...)
	want := `A.rpgle:5 program:A -> procedure:sendMail EXACT
A.rpgle:6 program:A -> procedure:sendMail EXACT
A.rpgle:7 program:A -> procedure:B.SENDMAIL EXACT
A.rpgle:8 program:A -> procedure:PLAIN EXACT
C.rpgle:3 program:C -> procedure:sendMail EXACT
A.rpgle:5 UNKNOWN_PROCEDURE
A.rpgle:6 UNKNOWN_PROCEDURE
A.rpgle:8 UNKNOWN_PROCEDURE
C.rpgle:3 UNKNOWN_PROCEDURE`
	if got := describeCalls(calls); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if want := []model.Procedure{{ID: "procedure:sendMail", Name: "sendMail", External: true}, {ID: "procedure:PLAIN", Name: "PLAIN", External: true}}; !slices.Equal(calls.Procedures, want) || calls.Programs != nil {
		t.Errorf("got %s", toJSON(t, calls))
	}
	if got, want := calls.Diagnostics[0].Message, "Procedure sendMail is called, but its source is not in the project."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNamesInConstants(t *testing.T) {
	pay := source("PAYMENT.rpgle", "")
	const callIt = "dcl-pr p extpgm(TARGET) end-pr;\np();"
	checkCalls(t, []callCase{
		{"program", a("dcl-c TARGET 'PAYMENT';\n"+callIt, pay), "A.rpgle:4 program:A -> program:PAYMENT EXACT"},
		{"library and blanks", a("dcl-c TARGET const(' LIB / payment  ');\n"+callIt, pay), "A.rpgle:4 program:A -> program:PAYMENT EXACT"},
		{"declared later", a(callIt+"\ndcl-c TARGET '*LIBL/PAYMENT';", pay), "A.rpgle:3 program:A -> program:PAYMENT EXACT"},
		{"external program", a("dcl-c TARGET 'LIB/OTHER';\n" + callIt), "A.rpgle:4 program:A -> program:OTHER EXACT\nA.rpgle:4 UNKNOWN_PROGRAM"},
		{"procedure", a("dcl-c TARGET 'sendMail';\ndcl-pr p extproc(TARGET) end-pr;\np();", source("B.rpgle", "dcl-proc x export; dcl-pi *n extproc('sendMail') end-pi; end-proc;")), "A.rpgle:4 program:A -> procedure:B.X EXACT"},
		{"procedure with a slash", a("dcl-c TARGET 'a/b ';\ndcl-pr p extproc(TARGET) end-pr;\np();"), "A.rpgle:4 program:A -> procedure:a/b  EXACT\nA.rpgle:4 UNKNOWN_PROCEDURE"},
		{"local constant", a("dcl-c TARGET 'OTHER';\ndcl-proc q;\n  dcl-c TARGET 'PAYMENT';\n  "+callIt+"\nend-proc;", pay), "A.rpgle:6 procedure:A.Q -> program:PAYMENT EXACT"},
		{"constant in a copybook", a("/copy b.rpgleinc\n"+callIt, pay, source("b.rpgleinc", "dcl-c TARGET 'PAYMENT';")), "A.rpgle:4 program:A -> program:PAYMENT EXACT"},
		{"constant and prototype in a copybook", a("/copy b.rpgleinc\ndcl-c TARGET 'OTHER';\np();", pay, source("b.rpgleinc", "dcl-c TARGET 'PAYMENT';\ndcl-pr p extpgm(TARGET) end-pr;")), "A.rpgle:4 program:A -> program:PAYMENT EXACT"},
		// The prototype gets the constant of the program that includes it.
		{"prototype in a copybook", a("dcl-c TARGET 'PAYMENT';\n/copy b.rpgleinc\np();", pay, source("b.rpgleinc", "dcl-pr p extpgm(TARGET) end-pr;"), source("C.rpgle", "/copy d.rpgleinc\n/copy b.rpgleinc\np();"), source("d.rpgleinc", "dcl-c TARGET 'A';"), source("E.rpgle", "/copy b.rpgleinc\np();")),
			"A.rpgle:4 program:A -> program:PAYMENT EXACT\nC.rpgle:4 program:C -> program:A EXACT\nE.rpgle:3 UNKNOWN_SYMBOL"},
	})
}

// A copybook with a prototype belongs to the procedure that includes it, so
// its external name can be a constant of this procedure.
func TestNamesInProceduresWithIncludes(t *testing.T) {
	const (
		foo     = "dcl-proc foo;\n  dcl-c TARGET 'ALPHA';\n  /copy api.rpgleinc\n  doWork();\nend-proc;\n" // 5 lines
		bar     = "dcl-proc bar;\n  dcl-c TARGET 'BETA';\n  /copy api.rpgleinc\n  doWork();\nend-proc;\n"
		noNames = "dcl-proc foo;\n  /copy api.rpgleinc\n  doWork();\nend-proc;\n"
		global  = "dcl-c TARGET 'DEFAULT';\n"
		header  = "/copy api.rpgleinc\n"
	)
	api := source("api.rpgleinc", "dcl-pr doWork extpgm(TARGET) end-pr;")
	tests := []callCase{
		{"two constants", a(foo+bar, api), "A.rpgle:5 procedure:A.FOO -> program:ALPHA EXACT\nA.rpgle:10 procedure:A.BAR -> program:BETA EXACT"},
		{"global constant", a(global+foo+bar, api), "A.rpgle:6 procedure:A.FOO -> program:ALPHA EXACT\nA.rpgle:11 procedure:A.BAR -> program:BETA EXACT"},
		{"other order", a(global+bar+foo, api), "A.rpgle:6 procedure:A.BAR -> program:BETA EXACT\nA.rpgle:11 procedure:A.FOO -> program:ALPHA EXACT"},
		{"variable", a(global+strings.Replace(foo, "dcl-c TARGET 'ALPHA'", "dcl-s TARGET char(10)", 1)+bar, api), "A.rpgle:11 procedure:A.BAR -> program:BETA EXACT\nA.rpgle:6 DYNAMIC_CALL"},
		{"no constant", a(noNames+bar, api), "A.rpgle:9 procedure:A.BAR -> program:BETA EXACT\nA.rpgle:4 UNKNOWN_SYMBOL"},
		{"only a global constant", a(global+noNames+bar, api), "A.rpgle:5 procedure:A.FOO -> program:DEFAULT EXACT\nA.rpgle:10 procedure:A.BAR -> program:BETA EXACT"},
		{"constant in the copybook", a(global+foo+bar, source("api.rpgleinc", "dcl-c TARGET 'OWN';\ndcl-pr doWork extpgm(TARGET) end-pr;")), "A.rpgle:6 procedure:A.FOO -> program:OWN EXACT\nA.rpgle:11 procedure:A.BAR -> program:OWN EXACT"},
		{"constant in a copybook of the copybook", a(global+foo, source("api.rpgleinc", "/copy names.rpgleinc\ndcl-pr doWork extpgm(TARGET) end-pr;"), source("names.rpgleinc", "dcl-c TARGET 'OWN';")), "A.rpgle:6 procedure:A.FOO -> program:OWN EXACT"},

		// The prototype belongs to the file, whatever the calling procedure declares.
		{"include of the file", a(header+global+strings.ReplaceAll(foo+bar, "  /copy api.rpgleinc\n", ""), api), "A.rpgle:6 procedure:A.FOO -> program:DEFAULT EXACT\nA.rpgle:10 procedure:A.BAR -> program:DEFAULT EXACT"},
		{"include of the file without a constant", a(header+strings.ReplaceAll(foo, "  /copy api.rpgleinc\n", ""), api), "A.rpgle:5 UNKNOWN_SYMBOL"},
		{"other include in the procedure", a(header+global+strings.ReplaceAll(foo, "api", "other"), api, source("other.rpgleinc", "dcl-s x ind;")), "A.rpgle:7 procedure:A.FOO -> program:DEFAULT EXACT"},
		{"prototype of the file", a("dcl-pr doWork extpgm(TARGET) end-pr;\n"+global+strings.ReplaceAll(foo, "api", "other"), source("other.rpgleinc", "dcl-c TARGET 'BETA';")), "A.rpgle:7 procedure:A.FOO -> program:DEFAULT EXACT"},
		{"includes of the file and of a procedure", a(header+global+foo+strings.ReplaceAll(bar, "  /copy api.rpgleinc\n", ""), api), "A.rpgle:7 procedure:A.FOO -> program:ALPHA EXACT\nA.rpgle:11 procedure:A.BAR -> program:DEFAULT EXACT"},

		{"nested copybook", a(global+strings.ReplaceAll(foo+bar, "api", "outer"), api, source("outer.rpgleinc", header)), "A.rpgle:6 procedure:A.FOO -> program:ALPHA EXACT\nA.rpgle:11 procedure:A.BAR -> program:BETA EXACT"},
		{"constant in the outer copybook", a(global+strings.ReplaceAll(noNames, "api", "outer"), api, source("outer.rpgleinc", header+"dcl-c TARGET 'ALPHA';")), "A.rpgle:5 procedure:A.FOO -> program:ALPHA EXACT"},
		{"cycle of copybooks", a(global+strings.ReplaceAll(foo, "api", "outer"), source("api.rpgleinc", "/copy outer.rpgleinc\ndcl-pr doWork extpgm(TARGET) end-pr;"), source("outer.rpgleinc", header)), "A.rpgle:6 procedure:A.FOO -> program:ALPHA EXACT"},
		// A becomes a copybook, but the prototype is still its own.
		{"file that includes itself", a(strings.ReplaceAll(foo, "api", "outer")+"dcl-pr doWork extpgm(TARGET) end-pr;", source("outer.rpgleinc", "/copy A.rpgle")), "A.rpgle:5 UNKNOWN_SYMBOL"},
		{"procedures in a copybook", a("/copy b.rpgleinc", api, source("b.rpgleinc", global+foo+bar)), "b.rpgleinc:6 procedure:@b.rpgleinc:FOO -> program:ALPHA EXACT\nb.rpgleinc:11 procedure:@b.rpgleinc:BAR -> program:BETA EXACT"},

		// The constants are in copybooks that the procedures include, too.
		{"constants in copybooks", a(global+"dcl-proc foo;\n  /copy one.rpgleinc\n  /copy api.rpgleinc\n  doWork();\nend-proc;\ndcl-proc bar;\n  /copy two.rpgleinc\n  /copy api.rpgleinc\n  doWork();\nend-proc;", api, source("one.rpgleinc", "dcl-c TARGET 'ALPHA';"), source("two.rpgleinc", "dcl-c TARGET 'BETA';")),
			"A.rpgle:6 procedure:A.FOO -> program:ALPHA EXACT\nA.rpgle:11 procedure:A.BAR -> program:BETA EXACT"},
		{"constants in copybooks for local prototypes", a(global+"dcl-proc foo;\n  /copy one.rpgleinc\n  dcl-pr doWork extpgm(TARGET) end-pr;\n  doWork();\nend-proc;\ndcl-proc bar;\n  /copy two.rpgleinc\n  dcl-pr doWork extpgm(TARGET) end-pr;\n  doWork();\nend-proc;", source("one.rpgleinc", "dcl-c TARGET 'ALPHA';"), source("two.rpgleinc", "dcl-c TARGET 'BETA';")),
			"A.rpgle:6 procedure:A.FOO -> program:ALPHA EXACT\nA.rpgle:11 procedure:A.BAR -> program:BETA EXACT"},
	}
	names := []string{"DEFAULT", "ALPHA", "BETA", "OWN"}
	for _, tt := range tests {
		for _, kind := range []string{"extpgm", "extproc"} {
			t.Run(tt.name+"/"+kind, func(t *testing.T) {
				want := tt.want
				var sources []Source
				module := ""
				for _, name := range names {
					if kind == "extpgm" {
						sources = append(sources, source(name+".rpgle", ""))
					}
					module += "dcl-proc " + name + " export; end-proc;\n"
				}
				if kind == "extproc" {
					sources = append(sources, source("MODULE.rpgle", module))
					want = strings.ReplaceAll(want, "-> program:", "-> procedure:MODULE.")
				}
				for _, s := range tt.sources {
					sources = append(sources, withLinkage(s, kind))
				}
				if got := describeCalls(call(t, sources...)); got != want {
					t.Errorf("got\n%s\nwant\n%s", got, want)
				}
			})
		}
	}
}

// withLinkage returns a copy of the source that has prototypes for programs or
// for procedures.
func withLinkage(s Source, kind string) Source {
	if kind == "extpgm" {
		return s
	}
	unit := *s.Unit
	unit.Declarations = slices.Clone(unit.Declarations)
	for i, d := range unit.Declarations {
		if d.Kind == model.DeclarationPrototype {
			unit.Declarations[i].Linkage = new(model.LinkageProcedure)
		}
	}
	s.Unit = &unit
	return s
}

// Only the first declaration counts, and with it its external name.
func TestSymbolicNamesOfDuplicates(t *testing.T) {
	const names = "dcl-c ONE 'z';\ndcl-c TWO 'y';\n"
	checkCalls(t, []callCase{
		{"prototypes", a(names + "dcl-pr p extproc(ONE) end-pr;\ndcl-pr p extproc(TWO) end-pr;\np();"), "A.rpgle:6 program:A -> procedure:z EXACT\nA.rpgle:6 UNKNOWN_PROCEDURE"},
		{"variable and prototype", a(names + "dcl-s p ind dim(5);\ndcl-pr p extproc(TWO) end-pr;\nx = p(1);"), ""},
		{"procedures", a(names + "dcl-proc p export; dcl-pi *n extproc(ONE) end-pi; end-proc;\ndcl-proc p export; dcl-pi *n extproc(TWO) end-pi; end-proc;\ndcl-pr q extproc('z') end-pr;\ndcl-pr r extproc('y') end-pr;\nq();\nr();"),
			"A.rpgle:8 program:A -> procedure:A.P EXACT\nA.rpgle:9 program:A -> procedure:y EXACT\nA.rpgle:9 UNKNOWN_PROCEDURE"},
		// The name that the program declares would be used if that of the copybook were not found.
		{"name after a duplicate", a("/copy b.rpgleinc\ndcl-c ONE 'wrong';\nq();", failed("0.rpgle"), source("b.rpgleinc", names+"dcl-s p ind;\ndcl-pr p extproc(TWO) end-pr;\ndcl-pr q extproc(ONE) end-pr;")), "A.rpgle:4 program:A -> procedure:z EXACT\nA.rpgle:4 UNKNOWN_PROCEDURE"},
		{"prototype in a duplicate", a(names + "dcl-proc p; end-proc;\ndcl-proc p; dcl-pr q extproc(ONE) end-pr; /copy b.rpgleinc\n q(); end-proc;"), ""},
		{"include in a duplicate", a(names+"dcl-pr q extpgm(ONE) end-pr;\ndcl-proc p; q(); end-proc;\ndcl-proc p;\n/copy b.rpgleinc\nend-proc;", source("b.rpgleinc", "dcl-c ONE 'x';")), "A.rpgle:5 procedure:A.P -> program:Z EXACT\nA.rpgle:5 UNKNOWN_PROGRAM"},
	})
}

// An exported procedure takes its external name from its own includes first.
func TestSymbolicExportWithIncludes(t *testing.T) {
	calls := call(t, a("dcl-c theName 'z';\ndcl-proc p export;\n  /copy one.rpgleinc\n  dcl-pi *n extproc(theName) end-pi;\nend-proc;\ndcl-proc q export;\n  /copy two.rpgleinc\n  dcl-pi *n extproc(theName) end-pi;\nend-proc;",
		source("one.rpgleinc", "dcl-c theName 'first';"), source("two.rpgleinc", "dcl-c theName 'second';"))...)
	if want := []ResolvedExport{{"procedure:A.P", "first"}, {"procedure:A.Q", "second"}}; !slices.Equal(calls.Exports, want) {
		t.Errorf("got %v, want %v", calls.Exports, want)
	}
}

func TestDynamicCalls(t *testing.T) {
	const callIt = "dcl-pr p extpgm(TARGET) end-pr;\np();"
	checkCalls(t, []callCase{
		{"variable", a("dcl-s target char(10) inz('A');\n" + callIt), "A.rpgle:4 DYNAMIC_CALL"},
		{"every call", a("dcl-s target char(10);\n" + callIt + "\np();"), "A.rpgle:4 DYNAMIC_CALL\nA.rpgle:5 DYNAMIC_CALL"},
		{"parameter", a("dcl-pi A;\n  target char(10);\nend-pi;\n" + callIt), "A.rpgle:6 DYNAMIC_CALL"},
		{"pointer to a procedure", a("dcl-s target pointer(*proc);\ndcl-pr p extproc(target) end-pr;\np();"), "A.rpgle:4 DYNAMIC_CALL"},
		{"number", a("dcl-c TARGET 5;\n" + callIt), "A.rpgle:4 DYNAMIC_CALL"},
		{"expression", a("dcl-c TARGET 'A' + 'B';\n" + callIt), "A.rpgle:4 DYNAMIC_CALL"},
		{"subfield", a("dcl-ds names;\n  target char(10);\nend-ds;\n" + callIt), "A.rpgle:6 DYNAMIC_CALL"},
		{"qualified subfield", a("dcl-ds names qualified;\n  target char(10);\nend-ds;\ndcl-pr p extpgm(names.target) end-pr;\np();"), "A.rpgle:6 DYNAMIC_CALL"},
		{"subfield of a constant", a("dcl-c names 'A';\ndcl-pr p extpgm(names.target) end-pr;\np();"), "A.rpgle:4 DYNAMIC_CALL"},
		{"procedure", a("dcl-proc target; end-proc;\n" + callIt), "A.rpgle:4 DYNAMIC_CALL"},
		{"variable of the including program", a("dcl-s target char(10);\n/copy b.rpgleinc\np();", source("b.rpgleinc", "dcl-pr p extpgm(TARGET) end-pr;")), "A.rpgle:4 DYNAMIC_CALL"},

		{"not declared", a(callIt), "A.rpgle:3 UNKNOWN_SYMBOL"},
		{"structure is not declared", a("dcl-s target char(10);\ndcl-pr p extpgm(names.target) end-pr;\np();"), "A.rpgle:4 UNKNOWN_SYMBOL"},
		{"declared in the calling procedure", a("dcl-pr p extpgm(TARGET) end-pr;\ndcl-proc q;\n  dcl-c TARGET 'A';\n  p();\nend-proc;"), "A.rpgle:5 UNKNOWN_SYMBOL"},
	})
	for _, tt := range [][2]string{
		{"dcl-s target char(10);\ndcl-pr p extpgm(target) end-pr;\np();", `"P" calls the program whose name is in "TARGET". This name is known only at run time.`},
		{"dcl-ds names qualified; target pointer(*proc); end-ds;\ndcl-pr p extproc(names.target) end-pr;\np();", `"P" calls the procedure whose name is in "NAMES.TARGET". This name is known only at run time.`},
		{"dcl-pr p extpgm(target) end-pr;\np();", `"P" calls the program whose name is in "TARGET", but "TARGET" is not declared.`},
		{"dcl-pr p extproc(names.target) end-pr;\np();", `"P" calls the procedure whose name is in "NAMES.TARGET", but "NAMES" is not declared.`},
	} {
		if calls := call(t, a(tt[0])...); len(calls.Diagnostics) != 1 || calls.Diagnostics[0].Message != tt[1] {
			t.Errorf("got %s, want %s", toJSON(t, calls.Diagnostics), tt[1])
		}
	}
}

// The text of a constant is known, so a call through it is not dynamic, even
// if the text is no name.
func TestInvalidExternalNames(t *testing.T) {
	program := func(value string) []Source {
		return a("dcl-c TARGET " + value + ";\ndcl-pr p extpgm(TARGET) end-pr;\np();\np();")
	}
	procedure := func(value string) []Source {
		return a("dcl-c TARGET " + value + ";\ndcl-pr p extproc(TARGET) end-pr;\np();")
	}
	const twice = "A.rpgle:4 UNSUPPORTED_SYNTAX\nA.rpgle:5 UNSUPPORTED_SYNTAX"
	const export = "\ndcl-proc x export; dcl-pi *n extproc(theName) end-pi; end-proc;\nx();"
	checkCalls(t, []callCase{
		{"empty program", program("''"), twice},
		{"empty program in const", program("const('')"), twice},
		{"blank program", program("'  '"), twice},
		{"library without a program", program("'LIB/'"), twice},
		{"library and blanks", program("'LIB/  '"), twice},
		{"only a slash", program("'/'"), twice},
		{"empty procedure", procedure("''"), "A.rpgle:4 UNSUPPORTED_SYNTAX"},
		{"blank procedure", procedure("'  '"), "A.rpgle:4 UNSUPPORTED_SYNTAX"},

		// Only names of programs have a library.
		{"procedure with a slash", procedure("'Lib/'"), "A.rpgle:4 program:A -> procedure:Lib/ EXACT\nA.rpgle:4 UNKNOWN_PROCEDURE"},
		{"procedure with blanks", procedure("' Tax '"), "A.rpgle:4 program:A -> procedure: Tax  EXACT\nA.rpgle:4 UNKNOWN_PROCEDURE"},

		{"constant in a copybook", a("/copy b.rpgleinc\np();", source("b.rpgleinc", "dcl-c TARGET '';\ndcl-pr p extpgm(TARGET) end-pr;")), "A.rpgle:3 UNSUPPORTED_SYNTAX"},
		{"constant of the including program", a("/copy b.rpgleinc\ndcl-c TARGET '';\np();", source("b.rpgleinc", "dcl-pr p extpgm(TARGET) end-pr;")), "A.rpgle:4 UNSUPPORTED_SYNTAX"},
		{"never called", a("dcl-c TARGET '';\ndcl-pr p extpgm(TARGET) end-pr;"), ""},
		{"empty export", a("dcl-c theName '';" + export), "A.rpgle:4 program:A -> procedure:A.X EXACT\nA.rpgle:3 UNSUPPORTED_SYNTAX"},
		{"blank export", a("dcl-c theName ' ';" + export), "A.rpgle:4 program:A -> procedure:A.X EXACT\nA.rpgle:3 UNSUPPORTED_SYNTAX"},
		{"export with a slash", a("dcl-c theName 'Lib/';"+export, source("B.rpgle", "dcl-pr q extproc('Lib/') end-pr;\nq();")), "A.rpgle:4 program:A -> procedure:A.X EXACT\nB.rpgle:3 program:B -> procedure:A.X EXACT"},
	})
	for _, tt := range [][2]string{
		{"dcl-c TARGET 'LIB/';\ndcl-pr p extpgm(TARGET) end-pr;\np();", `"P" calls the program whose name is in "TARGET", but the text of this constant is not a supported name.`},
		{"dcl-c TARGET '';\ndcl-proc x export; dcl-pi *n extproc(TARGET) end-pi; end-proc;", `The external name of procedure "X" is in "TARGET", but the text of this constant is not a supported name.`},
	} {
		if calls := call(t, a(tt[0])...); len(calls.Diagnostics) != 1 || calls.Diagnostics[0].Message != tt[1] || len(calls.Exports)+len(calls.Programs)+len(calls.Procedures) > 0 {
			t.Errorf("got %s, want %s", toJSON(t, calls), tt[1])
		}
	}
}

// FuzzExternalNames checks that a text means the same program or procedure in
// a literal and in a constant, or is not supported in both.
func FuzzExternalNames(f *testing.F) {
	for _, text := range []string{"PGM", "LIB/PGM", "*LIBL/pgm", " LIB / PGM ", "", " ", "/", "LIB/", "a'b", "sendMail", "größe", "A.B"} {
		f.Add(text, true)
		f.Add(text, false)
	}
	f.Fuzz(func(t *testing.T, text string, isProgram bool) {
		if len(text) > 100 || strings.ContainsAny(text, "\r\n") {
			return
		}
		quoted, keyword := "'"+strings.ReplaceAll(text, "'", "''")+"'", "extproc"
		if isProgram {
			keyword = "extpgm"
		}
		meaning := func(code string) string {
			file := source("X.rpgle", code)
			calls := call(t, file)
			targets := ""
			for _, d := range calls.Dependencies {
				targets += d.Target
			}
			isUnsupported := slices.ContainsFunc(slices.Concat(file.Unit.Diagnostics, calls.Diagnostics), func(d model.Diagnostic) bool { return d.Code == model.DiagnosticUnsupportedSyntax })
			if isUnsupported == (targets != "") {
				t.Fatalf("%q: targets %q and diagnostics %s", code, targets, toJSON(t, calls.Diagnostics))
			}
			return targets
		}
		literal, constant := meaning("dcl-pr p "+keyword+"("+quoted+") end-pr;\np();"), meaning("dcl-pr p "+keyword+"(NAME) end-pr;\np();\ndcl-c NAME "+quoted+";")
		if literal != constant {
			t.Fatalf("%q: the literal means %q, the constant %q", text, literal, constant)
		}
	})
}

func TestCommandPrograms(t *testing.T) {
	const text = "dcl-pr run extpgm('QSYS/QCMDEXC') end-pr;\nrun(command);"
	checkCalls(t, []callCase{
		{"external", a(text), "A.rpgle:3 program:A -> program:QCMDEXC EXACT\nA.rpgle:3 UNKNOWN_PROGRAM\nA.rpgle:3 DYNAMIC_CALL"},
		{"in the project", a(text, source("QCMDEXC.rpgle", "")), "A.rpgle:3 program:A -> program:QCMDEXC EXACT\nA.rpgle:3 DYNAMIC_CALL"},
		{"procedure with this name", a("dcl-pr QCMDEXC end-pr;\nQCMDEXC();"), "A.rpgle:3 program:A -> procedure:QCMDEXC EXACT\nA.rpgle:3 UNKNOWN_PROCEDURE"},
	})
	if got, want := call(t, a(text)...).Diagnostics[1].Message, "Program QCMDEXC runs a command that is known only at run time and can start other programs."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	files := resolvedFiles(t, a("dcl-pr run extpgm('RUNCMD') end-pr;\ndcl-pr other1 extpgm('QCMDEXC') end-pr;\nrun();\nother1();"))
	entities, _ := BuildEntities(files)
	calls := ResolveCalls(files, entities, Config{CommandPrograms: []string{"X", "RunCmd"}})
	if got, want := describeCalls(calls), "A.rpgle:4 program:A -> program:RUNCMD EXACT\nA.rpgle:5 program:A -> program:QCMDEXC EXACT\nA.rpgle:4 UNKNOWN_PROGRAM\nA.rpgle:4 DYNAMIC_CALL\nA.rpgle:5 UNKNOWN_PROGRAM"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestSymbolicExports(t *testing.T) {
	const export = "dcl-proc x export; dcl-pi *n extproc(theName) end-pi; end-proc;"
	calls := call(t, a("dcl-pr p extproc('calcTax') end-pr;\ndcl-pr q extproc('fromCopybook') end-pr;\np();\nq();",
		source("B.rpgle", "dcl-c theName 'calcTax';\n"+export), source("C.rpgle", "dcl-proc x export; dcl-pi *n extproc('calcTax') end-pi; end-proc;"),
		source("D.rpgle", "/copy d.rpgleinc\n"+export), source("d.rpgleinc", "dcl-c theName 'fromCopybook';"),
		source("E.rpgle", "dcl-s theName char(5);\n"+export), source("F.rpgle", export))...)
	want := `A.rpgle:4 program:A -> procedure:B.X AMBIGUOUS
A.rpgle:4 program:A -> procedure:C.X AMBIGUOUS
A.rpgle:5 program:A -> procedure:D.X EXACT
E.rpgle:3 DYNAMIC_CALL
F.rpgle:2 UNKNOWN_SYMBOL
A.rpgle:4 AMBIGUOUS_REFERENCE`
	if got := describeCalls(calls); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if want := []ResolvedExport{{"procedure:B.X", "calcTax"}, {"procedure:D.X", "fromCopybook"}}; !slices.Equal(calls.Exports, want) {
		t.Errorf("got %v, want %v", calls.Exports, want)
	}
	for i, want := range []string{
		`The external name of procedure "X" is in "THENAME". This name is known only at run time.`,
		`The external name of procedure "X" is in "THENAME", but "THENAME" is not declared.`,
	} {
		if got := calls.Diagnostics[i].Message; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// In its own file, a procedure is found by its external name, too.
func TestSymbolicExportInTheSameFile(t *testing.T) {
	checkCalls(t, []callCase{
		{"known", a("dcl-c theName 'z';\ndcl-pr p extproc('z') end-pr;\np();\ndcl-proc x export; dcl-pi *n extproc(theName) end-pi; end-proc;", source("B.rpgle", "dcl-proc x export; dcl-pi *n extproc('z') end-pi; end-proc;")), "A.rpgle:4 program:A -> procedure:A.X EXACT"},
		{"constant of the procedure", a("dcl-pr p extproc('z') end-pr;\np();\ndcl-proc x export; dcl-pi *n extproc(theName) end-pi; dcl-c theName 'z'; end-proc;"), "A.rpgle:3 program:A -> procedure:A.X EXACT"},
		{"called by its name", a("x();\ndcl-proc x export; dcl-pi *n extproc(theName) end-pi; end-proc;"), "A.rpgle:2 program:A -> procedure:A.X EXACT\nA.rpgle:3 UNKNOWN_SYMBOL"},
	})
}
