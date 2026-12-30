package rpgle

import (
	"fmt"
	"strings"
	"testing"

	"legacyscope/internal/model"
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
		{"too deep", strings.TrimSuffix(open30, "\n") + "\ndcl-ds x extname('A');\nend-ds;\n" + strings.Repeat("end-ds;", 30), nil, []string{"UNSUPPORTED_SYNTAX@32-32 " + model.NestedTooDeep}},
	})

	// Copybooks can contain such structures, too.
	unit := Parse(sourceFile("a.rpgleinc"), "       dcl-ds row extname('CUSTOMERS') qualified;\n       end-ds;")
	checkUnit(t, "\n\n", unit)
	if got, want := describeReferences(unit.References), "REFERENCES CUSTOMERS @1-1"; got != want || len(unit.Diagnostics) != 0 {
		t.Errorf("got %s", got)
	}
}

// ISSUE-062: without extname, a structure with ext has the name of its file.
func TestExtWithoutExtname(t *testing.T) {
	customer := []string{"REFERENCES CUSTOMER @2-2"}
	unreadable := []string{"UNSUPPORTED_SYNTAX@2-2 " + unsupportedExternalName}
	checkReferencesFree(t, []referenceCase{
		{"table", "dcl-ds CUSTOMER ext end-ds;", customer, nil},
		{"with subfields", "dcl-ds CUSTOMER ext;\n  extra ind;\nend-ds;", customer, nil},
		{"case", "DCL-DS customer EXT END-DS;", customer, nil},
		{"qualified", "dcl-ds CUSTOMER ext qualified end-ds;", customer, nil},
		{"other keywords", "dcl-ds CUSTOMER ext inz(*extdft) end-ds;", customer, nil},
		{"extname wins", "dcl-ds CUSTOMER ext extname('CLIENTS') end-ds;", []string{"REFERENCES CLIENTS @2-2"}, nil},
		{"extname wins before ext", "dcl-ds CUSTOMER extname('CLIENTS') ext end-ds;", []string{"REFERENCES CLIENTS @2-2"}, nil},
		{"only extname", "dcl-ds CUSTOMER extname('LIB/CLIENTS') end-ds;", []string{"REFERENCES LIB/CLIENTS @2-2"}, nil},
		{"extname in a constant", "dcl-ds CUSTOMER ext extname(CLIENTS) end-ds;", []string{"REFERENCES SYMBOL(CLIENTS) @2-2"}, nil},
		{"empty extname", "dcl-ds CUSTOMER ext extname('') end-ds;", nil, unreadable},
		{"extname without a parameter", "dcl-ds CUSTOMER ext extname end-ds;", nil, unreadable},
		{"extname with a member", "dcl-ds CUSTOMER ext extname('LIB/FILE(MEMBER)') end-ds;", nil, unreadable},
		{"not external", "dcl-ds CUSTOMER qualified end-ds;", nil, nil},
		{"ext as a name", "dcl-ds EXT qualified end-ds;", nil, nil},
		{"ext as a name and a keyword", "dcl-ds EXT ext end-ds;", []string{"REFERENCES EXT @2-2"}, nil},
		{"ext as a parameter", "dcl-ds CUSTOMER len(ext) prefix(ext) end-ds;", nil, nil},
		{"ext as a subfield", "dcl-ds CUSTOMER;\n  ext ind;\nend-ds;", nil, nil},
		{"ext as a variable", "dcl-s ext ind;", nil, nil},
		{"likeds", "dcl-ds CUSTOMER likeds(template);", nil, nil},
		{"unnamed with extname", "dcl-ds *n extname('CLIENTS') end-ds;", []string{"REFERENCES CLIENTS @2-2"}, nil},
		{"unnamed", "dcl-ds *n ext end-ds;", nil, unreadable},
		{"unnamed in a structure", "dcl-ds a qualified;\n  dcl-ds *n ext end-ds;\nend-ds;", nil, []string{"UNSUPPORTED_SYNTAX@3-3 " + unsupportedExternalName}},
		{"in a procedure", "dcl-proc p;\n  dcl-ds CUSTOMER ext;\n  end-ds;\nend-proc;", []string{"P: REFERENCES CUSTOMER @3-3"}, nil},
		{"nested", "dcl-ds a qualified;\n  dcl-ds CUSTOMER ext end-ds;\nend-ds;", []string{"REFERENCES CUSTOMER @3-3"}, nil},
		{"several lines", "dcl-ds cust...\n  omer // CLIENTS\n\n  Ext\n  qualified;\n  b ind;\nend-ds;", []string{"REFERENCES CUSTOMER @2-6"}, nil},
		{"order", "a(); dcl-ds CUSTOMER ext end-ds; b();", []string{"CALLS A @2-2", "REFERENCES CUSTOMER @2-2", "CALLS B @2-2"}, nil},
		{"directive after the name", "dcl-ds CUSTOMER\n/copy b\n  ext end-ds;", []string{"REFERENCES CUSTOMER @2-4", "INCLUDES b @3-3"}, nil},
		{"in a procedure without a name", "dcl-proc;\ndcl-ds a ext end-ds;\nend-proc;", nil, []string{"SYNTAX_ERROR@2-2 " + missingName}},
		{"without a name", "dcl-ds ext;\nend-ds;", nil, nil}, // the name is EXT
		{"damaged", "dcl-ds CUSTOMER ext 5;\nend-ds;", nil, []string{"SYNTAX_ERROR@2-2 " + malformedDeclaration}},
		{"too deep", strings.TrimSuffix(open30, "\n") + "\ndcl-ds x ext;\nend-ds;\n" + strings.Repeat("end-ds;", 30), nil, []string{"UNSUPPORTED_SYNTAX@32-32 " + model.NestedTooDeep}},
	})

	unit := Parse(sourceFile("a.rpgleinc"), "       dcl-ds CUSTOMER ext;\n       end-ds;")
	if got, want := describeReferences(unit.References), "REFERENCES CUSTOMER @1-1"; got != want || len(unit.Diagnostics) != 0 || !unit.References[0].AllColumns {
		t.Errorf("got %s", got)
	}
}

// Two structures can have the same name, and even the same line. The number
// says which of them a reference belongs to.
func TestDeclarationsOfReferences(t *testing.T) {
	for _, tt := range []struct{ name, code, want string }{
		{"duplicates", "dcl-ds row extname('T1') end-ds; dcl-ds row extname('T2') end-ds;", "T1 1 ROW, T2 2 ROW"},
		{"duplicates without extname", "dcl-ds row ext end-ds; dcl-ds row ext end-ds;", "ROW 1 ROW, ROW 2 ROW"},
		{"with subfields", "dcl-s a ind;\ndcl-ds row extname('T') qualified;\nb ind;\nend-ds;", "T 2 ROW"},
		{"in a procedure", "dcl-proc p;\ndcl-ds row extname('T') end-ds;\nend-proc;", "T 2 ROW"},
		{"nested", "dcl-ds a qualified;\ndcl-ds b extname('T') end-ds;\nend-ds;", "T 2 B"},
		{"without a name", "dcl-s a ind;\ndcl-ds *n extname('T') end-ds;\ndcl-ds *n extname('U') end-ds;", "T 0, U 0"},
		{"without a name in a procedure", "dcl-proc p;\ndcl-ds *n extname('T') end-ds;\nend-proc;", "T 0"},
		{"without a name in a structure", "dcl-proc p;\ndcl-ds a qualified;\ndcl-ds *n extname('T') end-ds;\nend-ds;\nend-proc;", "T 2 A"},
		{"in an unreadable structure", "dcl-ds 'A' qualified;\ndcl-ds b extname('T') end-ds;\nend-ds;", "T 0"},
		{"other references", "dcl-s x ind;\ndcl-f F;\na();\n/copy B\nexec sql delete from T;", "F 2 F, A 0, B 0, T 0"},
	} {
		var got []string
		unit := Parse(sourceFile("a.rpgle"), freeLine+tt.code)
		checkUnit(t, freeLine+tt.code, unit)
		for _, r := range unit.References {
			text := fmt.Sprintf("%s %d", r.Name.Text, r.Declaration)
			if r.Declaration > 0 {
				text += " " + unit.Declarations[r.Declaration-1].Name
			}
			got = append(got, text)
		}
		if got := strings.Join(got, ", "); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}
