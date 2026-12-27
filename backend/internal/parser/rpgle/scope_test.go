package rpgle

import (
	"strings"
	"testing"
)

const (
	noEndProc = "The procedure has no end-proc."
	noEndPI   = "The procedure interface has no end-pi."
	noEndPR   = "The prototype has no end-pr."
	noEndDS   = "The data structure has no end-ds."
)

func TestUnclosedProcedures(t *testing.T) {
	checkParseFree(t, []parseCase{{
		"before another procedure", "dcl-proc first;\n    realCall();\n\n// comment\ndcl-proc second;\n    anotherCall();\nend-proc;\nx = 1;",
		[]string{"PROCEDURE FIRST @2-3", "PROCEDURE SECOND @6-8"}, []string{"SYNTAX_ERROR@2-2 " + noEndProc},
		[]string{"FIRST: RPG@3-3 realCall ( ) ;", "SECOND: RPG@7-7 anotherCall ( ) ;", ": RPG@9-9 x = 1 ;"},
	}, {
		"before the end of the file", "dcl-proc a;\n  x = 1\n    + 2;\n/endif\n// comment\n**CTDATA\ny", []string{"PROCEDURE A @2-4"},
		[]string{"SYNTAX_ERROR@2-2 " + noEndProc, "CONDITIONAL_COMPILATION@5-5 Conditional compilation directives are not evaluated. All branches are analyzed."}, nil,
	}, {
		"empty", "dcl-proc a;\ndcl-proc b;", []string{"PROCEDURE A @2-2", "PROCEDURE B @3-3"}, []string{"SYNTAX_ERROR@2-2 " + noEndProc, "SYNTAX_ERROR@3-3 " + noEndProc}, nil,
	}, {
		"last statement is damaged", "dcl-proc a;\n  x = (1;\ndcl-proc b;\nend-proc;", []string{"PROCEDURE A @2-3", "PROCEDURE B @4-5"}, []string{"SYNTAX_ERROR@2-2 " + noEndProc, "SYNTAX_ERROR@3-3 " + missingParenthesis}, nil,
	}, {
		"last statement is SQL", "dcl-proc a;\n  exec sql\n    commit;\n", []string{"PROCEDURE A @2-4"}, []string{"SYNTAX_ERROR@2-2 " + noEndProc}, nil,
	}, {
		"with an open declaration", "dcl-proc a;\n  dcl-pi *n;\n    b ind;\ndcl-proc c;\nend-proc;", []string{"PROCEDURE A @2-4", "PARAMETER A/B ind @4-4", "PROCEDURE C @5-6"},
		[]string{"SYNTAX_ERROR@2-2 " + noEndProc, "SYNTAX_ERROR@3-3 " + noEndPI}, nil,
	}})
}

func TestUnclosedDeclarations(t *testing.T) {
	blocks := []struct{ start, end, problem, declared, member string }{
		{"dcl-pr a;", "end-pr;", noEndPR, "PROTOTYPE A -> PROCEDURE LITERAL(A) @2-2", ""},
		{"dcl-pi *n;", "end-pi;", noEndPI, "", "PARAMETER M int(10) @3-3"},
		{"dcl-ds a;", "end-ds;", noEndDS, "DATA_STRUCTURE A @2-2", "SUBFIELD A/M int(10) @3-3"},
		{"dcl-ds *n;", "end-ds;", noEndDS, "", "SUBFIELD M int(10) @3-3"},
	}
	next := []struct {
		text, declared, code string
		closed               bool // the statement closes the block without an error of its own
	}{
		{"dcl-s b ind;", "VARIABLE B ind @4-4", "", true},
		{"dcl-c b 1;", "CONSTANT B @4-4", "", true},
		{"dcl-ds b end-ds;", "DATA_STRUCTURE B @4-4", "", true},
		{"dcl-pr b end-pr;", "PROTOTYPE B -> PROCEDURE LITERAL(B) @4-4", "", true},
		{"dcl-pi *n end-pi;", "", "", true},
		{"dcl-f B;", "", ": RPG@4-4 dcl-f B ;", true},
		{"b = 1;", "", ": RPG@4-4 b = 1 ;", true},
		{"b += 1;", "", ": RPG@4-4 b += 1 ;", true},
		{"b.c = 1;", "", ": RPG@4-4 b . c = 1 ;", true},
		{"b(1);", "", ": RPG@4-4 b ( 1 ) ;", true},
		{"*inlr = *on;", "", ": RPG@4-4 *inlr = *on ;", true},
		{"%len(b) = 1;", "", ": RPG@4-4 %len ( b ) = 1 ;", true},
		{"return;", "", ": RPG@4-4 return ;", true},
		{"READ date;", "", ": RPG@4-4 READ date ;", true},
		{"on-error;", "", ": RPG@4-4 on-error ;", true},
		{"exec sql commit;", "", ": SQL@4-4 exec sql commit;", true},
		{"", "", "", true},
	}
	join := func(parts ...string) []string {
		result := []string{}
		for _, part := range parts {
			if part != "" {
				result = append(result, part)
			}
		}
		return result
	}
	for _, block := range blocks {
		for _, next := range next {
			code := join(next.code)
			if len(code) == 0 {
				code = []string{""}
			}
			tests := []parseCase{{
				block.start + " " + next.text, block.start + "\n  m int(10);\n" + next.text,
				join(block.declared, block.member, next.declared), []string{"SYNTAX_ERROR@2-2 " + block.problem}, code,
			}, {
				"closed " + block.start + " " + next.text, block.start + "\n  m int(10); " + block.end + "\n" + next.text,
				join(block.declared, block.member, next.declared), nil, code,
			}}
			checkParseFree(t, tests)
		}
	}

	checkParseFree(t, []parseCase{{
		"unfinished text", "dcl-ds a;\n  b", []string{"DATA_STRUCTURE A @2-2"}, []string{"SYNTAX_ERROR@2-2 " + noEndDS, "SYNTAX_ERROR@3-3 " + missingSemicolon}, nil,
	}, {
		"nested structures", "dcl-ds a qualified;\n  dcl-ds b;\n    c ind;\ndcl-s d ind;", []string{"DATA_STRUCTURE A @2-2", "DATA_STRUCTURE A/B @3-3", "SUBFIELD A/B/C ind @4-4", "VARIABLE D ind @5-5"},
		[]string{"SYNTAX_ERROR@2-2 " + noEndDS, "SYNTAX_ERROR@3-3 " + noEndDS}, nil,
	}, {
		"a structure can only be nested in a qualified one", "dcl-ds a;\n  b ind;\ndcl-ds c;\n  d ind;\nend-ds;", []string{"DATA_STRUCTURE A @2-2", "SUBFIELD A/B ind @3-3", "DATA_STRUCTURE C @4-4", "SUBFIELD C/D ind @5-5"},
		[]string{"SYNTAX_ERROR@2-2 " + noEndDS}, nil,
	}, {
		"end of the procedure", "dcl-proc a;\n  dcl-ds b;\n    c ind;\nend-proc;\ndcl-s d ind;", []string{"PROCEDURE A @2-5", "DATA_STRUCTURE A/B @3-3", "SUBFIELD A/B/C ind @4-4", "VARIABLE D ind @6-6"},
		[]string{"SYNTAX_ERROR@3-3 " + noEndDS}, nil,
	}})
}

func TestEndsWithoutStart(t *testing.T) {
	checkParseFree(t, []parseCase{{
		"each kind", "end-proc;\nend-ds;\nend-pr;\nend-pi;\nend-enum;\ndcl-s a ind;", []string{"VARIABLE A ind @7-7"},
		[]string{"SYNTAX_ERROR@2-2 The procedure has no start.", "SYNTAX_ERROR@3-3 The data structure has no start.", "SYNTAX_ERROR@4-4 The prototype has no start.", "SYNTAX_ERROR@5-5 The procedure interface has no start.", "SYNTAX_ERROR@6-6 The enumeration has no start."}, []string{""},
	}, {
		"another end does not close a declaration", "dcl-ds a;\n  b ind;\nend-pr;\n  c ind;\nend-ds;", []string{"DATA_STRUCTURE A @2-2", "SUBFIELD A/B ind @3-3", "SUBFIELD A/C ind @5-5"}, []string{"SYNTAX_ERROR@4-4 The prototype has no start."}, nil,
	}, {
		"structure that needs no end", "dcl-ds a likeds(b);\nend-ds;", []string{"DATA_STRUCTURE A @2-2"}, []string{"SYNTAX_ERROR@3-3 The data structure has no start."}, nil,
	}, {
		"second end", "dcl-proc a;\nend-proc;\nend-proc;\ndcl-s b ind;", []string{"PROCEDURE A @2-3", "VARIABLE B ind @5-5"}, []string{"SYNTAX_ERROR@4-4 The procedure has no start."}, nil,
	}, {
		"damaged end", "end-proc 5;\nend-ds)", nil, []string{"SYNTAX_ERROR@2-2 " + malformedDeclaration, "SYNTAX_ERROR@3-3 " + missingOpening}, nil,
	}, {
		"members outside", "dcl-subf a ind;\ndcl-parm b ind;\ndcl-ds c;\n  dcl-parm d ind;\ndcl-pr e;\n  dcl-subf f ind;\ndcl-parm g ind);", []string{"DATA_STRUCTURE C @4-4", "PROTOTYPE E -> PROCEDURE LITERAL(E) @6-6"},
		[]string{"SYNTAX_ERROR@2-2 " + memberOutside, "SYNTAX_ERROR@3-3 " + memberOutside, "SYNTAX_ERROR@4-4 " + noEndDS, "SYNTAX_ERROR@5-5 " + memberOutside, "SYNTAX_ERROR@6-6 " + noEndPR,
			"SYNTAX_ERROR@7-7 " + memberOutside, "SYNTAX_ERROR@8-8 " + missingOpening}, []string{""},
	}, {
		"damaged ends still end a block", "dcl-proc a;\nend-proc\ndcl-proc b;\nend-proc);\ndcl-proc c;\nend-proc\nrealCall();\ndcl-proc d;\nend-proc 5;\ndcl-proc e;\nend-proc\n  e;\ndcl-proc f;\nend-proc f\nreturn;\nend-proc);",
		[]string{"PROCEDURE A @2-3", "PROCEDURE B @4-5", "PROCEDURE C @6-7", "PROCEDURE D @9-10", "PROCEDURE E @11-13", "PROCEDURE F @14-15"},
		[]string{"SYNTAX_ERROR@3-3 " + missingSemicolon, "SYNTAX_ERROR@5-5 " + missingOpening, "SYNTAX_ERROR@7-7 " + missingSemicolon, "SYNTAX_ERROR@10-10 " + malformedDeclaration, "SYNTAX_ERROR@15-15 " + missingSemicolon, "SYNTAX_ERROR@17-17 " + missingOpening},
		[]string{": RPG@8-8 realCall ( ) ;", ": RPG@16-16 return ;"},
	}})
}

// A changed or extended scope must not change that of another declaration.
func TestScopesAreIndependent(t *testing.T) {
	const text = freeLine + "dcl-proc p;\n  dcl-ds a qualified;\n    dcl-ds b;\n      c ind;\n      d ind;\n    end-ds;\n    e ind;\n  end-ds;\n  dcl-s f ind;\n  dcl-s g ind;\nend-proc;\ndcl-s h ind;\ndcl-proc q;\n  dcl-s i ind;\nend-proc;"
	unit := Parse(sourceFile("a.rpgle"), text)
	want := strings.Split(describeDeclarations(unit.Declarations), "\n")
	if len(want) != 11 {
		t.Fatalf("got %d declarations:\n%s", len(want), strings.Join(want, "\n"))
	}
	for i := range unit.Declarations {
		scope := unit.Declarations[i].Scope
		_ = append(scope, "OTHER")
		for j := range scope {
			scope[j] = "CHANGED"
		}
		for j := i + 1; j < len(want); j++ {
			if got := describeDeclaration(unit.Declarations[j]); got != want[j] {
				t.Errorf("changing the scope of %s changes %s to %s", want[i], want[j], got)
			}
		}
	}
}

func TestNestingIsLimited(t *testing.T) {
	const count = 100
	unit := Parse(sourceFile("a.rpgle"), freeLine+strings.Repeat("dcl-ds a qualified;\n", count)+"dcl-s b ind;")
	deepest := 0
	for _, d := range unit.Declarations {
		deepest = max(deepest, len(d.Scope))
	}
	if len(unit.Declarations) != count+1 || len(unit.Diagnostics) != count || deepest != maxNesting || len(unit.Declarations[count].Scope) != 0 {
		t.Errorf("got %d declarations, %d diagnostics and a scope of %d names", len(unit.Declarations), len(unit.Diagnostics), deepest)
	}
}
