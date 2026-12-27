package rpgle

import (
	"fmt"
	"strings"
	"testing"
)

// The first line has no semicolon. The statement on the second one is kept.
func TestMissingSemicolonInCode(t *testing.T) {
	for _, first := range []string{
		"x = 1", "x = calculateTotal()", "x += y", "ctl-opt dftactgrp(*no)", "ctl-opt", "a.b(1).c = 'x'", "realCall(1)", "callp send(a)", "callp(e) send(a)", "eval x = 1", "eval(h) x = 1", "eval-corr a = b",
		"if x > 1", "if (x)", "if(x)", "if (a)", "if(a + b)", "open = 1", "elseif isValid(id)", "when x = y", "dow not %eof(F)", "dou x", "for i = 1 to 10", "for-each a in b", "return x", "return (x)", "x = %char(y)", "x = *on",
		"else", "endif", "enddo", "endfor", "endmon", "endsl", "iter", "leave", "leavesr", "monitor", "other", "on-error 100", "%subst(a:1) = b", "*inlr = *on", "clear x", "read F", "word",
	} {
		for _, second := range []string{
			"realCall();", "y = 2;", "y = realCall();", "a.b = 1;", "a(1) = 2;", "a(1).b(2) = 3;", "%subst(a : 1) = b;", "*inlr = *on;", "*in(5) = *on;", "*IN03 = *off;", "read FILE;", "read(e) FILE;", "if a = b;", "endif;", "return;", "chain (a) F;", "y += 1;", "text = 1;",
		} {
			for _, blank := range []string{"\n", "\n\n  // comment\n    "} {
				text := freeLine + first + blank + second
				line := 2 + strings.Count(blank, "\n")
				p := parse("a.rpgle", text)
				checkUnit(t, text, Parse(sourceFile("a.rpgle"), text))
				if got, want := describeDiagnostics(p.diagnostics), "SYNTAX_ERROR@2-2 "+missingSemicolon; got != want {
					t.Errorf("%q: got %q, want %q", text, got, want)
				}
				if got, want := describeCode(p.code), fmt.Sprintf(": RPG@%d-%d ", line, line); !strings.HasPrefix(got, want) || strings.Contains(got, "\n") {
					t.Errorf("%q: got %q", text, got)
				}
				want := ""
				if strings.Contains(second, "realCall") {
					want = fmt.Sprintf("CALLS REALCALL @%d-%d", line, line)
				} else if strings.HasPrefix(second, "a(1)") {
					want = fmt.Sprintf("CALLS A @%d-%d", line, line)
				}
				if got := describeReferences(Parse(sourceFile("a.rpgle"), text).References); got != want {
					t.Errorf("%q: got references %q, want %q", text, got, want)
				}
			}
		}
	}
}

// Nothing is missing in these statements, or it cannot be told.
func TestContinuedStatements(t *testing.T) {
	for _, source := range []string{
		"total = price\n    + tax;", "total =\n    calculatePrice(\n        quantity :\n        price\n    );", "if isValid(id)\n    and hasAccess(user);", "if a\n  or b\n  and not c;", "if a\n  in %list(b : c);", "if a\n  in codes;",
		"x = a +\n  b;", "x\n  = 1;", "x =\n  1;", "x = f\n  (a);", "x = f(a\n  b c);", "x = a.\n  b;", "x = a\n  .b;", "x = a\n  * b;", "x = a\n  * b = c;", "x = a\n  *b;", "x = a\n  * inlr = b;", "x = a\n  *inventory = b;", "x = a\n  *rate = b;", "dsply a\n  %time();", "read F\n  a.b;",
		"if a and\n  b(c) or\n  not\n  d;", "if a and\n  b = c;", "for i = 1 to\n  n by\n  step(1);", "for-each a in\n  list(b);", "chain key(a) or\n  b = 1;",
		"for i = 1\n  to 10\n  by 2;", "for i = 9\n  downto 1;", "for\n  i = 1 to 2;", "for-each a\n  in b;",
		"callp\n  send(a);", "callp(e)\n  send(a);", "eval\n  x = 1;", "eval(h)\n  x = 1;", "if\n  a = b;", "if(m)\n  a = b;", "return\n  a;", "return\n  f();", "return\n  a = b;", "return(h)\n  a;",
		"chain (a : b)\n  FILE\n  row;", "chain\n  key FILE;", "chain(e)\n  getKey()\n  FILE;", "chain getKey()\n  FILE\n  rows(1);", "dsply text\n  reply;", "dsply\n  getText();", "read FILE\n  test;", "read FILE\n  next;", "read\n  open;", "clear\n  rows(1);",
		"write REC\n  row;", "update REC\n  %fields(a : b);", "in *lock\n  AREA;", "exsr\n  part;", "except\n  TOTALS;", "sorta\n  items;", "on-error\n  100;", "on-error 100\n  : 200;", "on-exit\n  isEnd;",
		"xml-into row\n  %xml(a : 'doc=file')\n;", "data-into row\n  %data(a)\n  %parser('P');", "snd-msg *info\n  'text'\n  %target(*caller);", "select\n  code;",
		"ctl-opt\n  dftactgrp(*no)\n  actgrp('A')\n  main\n  (a);", "ctl-opt option(*srcstmt\n  : *nodebugio) bnddir('A'\n : 'B');", "dsply 'a' +\n  b;", "dsply a\n  * b;",
	} {
		text := freeLine + source
		p := parse("a.rpgle", text)
		checkUnit(t, text, Parse(sourceFile("a.rpgle"), text))
		if len(p.diagnostics) != 0 || len(p.code) != 1 {
			t.Errorf("%q: got\n%s\n%s", text, describeDiagnostics(p.diagnostics), describeCode(p.code))
		}
	}
}

func TestReferencesAfterMissingSemicolons(t *testing.T) {
	missing := func(lines ...int) (diagnostics []string) {
		for _, line := range lines {
			diagnostics = append(diagnostics, fmt.Sprintf("SYNTAX_ERROR@%d-%d %s", line, line, missingSemicolon))
		}
		return diagnostics
	}
	checkReferencesFree(t, []referenceCase{
		{"assignment", "x = 1\ny = 2;\nrealCall();", []string{"CALLS REALCALL @4-4"}, missing(2)},
		{"two calls", "x = calculateTotal()\nprintInvoice();", []string{"CALLS PRINTINVOICE @3-3"}, missing(2)},
		{"several", "a()\nb()\nif c()\nd();\ne()\n*inlr = *on\nreturn;", []string{"CALLS D @5-5"}, missing(2, 3, 4, 6, 7)},
		{"operands that follow each other", "read ORDERS\nprocess();\nchain (key(1)) ORDERS\nif %found();\nclear row\nrow.id = 1;\nexcept\nrealCall();\ncommit\nx = 1;\non-error\nx = 1;\nreturn\nendif;\nselect\nwhen a();\nread ORDERS\nother;",
			[]string{"CALLS PROCESS @3-3", "CALLS REALCALL @9-9", "CALLS A @17-17"}, missing(2, 4, 6, 8, 10, 12, 14, 16, 18)},
		{"two in a row", "read ORDERS\nrealCall()\nopen = 1\nprocess(1);\nx = 1\nto = 2;\nread ORDERS\na.;", []string{"CALLS PROCESS @5-5"}, missing(2, 3, 4, 6, 8)},
		{"control statement", "ctl-opt dftactgrp(*no)\n  actgrp(*new)\nrealCall();\nctl-opt nomain\ntext = 'a';", []string{"CALLS REALCALL @4-4"},
			[]string{"SYNTAX_ERROR@2-3 " + missingSemicolon, "SYNTAX_ERROR@5-5 " + missingSemicolon}},
		{"before a declaration", "a()\nb()\ndcl-s c ind;\nd();", []string{"CALLS D @5-5"}, []string{"SYNTAX_ERROR@2-3 " + missingSemicolon}},
		{"scope", "dcl-proc p;\n  x = 1\n  a();\nend-proc;\nb();", []string{"P: CALLS A @4-4", "CALLS B @6-6"}, missing(3)},
		{"multiline", "x = a\n  + b(\n  c)\nd();", []string{"CALLS D @5-5"}, []string{"SYNTAX_ERROR@2-4 " + missingSemicolon}},
		// It cannot be told whether the last line is an operand. No call is lost.
		{"ambiguous", "return\na();\nread ORDERS\nb(1);\nx =\nc();", []string{"CALLS A @2-3", "CALLS B @4-5", "CALLS C @6-7"}, nil},
	})
}
