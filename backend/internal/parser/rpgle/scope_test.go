package rpgle

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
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
		{"dcl-f B printer;", "FILE B @4-4", "", true},
		{"b = 1;", "", ": RPG@4-4 b = 1 ;", true},
		{"b += 1;", "", ": RPG@4-4 b += 1 ;", true},
		{"b.c = 1;", "", ": RPG@4-4 b . c = 1 ;", true},
		{"b(1);", "", ": RPG@4-4 b ( 1 ) ;", true},
		{"*inlr = *on;", "", ": RPG@4-4 *inlr = *on ;", true},
		{"%len(b) = 1;", "", ": RPG@4-4 %len ( b ) = 1 ;", true},
		{"return;", "", ": RPG@4-4 return ;", true},
		{"READ date;", "", ": RPG@4-4 READ date ;", true},
		{"on-error;", "", ": RPG@4-4 on-error ;", true},
		{"exec sql commit;", "", "", true},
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

// Names alone do not tell who owns what if they are declared twice.
func TestOwners(t *testing.T) {
	const text = freeLine + `dcl-ds row qualified;
  dcl-ds part;
    a ind;
  end-ds;
  dcl-ds part;
    b ind;
  end-ds;
end-ds;
dcl-ds row;
  c ind;
end-ds;
dcl-ds *n;
  d ind;
end-ds;
dcl-proc p; first(); end-proc; dcl-proc p;
  dcl-ds *n;
    e ind;
/copy B
  end-ds;
  dcl-pi *n;
    f ind;
  end-pi;
  dcl-f T;
  dcl-ds g extname('U') end-ds;
  second();
  exec sql delete from V;
  exec sql include W;
  dcl-s h ind;
/copy C
dcl-proc 5;
  dcl-s lost ind;
/copy D
  exec sql include X;
end-proc;
dcl-s i ind;
third();`
	unit := Parse(sourceFile("a.rpgle"), text)
	checkUnit(t, text, unit)
	var got []string
	for i, d := range unit.Declarations {
		got = append(got, fmt.Sprintf("%d %s %d", i+1, d.Name, d.Owner))
	}
	if want := []string{"1 ROW 0", "2 PART 1", "3 A 2", "4 PART 1", "5 B 4", "6 ROW 0", "7 C 6", "8 D 0", "9 P 0", "10 P 0", "11 E 10", "12 F 10", "13 T 10", "14 G 10", "15 H 10", "16 I 0"}; !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	got = nil
	for _, r := range unit.References {
		got = append(got, fmt.Sprintf("%s %d", r.Name.Text, r.Owner))
	}
	if want := []string{"FIRST 9", "B 10", "T 10", "U 10", "SECOND 10", "V 10", "W 10", "C 10", "D 0", "X 0", "THIRD 0"}; !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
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

// A damaged subfield or parameter does not end its block, so nothing after it
// is lost or taken as code.
func TestDamagedMembers(t *testing.T) {
	const characters = "The statement contains characters that are not allowed here."
	blocks := []struct{ before, start, end, declared, scope, kind string }{
		{"", "dcl-ds row qualified;", "end-ds;", "DATA_STRUCTURE ROW", "ROW/", "SUBFIELD"},
		{"", "dcl-ds *n;", "end-ds;", "", "", "SUBFIELD"},
		{"", "dcl-pi *n;", "end-pi;", "", "", "PARAMETER"},
		{"", "dcl-pr send;", "end-pr;", "PROTOTYPE SEND -> PROCEDURE LITERAL(SEND)", "", ""},
		{"dcl-proc p; ", "dcl-pi *n;", "end-pi; end-proc;", "", "P/", "PARAMETER"},
		{"dcl-proc p; ", "dcl-ds row;", "end-ds; end-proc;", "DATA_STRUCTURE P/ROW", "P/ROW/", "SUBFIELD"},
		{"dcl-ds a qualified; ", "dcl-ds b;", "end-ds; end-ds;", "DATA_STRUCTURE A/B", "A/B/", "SUBFIELD"},
	}
	damages := []struct{ text, problem string }{
		{"?bad int(10);", characters}, {"bad? int(10);", characters}, {"? int(10);", characters}, {"b?ad int(10);", characters}, {"?bad(5);", characters}, {"?bad = 5;", characters}, {"?;", characters}, {"?? ??;", characters},
		{"read? int(10);", characters}, {"?read int(10);", characters}, {"bad ? = 1;", characters},
		{"bad int(10));", missingOpening}, {"bad( int(10);", missingParenthesis}, {"bad char('5);", "A closing quote is missing."}, {"'bad' int(10;", missingParenthesis},
		{"5 int(10);", missingName}, {"5bad int(10);", missingName}, {"'bad' int(10);", missingName}, {"-bad int(10);", missingName}, {"(bad) int(10);", missingName}, {"%bad int(10);", missingName}, {"*bad int(10);", missingName},
		{"bad. int(10);", missingName}, {"bad... int(10);", missingName}, {"bad.part int(10);", missingName}, {", bad int(10);", missingName}, {"bad..(5);", missingName}, {"* ;", missingName}, {"* 5;", missingName}, {"5 = 1;", missingName}, {"'bad'(1);", missingName},
		{"bad 5 int(10);", malformedDeclaration}, {"bad - part int(10);", malformedDeclaration}, {"bad: int(10);", malformedDeclaration}, {"bad intt(10);", malformedDeclaration},
	}
	for _, b := range blocks {
		for _, d := range damages {
			for _, repeat := range []int{1, 3} {
				text := b.before + b.start + "\n  first ind;\n" + strings.Repeat("  "+d.text+"\n", repeat) + "  good char(9);\n" + b.end + "\nrealCall();"
				var want, diagnostics []string
				switch b.before {
				case "dcl-proc p; ":
					want = append(want, fmt.Sprintf("PROCEDURE P @2-%d", 5+repeat))
				case "dcl-ds a qualified; ":
					want = append(want, "DATA_STRUCTURE A @2-2")
				}
				if b.declared != "" {
					want = append(want, b.declared+" @2-2")
				}
				if b.kind != "" {
					want = append(want, b.kind+" "+b.scope+"FIRST ind @3-3", fmt.Sprintf("%s %sGOOD char(9) @%d-%d", b.kind, b.scope, 4+repeat, 4+repeat))
				}
				for i := range repeat {
					diagnostics = append(diagnostics, fmt.Sprintf("SYNTAX_ERROR@%d-%d %s", 4+i, 4+i, d.problem))
				}
				checkParseFree(t, []parseCase{{b.before + b.start + " " + d.text, text, want, diagnostics, []string{fmt.Sprintf(": RPG@%d-%d realCall ( ) ;", 6+repeat, 6+repeat)}}})
			}
		}
	}
}

// A damaged statement does not hide that an end keyword is missing.
func TestDamagedStatementsAfterUnclosedDeclarations(t *testing.T) {
	const characters = "The statement contains characters that are not allowed here."
	checkParseFree(t, []parseCase{{
		"damaged call", "dcl-ds a;\n  b ind;\nrealCall(1;\nx = 1;", []string{"DATA_STRUCTURE A @2-2", "SUBFIELD A/B ind @3-3"},
		[]string{"SYNTAX_ERROR@2-2 " + noEndDS, "SYNTAX_ERROR@4-4 " + missingParenthesis}, []string{": RPG@5-5 x = 1 ;"},
	}, {
		"damaged code before a declaration", "dcl-pi *n;\n  b ind;\n?x = 1;\ndcl-s c ind;", []string{"PARAMETER B ind @3-3", "VARIABLE C ind @5-5"},
		[]string{"SYNTAX_ERROR@2-2 " + noEndPI, "SYNTAX_ERROR@4-4 " + characters}, []string{""},
	}, {
		"damaged SQL", "dcl-ds a;\n  b ind;\nexec sql select 'a;\nc int(10);", []string{"DATA_STRUCTURE A @2-2", "SUBFIELD A/B ind @3-3"},
		[]string{"SYNTAX_ERROR@2-2 " + noEndDS, "SYNTAX_ERROR@4-4 A closing quote is missing."}, []string{": RPG@5-5 c int ( 10 ) ;"},
	}, {
		"other code", "dcl-ds a;\nb.c = 1;\ndcl-ds a;\nb.c.d(1) = 1;\ndcl-ds a;\nb.\nc = 1;\ndcl-ds a;\n  b ind\n*inlr = *on;\ndcl-ds a;\n%subst(b:1) = c;\ndcl-ds a;\nb.date = 1;",
		[]string{"DATA_STRUCTURE A @2-2", "DATA_STRUCTURE A @4-4", "DATA_STRUCTURE A @6-6", "DATA_STRUCTURE A @9-9", "DATA_STRUCTURE A @12-12", "DATA_STRUCTURE A @14-14"},
		[]string{"SYNTAX_ERROR@2-2 " + noEndDS, "SYNTAX_ERROR@4-4 " + noEndDS, "SYNTAX_ERROR@6-6 " + noEndDS, "SYNTAX_ERROR@9-9 " + noEndDS, "SYNTAX_ERROR@10-10 " + missingSemicolon, "SYNTAX_ERROR@12-12 " + noEndDS, "SYNTAX_ERROR@14-14 " + noEndDS},
		[]string{": RPG@3-3 b . c = 1 ;", ": RPG@5-5 b . c . d ( 1 ) = 1 ;", ": RPG@7-8 b . c = 1 ;", ": RPG@11-11 * inlr = *on ;", ": RPG@13-13 %subst ( b : 1 ) = c ;", ": RPG@15-15 b . date = 1 ;"},
	}})
}

// nested returns count structures inside each other. The innermost contains
// the subfield deep, and all contain a subfield after the one inside.
func nested(count int) string {
	var text strings.Builder
	for i := 1; i <= count; i++ {
		fmt.Fprintf(&text, "dcl-ds s%d qualified;\n", i)
	}
	text.WriteString("deep ind;\n")
	for i := count; i >= 1; i-- {
		fmt.Fprintf(&text, "end-ds s%d;\n", i)
		if i > 1 {
			fmt.Fprintf(&text, "after%d ind;\n", i-1)
		}
	}
	return text.String()
}

func TestNestingLimit(t *testing.T) {
	for _, inProcedure := range []bool{false, true} {
		for _, count := range []int{1, 2, 29, 30, 31, 32, 100, 1000} {
			text, scope, line := freeLine+nested(count), []string{}, 2
			var want []string
			if inProcedure {
				text, scope, line = freeLine+"dcl-proc p;\n"+nested(count)+"end-proc;\n", []string{"P"}, 3
				want = append(want, fmt.Sprintf("PROCEDURE P @2-%d", 3+3*count))
			}
			lines := strings.Count(text, "\n") + 1
			text += "dcl-s outside ind;\nrealCall();"

			known := min(count, 30)
			name := func(depth int, last string) string {
				path := append([]string{}, scope...)
				for i := 1; i <= depth; i++ {
					path = append(path, fmt.Sprintf("S%d", i))
				}
				if last != "" {
					path = append(path, last)
				}
				return strings.Join(path, "/")
			}
			for i := 1; i <= known; i++ {
				want = append(want, fmt.Sprintf("DATA_STRUCTURE %s @%d-%d", name(i, ""), line+i-1, line+i-1))
			}
			if count <= 30 {
				want = append(want, fmt.Sprintf("SUBFIELD %s ind @%d-%d", name(count, "DEEP"), line+count, line+count))
			}
			for i := count - 1; i >= 1; i-- {
				if after := line + count + 2*(count-i); i <= 30 {
					want = append(want, fmt.Sprintf("SUBFIELD %s ind @%d-%d", name(i, fmt.Sprintf("AFTER%d", i)), after, after))
				}
			}
			want = append(want, fmt.Sprintf("VARIABLE OUTSIDE ind @%d-%d", lines, lines))
			var diagnostics []string
			if count > 30 {
				diagnostics = append(diagnostics, fmt.Sprintf("UNSUPPORTED_SYNTAX@%d-%d %s", line+30, line+30, model.NestedTooDeep))
			}

			unit := Parse(sourceFile("a.rpgle"), text)
			checkUnit(t, text, unit)
			if got, want := describeDeclarations(unit.Declarations), strings.Join(want, "\n"); got != want {
				t.Errorf("%d structures, in a procedure %t: got\n%.3000s\nwant\n%.3000s", count, inProcedure, got, want)
			}
			if got, want := describeDiagnostics(unit.Diagnostics), strings.Join(diagnostics, "\n"); got != want {
				t.Errorf("%d structures, in a procedure %t: got\n%.3000s\nwant\n%.3000s", count, inProcedure, got, want)
			}
			if got, want := describeCode(parse("a.rpgle", text).code), fmt.Sprintf(": RPG@%d-%d realCall ( ) ;", lines+1, lines+1); got != want {
				t.Errorf("%d structures, in a procedure %t: got code\n%.3000s\nwant\n%s", count, inProcedure, got, want)
			}
		}
	}
}

// open30 opens as many structures as are supported, on lines 2 to 31.
var open30 = strings.Repeat("dcl-ds s qualified;\n", 30)

func TestSkippedStructures(t *testing.T) {
	const unsupported = "UNSUPPORTED_SYNTAX@32-32 " + model.NestedTooDeep
	close30 := strings.Repeat("end-ds;\n", 30)
	scope := strings.TrimSuffix(strings.Repeat("S/", 30), "/")
	tests := []struct {
		name, source string
		want         []string // after the 30 structures
		diagnostics  []string // without those of the 30 structures
		unclosed     bool     // the 30 structures
	}{
		{"content", "dcl-ds x;\n a ind;\n dcl-ds y;\n  b ind;\n end-ds;\n dcl-subf c ind;\n dcl-ds z likeds(t);\n dcl-ds v len(5) end-ds;\n d ind;\nend-ds;\ngood ind;\n" + close30 + "dcl-s last ind;",
			[]string{"SUBFIELD " + scope + "/GOOD ind @42-42", "VARIABLE LAST ind @73-73"}, []string{unsupported}, false},
		{"structures without a block", "dcl-ds x likeds(t);\ngood ind;\ndcl-ds y len(5) end-ds;\ndcl-ds *n;\n a ind;\nend-ds;\nbetter ind;\n" + close30,
			[]string{"SUBFIELD " + scope + "/GOOD ind @33-33", "SUBFIELD " + scope + "/BETTER ind @38-38"},
			[]string{unsupported, "UNSUPPORTED_SYNTAX@34-34 " + model.NestedTooDeep, "UNSUPPORTED_SYNTAX@35-35 " + model.NestedTooDeep}, false},
		{"damaged content", "dcl-ds x;\n ?a ind;\n b ind\n dcl-ds y;\n c ind d;\n end-ds;\nend-ds;\ngood ind;\n" + close30,
			[]string{"SUBFIELD " + scope + "/GOOD ind @39-39"},
			[]string{unsupported, "SYNTAX_ERROR@33-33 The statement contains characters that are not allowed here.", "SYNTAX_ERROR@34-34 " + missingSemicolon, "SYNTAX_ERROR@36-36 " + malformedDeclaration}, false},
		{"damaged start", "dcl-ds x);\n a ind;\nend-ds;\ndcl-ds\n;\n b ind;\nend-ds;\ngood ind;\n" + close30, []string{"SUBFIELD " + scope + "/GOOD ind @39-39"},
			[]string{"SYNTAX_ERROR@32-32 " + missingOpening, "SYNTAX_ERROR@35-36 " + missingName}, false},
		{"missing end before a procedure", "dcl-ds x;\n dcl-ds y;\n  a ind;\ndcl-proc p;\n dcl-s b ind;\nend-proc;", []string{"PROCEDURE P @35-37", "VARIABLE P/B ind @36-36"}, []string{unsupported, "SYNTAX_ERROR@32-32 " + noEndDS}, true},
		{"missing end before a variable", "dcl-ds x;\n dcl-ds y;\n  a ind;\n end-ds;\ndcl-s b ind;", []string{"VARIABLE B ind @36-36"}, []string{unsupported, "SYNTAX_ERROR@32-32 " + noEndDS}, true},
		{"missing semicolon before other code", "dcl-ds x;\n a ind\nrealCall();\ndcl-s b ind;", []string{"VARIABLE B ind @35-35"}, []string{unsupported, "SYNTAX_ERROR@32-32 " + noEndDS, "SYNTAX_ERROR@33-33 " + missingSemicolon}, true},
		{"end of the file", "dcl-ds x;\n dcl-ds y;", nil, []string{unsupported, "SYNTAX_ERROR@32-32 " + noEndDS}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := freeLine + open30 + tt.source
			unit := Parse(sourceFile("a.rpgle"), text)
			checkUnit(t, text, unit)
			if got, want := describeDeclarations(unit.Declarations[30:]), strings.Join(tt.want, "\n"); got != want {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
			diagnostics := unit.Diagnostics
			if tt.unclosed {
				if got := describeDiagnostics(diagnostics[:30]); strings.Count(got, noEndDS) != 30 {
					t.Errorf("got\n%s\nfor the outer structures", got)
				}
				diagnostics = diagnostics[30:]
			}
			if got, want := describeDiagnostics(diagnostics), strings.Join(tt.diagnostics, "\n"); got != want {
				t.Errorf("got diagnostics\n%s\nwant\n%s", got, want)
			}
		})
	}

	// The same in a procedure: its end also ends what is skipped.
	text := freeLine + "dcl-proc p;\n" + open30 + "dcl-ds x;\n dcl-ds y;\nend-proc;\ndcl-s a ind;"
	unit := Parse(sourceFile("a.rpgle"), text)
	checkUnit(t, text, unit)
	if got, want := describeDeclarations(unit.Declarations[31:]), "VARIABLE A ind @36-36"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
