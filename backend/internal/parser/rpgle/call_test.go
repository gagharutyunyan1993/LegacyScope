package rpgle

import (
	"strings"
	"testing"
)

func TestCalls(t *testing.T) {
	checkReferencesFree(t, []referenceCase{
		{"by name", "calculateTotal();", []string{"CALLS CALCULATETOTAL @2-2"}, nil},
		{"callp", "callp printInvoice(customerId);", []string{"CALLS PRINTINVOICE @2-2"}, nil},
		{"callp with an extender", "callp(e) sendMail();\nCALLP(EM)sendMail();", []string{"CALLS SENDMAIL @2-2", "CALLS SENDMAIL @3-3"}, nil},
		{"in an expression", "total = calculatePrice(quantity : price);", []string{"CALLS CALCULATEPRICE @2-2"}, nil},
		{"nested", "total = roundAmount(\n    calculatePrice(quantity : price)\n    + calculateTax(netAmount)\n);",
			[]string{"CALLS ROUNDAMOUNT @2-5", "CALLS CALCULATEPRICE @2-5", "CALLS CALCULATETAX @2-5"}, nil},
		{"in conditions", "if isValid(customerId);\n  processOrder();\nelseif isOther(a) and not isOld(b);\nendif;\ndow hasMore();\ndou(isDone());\nselect;\nwhen isBig(x);\nendsl;",
			[]string{"CALLS ISVALID @2-2", "CALLS PROCESSORDER @3-3", "CALLS ISOTHER @4-4", "CALLS ISOLD @4-4", "CALLS HASMORE @6-6", "CALLS ISDONE @7-7", "CALLS ISBIG @9-9"}, nil},
		{"in return", "return calculateTax(amount);\nreturn(h) half(x);\nreturn (whole(x));", []string{"CALLS CALCULATETAX @2-2", "CALLS HALF @3-3", "CALLS WHOLE @4-4"}, nil},
		{"continued name", "calculate...\n    CustomerBalance(customerId);", []string{"CALLS CALCULATECUSTOMERBALANCE @2-3"}, nil},
		{"in arguments of built-in functions", "message = %trim(getCustomerName(id));", []string{"CALLS GETCUSTOMERNAME @2-2"}, nil},
		{"in keys and other operands", "chain (getKey(a) : b) CUSTOMERS;\ndsply getText();\nsetll %kds(keys : count()) FILE;\nexsr part;", []string{"CALLS GETKEY @2-2", "CALLS GETTEXT @3-3", "CALLS COUNT @4-4"}, nil},
		{"in statements that start with a keyword", "for-each item in getItems();\nendfor;\neval-corr row = readRow();\ndata-into row %data(getDocument() : 'case=any') %parser('PARSER');\non-exit isAborted(1);",
			[]string{"CALLS GETITEMS @2-2", "CALLS READROW @4-4", "CALLS GETDOCUMENT @5-5", "CALLS ISABORTED @6-6"}, indirectAt("5-5")},
		{"in loops", "for i = first() to last() by step();", []string{"CALLS FIRST @2-2", "CALLS LAST @2-2", "CALLS STEP @2-2"}, nil},
		{"scope", "a();\ndcl-proc p;\n  dcl-pi *n end-pi;\n  b();\nend-proc;\nc();", []string{"CALLS A @2-2", "P: CALLS B @5-5", "CALLS C @7-7"}, nil},
		{"every place counts", "processOrder();\nprocessOrder();\nx = calculateTax(a) + calculateTax(b);",
			[]string{"CALLS PROCESSORDER @2-2", "CALLS PROCESSORDER @3-3", "CALLS CALCULATETAX @4-4", "CALLS CALCULATETAX @4-4"}, nil},
		{"arrays are candidates", "dcl-s quantities int(10) dim(100);\nquantities(1) = 10;\ntotal = quantities(index);\nresult = calculateTotal(quantities(index));",
			[]string{"CALLS QUANTITIES @3-3", "CALLS QUANTITIES @4-4", "CALLS CALCULATETOTAL @5-5", "CALLS QUANTITIES @5-5"}, nil},
		{"arrays of data structures", "rows(1).cells(2) = x;\nrow.cells(find(2)) = y;", []string{"CALLS ROWS @2-2", "CALLS FIND @3-3"}, nil},
		// Only the context makes these words keywords.
		{"names of keywords and types", "x = date(y) + dim(z);\npacked(1);\ncallp open(a);\nx = read(b);\nx = in(1);\nx = to(1) + by(2);",
			[]string{"CALLS DATE @2-2", "CALLS DIM @2-2", "CALLS PACKED @3-3", "CALLS OPEN @4-4", "CALLS READ @5-5", "CALLS IN @6-6", "CALLS TO @7-7", "CALLS BY @7-7"}, nil},
		{"names of operators", "if in(1) and x in list(2);\nfor to(1) = by(2) to 3;\nx = y * f(1);\ndsply a by(4);", []string{"CALLS IN @2-2", "CALLS LIST @2-2", "CALLS TO @3-3", "CALLS BY @3-3", "CALLS F @4-4", "CALLS BY @5-5"}, nil},
		{"after a blank or on the next line", "calculate (a);\nx = calculate\n  (b);", []string{"CALLS CALCULATE @2-2", "CALLS CALCULATE @3-4"}, nil},
		{"in a statement with a directive", "x = a()\n/if defined(B)\n + b()\n/endif\n;", []string{"CALLS A @2-6", "CALLS B @2-6"},
			[]string{"CONDITIONAL_COMPILATION@3-3 Conditional compilation directives are not evaluated. All branches are analyzed."}},
	})
}

func TestNoCalls(t *testing.T) {
	for _, source := range []string{
		"x = %trim(name);", "x = %char(amount) + %len(text);", "if %found(CUSTOMERS);", "%subst(a : 1) = b;",
		"dcl-s a packed(11:2);", "dcl-s a varchar(100) inz(0);", "dcl-s a int(10) dim(100);", "dcl-c a const(5);", "dcl-c a (5);",
		"dcl-pr a extpgm('REPORT') end-pr;", "dcl-pr a extproc('sendMail');\nid int(10) options(*nopass);\nend-pr;", "dcl-proc a export;\ndcl-pi *n char(5);\nb char(1);\nend-pi;\nend-proc;",
		"dcl-ds a len(5) qualified;\nb char(5) pos(1);\nend-ds;", "ctl-opt main(start) dftactgrp(*no);",
		"chain (id) CUSTOMERS;", "if (x > 0);", "if(x > 0);", "dow (a) or (b) and (c);", "x = not (a);", "read(e) CUSTOMERS;", "eval(h) x = 5;", "delete (a : b) CUSTOMERS;", "for i = (a) to (b) by (c);\nfor i = 9 downto (a);",
		"if a in (b);", "for-each a in (b);", "return (x);", "return(x);", "in(e) AREA;", "CHAIN(EN) KEY FILE;",
		"x = 'fakeCall()';", "// fakeCall()\nx = 1; // other()", "exec sql select max(A), count(*) into :a from fakeCall(1);", "exec sql declare a cursor for select f(b) from C;", "exec sql call PROC(:a);",
		"*in(5) = *off;", "if a and *in(5) or *in(6);", "x = 1;\n*in(5) = *on;", "row.cells(1) = 2;", "callp a;", "x = getValue;",
		"dcl-enum a;\nb 1;\nend-enum;", "a = b * (c);",
	} {
		text := freeLine + source
		unit := Parse(sourceFile("a.rpgle"), text)
		checkUnit(t, text, unit)
		if got := describeReferences(unit.References); strings.Contains(got, "CALLS") || got != "" && !strings.HasPrefix(source, "exec sql") {
			t.Errorf("%s: got\n%s", source, got)
		}
	}

	// Calls in column-limited sources are not supported.
	if got := Parse(sourceFile("a.rpgle"), "       realCall();").References; len(got) != 0 {
		t.Errorf("got %s", describeReferences(got))
	}
}

// Damaged statements create no references, and code without a known owner does
// not either.
func TestCallsInDamagedCode(t *testing.T) {
	checkReferencesFree(t, []referenceCase{
		{"parenthesis", "x = a(b(1);\nc();", []string{"CALLS C @3-3"}, []string{"SYNTAX_ERROR@2-2 " + missingParenthesis}},
		{"character", "x = a() ? b();\nc();", []string{"CALLS C @3-3"}, []string{"SYNTAX_ERROR@2-2 The statement contains characters that are not allowed here."}},
		{"literal", "x = a('b);\nc();", []string{"CALLS C @3-3"}, []string{"SYNTAX_ERROR@2-2 A closing quote is missing."}},
		{"procedure without a name", "dcl-proc;\n  a();\nend-proc;\nb();", []string{"CALLS B @5-5"}, []string{"SYNTAX_ERROR@2-2 " + missingName}},
		{"procedure without an end", "dcl-proc p;\n  a();\ndcl-proc q;\n  b();\nend-proc;", []string{"P: CALLS A @3-3", "Q: CALLS B @5-5"}, []string{"SYNTAX_ERROR@2-2 " + noEndProc}},
	})
}

func TestDeeplyNestedCalls(t *testing.T) {
	const depth = 100_000
	unit := Parse(sourceFile("a.rpgle"), freeLine+"x = "+strings.Repeat("f(", depth)+"1"+strings.Repeat(")", depth)+";")
	if len(unit.References) != depth || len(unit.Diagnostics) != 0 {
		t.Errorf("got %d references and %d diagnostics", len(unit.References), len(unit.Diagnostics))
	}
}
