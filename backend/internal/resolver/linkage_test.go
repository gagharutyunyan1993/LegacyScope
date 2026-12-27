package resolver

import (
	"slices"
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

func TestDynamicCalls(t *testing.T) {
	const callIt = "dcl-pr p extpgm(TARGET) end-pr;\np();"
	checkCalls(t, []callCase{
		{"variable", a("dcl-s target char(10) inz('A');\n" + callIt), "A.rpgle:4 DYNAMIC_CALL"},
		{"every call", a("dcl-s target char(10);\n" + callIt + "\np();"), "A.rpgle:4 DYNAMIC_CALL\nA.rpgle:5 DYNAMIC_CALL"},
		{"parameter", a("dcl-pi A;\n  target char(10);\nend-pi;\n" + callIt), "A.rpgle:6 DYNAMIC_CALL"},
		{"pointer to a procedure", a("dcl-s target pointer(*proc);\ndcl-pr p extproc(target) end-pr;\np();"), "A.rpgle:4 DYNAMIC_CALL"},
		{"number", a("dcl-c TARGET 5;\n" + callIt), "A.rpgle:4 DYNAMIC_CALL"},
		{"expression", a("dcl-c TARGET 'A' + 'B';\n" + callIt), "A.rpgle:4 DYNAMIC_CALL"},
		{"library without a program", a("dcl-c TARGET 'LIB/ ';\n" + callIt), "A.rpgle:4 DYNAMIC_CALL"},
		{"subfield", a("dcl-ds names;\n  target char(10);\nend-ds;\n" + callIt), "A.rpgle:6 DYNAMIC_CALL"},
		{"qualified subfield", a("dcl-ds names qualified;\n  target char(10);\nend-ds;\ndcl-pr p extpgm(names.target) end-pr;\np();"), "A.rpgle:6 DYNAMIC_CALL"},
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
