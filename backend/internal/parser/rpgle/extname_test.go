package rpgle

import (
	"strings"
	"testing"
)

func TestExternalDataStructures(t *testing.T) {
	unreadable := []string{"UNSUPPORTED_SYNTAX@2-2 " + unsupportedExternalName}
	checkReferencesFree(t, []referenceCase{
		{"table", "dcl-ds customerRow extname('CUSTOMERS') qualified;\nend-ds;", []string{"REFERENCES CUSTOMERS @2-2"}, nil},
		{"in a procedure", "dcl-proc loadRates;\n  dcl-ds rateRow extname('RATES') qualified;\n    extra ind;\n  end-ds;\nend-proc;", []string{"LOADRATES: REFERENCES RATES @3-3"}, nil},
		{"library", "dcl-ds row extname('SALES/CUSTOMERS' : 'ROW' : *all) end-ds;", []string{"REFERENCES SALES/CUSTOMERS @2-2"}, nil},
		{"library list", "dcl-ds row extname('*libl/Customers' : *input) end-ds;", []string{"REFERENCES Customers @2-2"}, nil},
		{"constant", "dcl-ds row extname(TABLE_NAME : *key) end-ds;", []string{"REFERENCES SYMBOL(TABLE_NAME) @2-2"}, nil},
		{"unnamed", "dcl-ds *n extname('A') end-ds;", []string{"REFERENCES A @2-2"}, nil},
		{"several lines", "dcl-ds row\n  extname(\n    'A'\n  )\n  qualified;\n  b ind;\nend-ds;", []string{"REFERENCES A @2-6"}, nil},
		{"nested", "dcl-proc p;\ndcl-ds a qualified;\ndcl-ds b extname('C') end-ds;\nend-ds;\nend-proc;", []string{"P: REFERENCES C @4-4"}, nil},
		{"after a call", "a(); dcl-ds b extname('B') end-ds; c();", []string{"CALLS A @2-2", "REFERENCES B @2-2", "CALLS C @2-2"}, nil},
		{"in a structure without a name", "dcl-ds 'A' qualified;\ndcl-ds b extname('B') end-ds;\nend-ds;", []string{"REFERENCES B @3-3"}, []string{"SYNTAX_ERROR@2-2 " + missingName}},
		{"in a procedure without a name", "dcl-proc;\ndcl-ds a extname('A') end-ds;\nend-proc;", nil, []string{"SYNTAX_ERROR@2-2 " + missingName}},
		{"damaged", "dcl-ds a extname('A'\nend-ds;\ndcl-ds b extname('B')\nrealCall();", []string{"CALLS REALCALL @5-5"}, []string{"SYNTAX_ERROR@2-3 " + missingParenthesis, "SYNTAX_ERROR@4-4 " + missingSemicolon}},
		{"expression", "dcl-ds a extname('A' + B) end-ds;", nil, unreadable},
		{"no parameter", "dcl-ds a extname end-ds;", nil, unreadable},
		{"empty", "dcl-ds a extname('') end-ds;", nil, unreadable},
		{"special value", "dcl-ds a extname(*all) end-ds;", nil, unreadable},
		{"path", "dcl-ds a extname('A/B/C') end-ds;", nil, unreadable},
		{"too deep", strings.TrimSuffix(open30, "\n") + "\ndcl-ds x extname('A');\nend-ds;\n" + strings.Repeat("end-ds;", 30), nil, []string{"UNSUPPORTED_SYNTAX@32-32 " + unsupportedNesting}},
	})

	// Copybooks can contain such structures, too.
	unit := Parse(sourceFile("a.rpgleinc"), "       dcl-ds row extname('CUSTOMERS') qualified;\n       end-ds;")
	checkUnit(t, "\n\n", unit)
	if got, want := describeReferences(unit.References), "REFERENCES CUSTOMERS @1-1"; got != want || len(unit.Diagnostics) != 0 {
		t.Errorf("got %s", got)
	}
}
