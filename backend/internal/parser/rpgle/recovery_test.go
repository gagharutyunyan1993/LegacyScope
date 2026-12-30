package rpgle

import (
	"fmt"
	"strings"
	"testing"

	"legacyscope/internal/lexer"
)

const (
	noSemicolon   = "The semicolon at the end of the statement is missing."
	noParenthesis = "A closing parenthesis is missing."
	noOpening     = "A closing parenthesis has no opening one."
	noQuote       = "A closing quote is missing."
	badCharacter  = "The statement contains characters that are not allowed here."
	noCommentEnd  = "An SQL comment has no end."
)

func TestDamagedStatements(t *testing.T) {
	checkFree(t, []splitCase{
		{"no closing parenthesis", "dcl-s amount packed(9:2;\ndcl-s customerId int(10);",
			[]string{"INVALID@2-2 dcl-s amount packed ( 9 : 2 ;", "RPG@3-3 dcl-s customerId int ( 10 ) ;"}, []string{"SYNTAX_ERROR@2-2 " + noParenthesis}},
		{"no opening parenthesis", "x = calculate(a));\nrealCall();",
			[]string{"INVALID@2-2 x = calculate ( a ) ) ;", "RPG@3-3 realCall ( ) ;"}, []string{"SYNTAX_ERROR@2-2 " + noOpening}},
		{"parentheses in the wrong order", "x = )a(;\nrealCall();", []string{"INVALID@2-2 x = ) a ( ;", "RPG@3-3 realCall ( ) ;"}, []string{"SYNTAX_ERROR@2-2 " + noOpening}},
		{"several errors", "x = ?? ( ;\ny = 10;", []string{"INVALID@2-2 x = ?? ( ;", "RPG@3-3 y = 10 ;"}, []string{"SYNTAX_ERROR@2-2 " + badCharacter}},
		{"many errors", "x = ? ! ) ( ? 'a;\ny = 10;", []string{"INVALID@2-2 x = ? ! ) ( ? 'a ;", "RPG@3-3 y = 10 ;"}, []string{"SYNTAX_ERROR@2-2 " + badCharacter}},
		{"character directly after a statement", "x = 1;?y = 2;\nz = 3;", []string{"RPG@2-2 x = 1 ;", "INVALID@2-2 ? y = 2 ;", "RPG@3-3 z = 3 ;"}, []string{"SYNTAX_ERROR@2-2 " + badCharacter}},
		{"character at the end of a line", "x = a ?\nb;\ny = 1;", []string{"INVALID@2-3 x = a ? b ;", "RPG@4-4 y = 1 ;"}, []string{"SYNTAX_ERROR@2-3 " + badCharacter}},
		{"damaged statements side by side", "x = (1; y = 2; z = 3);", []string{"INVALID@2-2 x = ( 1 ;", "RPG@2-2 y = 2 ;", "INVALID@2-2 z = 3 ) ;"},
			[]string{"SYNTAX_ERROR@2-2 " + noParenthesis, "SYNTAX_ERROR@2-2 " + noOpening}},
		{"character before a declaration", "? dcl-s a ind;\ny = 1;", []string{"INVALID@2-2 ? dcl-s a ind ;", "RPG@3-3 y = 1 ;"}, []string{"SYNTAX_ERROR@2-2 " + badCharacter}},
		{"damaged over several lines", "x = f(a\n  : ?\n  : b);\ny = 1;", []string{"INVALID@2-4 x = f ( a : ? : b ) ;", "RPG@5-5 y = 1 ;"}, []string{"SYNTAX_ERROR@2-4 " + badCharacter}},
	})
}

func TestMissingSemicolon(t *testing.T) {
	checkFree(t, []splitCase{
		{"before a declaration", "dcl-s x int(10)\ndcl-s y char(3);", []string{"INVALID@2-2 dcl-s x int ( 10 )", "RPG@3-3 dcl-s y char ( 3 ) ;"}, []string{"SYNTAX_ERROR@2-2 " + noSemicolon}},
		{"several in a row", "dcl-s x ind\n\ndcl-s y ind\ndcl-s z ind;", []string{"INVALID@2-2 dcl-s x ind", "INVALID@4-4 dcl-s y ind", "RPG@5-5 dcl-s z ind ;"},
			[]string{"SYNTAX_ERROR@2-2 " + noSemicolon, "SYNTAX_ERROR@4-4 " + noSemicolon}},
		{"with an open parenthesis", "dcl-s x packed(9:2\ndcl-s y ind;", []string{"INVALID@2-2 dcl-s x packed ( 9 : 2", "RPG@3-3 dcl-s y ind ;"}, []string{"SYNTAX_ERROR@2-2 " + noParenthesis}},
		{"before an operation code with a hyphen", "x = 1\non-error;", []string{"INVALID@2-2 x = 1", "RPG@3-3 on-error ;"}, []string{"SYNTAX_ERROR@2-2 " + noSemicolon}},
		{"before SQL", "x = 1\nexec sql commit;", []string{"INVALID@2-2 x = 1", "SQL@3-3 exec sql commit;"}, []string{"SYNTAX_ERROR@2-2 " + noSemicolon}},
		{"before SQL on the same line", "x = 1 exec sql commit;", []string{"INVALID@2-2 x = 1", "SQL@2-2 exec sql commit;"}, []string{"SYNTAX_ERROR@2-2 " + noSemicolon}},
		{"at the end of the text", "y = 2;\nx = 1", []string{"RPG@2-2 y = 2 ;", "INVALID@3-3 x = 1"}, []string{"SYNTAX_ERROR@3-3 " + noSemicolon}},
		{"at the end of the text, before comments", "x = f(1)\n\n// end\n", []string{"INVALID@2-2 x = f ( 1 )"}, []string{"SYNTAX_ERROR@2-2 " + noSemicolon}},
		{"at the end of the text with other errors", "x = (?", []string{"INVALID@2-2 x = ( ?"}, []string{"SYNTAX_ERROR@2-2 " + badCharacter}},
		{"after a damaged name", "long...\ndcl-s y ind;", []string{"INVALID@2-2 long . . .", "RPG@3-3 dcl-s y ind ;"}, []string{"SYNTAX_ERROR@2-2 " + noSemicolon}},
		{"after an operator", "x =\ndcl-s y ind;", []string{"INVALID@2-2 x =", "RPG@3-3 dcl-s y ind ;"}, []string{"SYNTAX_ERROR@2-2 " + noSemicolon}},
		{"after an opening parenthesis", "dcl-s x packed(\n\nDCL-DS y qualified;", []string{"INVALID@2-2 dcl-s x packed (", "RPG@4-4 DCL-DS y qualified ;"}, []string{"SYNTAX_ERROR@2-2 " + noParenthesis}},
		{"not noticed before an ordinary statement", "x = 1\ny = 2;", []string{"RPG@2-3 x = 1 y = 2 ;"}, nil},
	})
}

// The name of a declaration can stand on a later line than its keyword. The
// declaration must not be lost if the statement before it is damaged.
func TestDeclarationWithItsNameOnAnotherLine(t *testing.T) {
	damages := []struct{ text, tokens, problem string }{
		{"x =", "x =", noSemicolon},
		{"x = a +", "x = a +", noSemicolon},
		{"x = f(", "x = f (", noParenthesis},
	}
	declarations := []struct{ keyword, rest, tokens string }{
		{"dcl-s", "customerId int(10);", "customerId int ( 10 ) ;"},
		{"DCL-C", "MAX_ITEMS 10;", "MAX_ITEMS 10 ;"},
		{"dcl-ds", "customer qualified;", "customer qualified ;"},
		{"Dcl-Pr", "notify extpgm('SEND');", "notify extpgm ( 'SEND' ) ;"},
		{"dcl-proc", "processOrder;", "processOrder ;"},
		{"dcl-f", "ORDERS;", "ORDERS ;"},
	}
	layouts := []struct {
		between string
		lines   int
	}{
		{"\n", 1}, {" // it's; dcl-s\n", 1}, {"\n\n \n", 3}, {"\n// a comment;\n", 2}, {" // a\n\n  // b = 'c\n\n", 4},
	}
	for _, indent := range []string{"", "       "} { // fully free and column-limited
		for _, damage := range damages {
			for _, declaration := range declarations {
				for _, layout := range layouts {
					text := freeLine + damage.text + "\n" + declaration.keyword + layout.between + "  " + declaration.rest + "\n\nrealCall();"
					first := "DIRECTIVE@1-1 **FREE\n"
					if indent != "" {
						text = "      * comment\n" + indent + strings.ReplaceAll(strings.TrimPrefix(text, freeLine), "\n", "\n"+indent)
						first = ""
					}
					source := lexer.Tokenize(text)
					statements, diagnostics := split("a.rpgle", source)
					checkInvariants(t, text, source, statements, diagnostics)
					last := 3 + layout.lines
					want := fmt.Sprintf("%sINVALID@2-2 %s\nRPG@3-%d %s %s\nRPG@%d-%d realCall ( ) ;", first, damage.tokens, last, declaration.keyword, declaration.tokens, last+2, last+2)
					if got := describeAll(statements); got != want {
						t.Errorf("source\n%s\ngot\n%s\nwant\n%s", text, got, want)
					}
					if got, want := describeDiagnostics(diagnostics), "SYNTAX_ERROR@2-2 "+damage.problem; got != want {
						t.Errorf("source\n%s\ngot diagnostics\n%s\nwant\n%s", text, got, want)
					}
				}
			}
		}
	}
}

func TestDeclarationNamesOnAnotherLine(t *testing.T) {
	const damaged = "SYNTAX_ERROR@2-2 " + noSemicolon
	checkFree(t, []splitCase{
		{"procedure with its body", "x =\ndcl-proc\n    processOrder;\n\nrealCall();\n\nend-proc;",
			[]string{"INVALID@2-2 x =", "RPG@3-4 dcl-proc processOrder ;", "RPG@6-6 realCall ( ) ;", "RPG@8-8 end-proc ;"}, []string{damaged}},
		{"prototype with its end", "x =\ndcl-pr\n    notify extpgm('SEND');\nend-pr;",
			[]string{"INVALID@2-2 x =", "RPG@3-4 dcl-pr notify extpgm ( 'SEND' ) ;", "RPG@5-5 end-pr ;"}, []string{damaged}},
		{"continued name", "x =\nDCL-S\ncustomer...\nId int(10);", []string{"INVALID@2-2 x =", "RPG@3-5 DCL-S customer...\nId int ( 10 ) ;"}, []string{damaged}},
		{"several damaged statements", "x =\ndcl-s\na\ndcl-s\nb ind;", []string{"INVALID@2-2 x =", "INVALID@3-4 dcl-s a", "RPG@5-6 dcl-s b ind ;"},
			[]string{damaged, "SYNTAX_ERROR@3-4 " + noSemicolon}},

		// What is behind the keyword is never lost, even if it is not a name.
		{"end of the text", "x =\ndcl-s\n\n// a", []string{"INVALID@2-3 x = dcl - s"}, []string{"SYNTAX_ERROR@2-3 " + noSemicolon}},
		{"semicolon", "x =\ndcl-s\n;\ny = 1;", []string{"RPG@2-4 x = dcl - s ;", "RPG@5-5 y = 1 ;"}, nil},
		{"directive", "x =\ndcl-s\n/copy A\n;\ny = 1;", []string{"RPG@2-5 x = dcl - s ;", "DIRECTIVE@4-4 /copy A", "RPG@6-6 y = 1 ;"}, nil},
		{"compile-time data", "x =\ndcl-s\n**CTDATA\na int(10);", []string{"INVALID@2-3 x = dcl - s", "DIRECTIVE@4-4 **CTDATA"}, []string{"SYNTAX_ERROR@2-3 " + noSemicolon}},
		{"SQL", "x =\ndcl-s\nexec sql commit;", []string{"INVALID@2-3 x = dcl - s", "SQL@4-4 exec sql commit;"}, []string{"SYNTAX_ERROR@2-3 " + noSemicolon}},
		{"another declaration", "x =\ndcl-s\ndcl-c A 1;", []string{"INVALID@2-3 x = dcl - s", "RPG@4-4 dcl-c A 1 ;"}, []string{"SYNTAX_ERROR@2-3 " + noSemicolon}},
		{"another declaration with its name on the next line", "x =\ndcl-s\n\ndcl-c\nA 1;", []string{"INVALID@2-3 x = dcl - s", "RPG@5-6 dcl-c A 1 ;"}, []string{"SYNTAX_ERROR@2-3 " + noSemicolon}},
	})
	checkSplit(t, []splitCase{
		{"fixed-format line", "       x =\n       dcl-s\n     D a\n       y ind;", []string{"INVALID@1-2 x = dcl - s", "FIXED@3-3 D a", "RPG@4-4 y ind ;"},
			[]string{"SYNTAX_ERROR@1-2 " + noSemicolon, "UNSUPPORTED_SYNTAX@3-3 Fixed-format code is not supported."}},
		{"directive in a column-limited source", "       x =\n       dcl-s\n      /copy A\n       ;", []string{"RPG@1-4 x = dcl - s ;", "DIRECTIVE@3-3 /copy A"}, nil},
		{"ignored columns", "       x =\n       dcl-s" + strings.Repeat(" ", 68) + "ignored\nabcde    y ind;", []string{"INVALID@1-1 x =", "RPG@2-3 dcl-s y ind ;"},
			[]string{"SYNTAX_ERROR@1-1 " + noSemicolon}},
	})
}

func TestUnterminatedLiterals(t *testing.T) {
	const damaged = "SYNTAX_ERROR@2-2 " + noQuote
	checkFree(t, []splitCase{
		{"before a declaration", "x = 'broken\ndcl-s customerId int(10);", []string{"INVALID@2-2 x = 'broken", "RPG@3-3 dcl-s customerId int ( 10 ) ;"}, []string{damaged}},
		{"with a semicolon", "x = 'broken;\nrealCall();", []string{"INVALID@2-2 x = 'broken ;", "RPG@3-3 realCall ( ) ;"}, []string{damaged}},
		{"before a call", "x = 'broken\nrealCall();", []string{"INVALID@2-2 x = 'broken", "RPG@3-3 realCall ( ) ;"}, []string{damaged}},
		{"before a special value", "x = 'broken\n*inlr = *on;", []string{"INVALID@2-2 x = 'broken", "RPG@3-3 *inlr = *on ;"}, []string{damaged}},
		{"before a function", "x = 'broken\n%subst(a:1:1) = 'b';", []string{"INVALID@2-2 x = 'broken", "RPG@3-3 %subst ( a : 1 : 1 ) = 'b' ;"}, []string{damaged}},
		{"before SQL", "x = 'broken\nexec sql commit;", []string{"INVALID@2-2 x = 'broken", "SQL@3-3 exec sql commit;"}, []string{damaged}},
		{"before a directive", "x = 'broken\n/copy A\nrealCall();", []string{"INVALID@2-2 x = 'broken", "DIRECTIVE@3-3 /copy A", "RPG@4-4 realCall ( ) ;"}, []string{damaged}},
		{"at the end of the text", "x = 'broken", []string{"INVALID@2-2 x = 'broken"}, []string{damaged}},
		{"with a prefix", "x = D'broken\nrealCall();", []string{"INVALID@2-2 x = D'broken", "RPG@3-3 realCall ( ) ;"}, []string{damaged}},
		{"with a continuation", "x = 'broken +\nrealCall('a');", []string{"INVALID@2-2 x = 'broken +", "RPG@3-3 realCall ( 'a' ) ;"}, []string{damaged}},
		{"in an open call before another statement", "f('broken\nrealCall();", []string{"INVALID@2-2 f ( 'broken", "RPG@3-3 realCall ( ) ;"}, []string{damaged}},

		// The rest of the same statement must not be reported again.
		{"semicolon on the next line", "x = 'broken\n;\nrealCall();", []string{"INVALID@2-3 x = 'broken ;", "RPG@4-4 realCall ( ) ;"}, []string{"SYNTAX_ERROR@2-3 " + noQuote}},
		{"arguments on the next lines", "f('broken\n  : a\n  : b);\nrealCall();", []string{"INVALID@2-4 f ( 'broken : a : b ) ;", "RPG@5-5 realCall ( ) ;"}, []string{"SYNTAX_ERROR@2-4 " + noQuote}},
		{"separators at the end of the lines", "f('broken :\n  a :\n  g(b));\nrealCall();", []string{"INVALID@2-4 f ( 'broken : a : g ( b ) ) ;", "RPG@5-5 realCall ( ) ;"}, []string{"SYNTAX_ERROR@2-4 " + noQuote}},
		{"condition on the next line", "if a = 'broken\n  and b = 1;\nrealCall();", []string{"INVALID@2-3 if a = 'broken and b = 1 ;", "RPG@4-4 realCall ( ) ;"}, []string{"SYNTAX_ERROR@2-3 " + noQuote}},
		{"condition on the next line, OR", "if a = 'broken\n  OR b = 1;", []string{"INVALID@2-3 if a = 'broken OR b = 1 ;"}, []string{"SYNTAX_ERROR@2-3 " + noQuote}},
		{"two in one call", "f('broken\n  : 'again\n  : b);\nrealCall();", []string{"INVALID@2-4 f ( 'broken : 'again : b ) ;", "RPG@5-5 realCall ( ) ;"}, []string{"SYNTAX_ERROR@2-4 " + noQuote}},

		// These are errors of their own.
		{"the next statement is damaged too", "x = 'broken\ny = f(a));", []string{"INVALID@2-2 x = 'broken", "INVALID@3-3 y = f ( a ) ) ;"}, []string{damaged, "SYNTAX_ERROR@3-3 " + noOpening}},
		{"a later statement has the parenthesis", "f('broken\ng(1);\nh = 2);", []string{"INVALID@2-2 f ( 'broken", "RPG@3-3 g ( 1 ) ;", "INVALID@4-4 h = 2 ) ;"}, []string{damaged, "SYNTAX_ERROR@4-4 " + noOpening}},
		{"SQL before the parenthesis", "f('broken\ng\nexec sql commit;\nh);", []string{"INVALID@2-2 f ( 'broken", "INVALID@3-3 g", "SQL@4-4 exec sql commit;", "INVALID@5-5 h ) ;"},
			[]string{damaged, "SYNTAX_ERROR@3-3 " + noSemicolon, "SYNTAX_ERROR@5-5 " + noOpening}},
		{"a declaration before the parenthesis", "f('broken\ng\ndcl-s a char(1));", []string{"INVALID@2-2 f ( 'broken", "INVALID@3-3 g", "INVALID@4-4 dcl-s a char ( 1 ) ) ;"},
			[]string{damaged, "SYNTAX_ERROR@3-3 " + noSemicolon, "SYNTAX_ERROR@4-4 " + noOpening}},
		{"a declaration follows in an open call", "f('broken\ndcl-s a char(1));", []string{"INVALID@2-2 f ( 'broken", "INVALID@3-3 dcl-s a char ( 1 ) ) ;"}, []string{damaged, "SYNTAX_ERROR@3-3 " + noOpening}},
	})
}

func TestDamagedSQL(t *testing.T) {
	checkFree(t, []splitCase{
		{"quote on one line with a call", "exec sql select 'broken; realCall();", []string{"INVALID@2-2 exec sql select 'broken;", "RPG@2-2 realCall ( ) ;"}, []string{"SYNTAX_ERROR@2-2 " + noQuote}},
		{"delimited name", "exec sql select \"A from T;\nrealCall();", []string{"INVALID@2-2 exec sql select \"A from T;", "RPG@3-3 realCall ( ) ;"}, []string{"SYNTAX_ERROR@2-2 " + noQuote}},
		{"comment", "exec sql select /* A from T;\nrealCall();", []string{"INVALID@2-2 exec sql select /* A from T;", "RPG@3-3 realCall ( ) ;"}, []string{"SYNTAX_ERROR@2-2 " + noCommentEnd}},
		{"no semicolon", "exec sql select A\n  from T\ndcl-s x ind;", []string{"INVALID@2-3 exec sql select A\n  from T", "RPG@4-4 dcl-s x ind ;"}, []string{"SYNTAX_ERROR@2-3 " + noSemicolon}},
		{"no semicolon at the end of the text", "exec sql commit", []string{"INVALID@2-2 exec sql commit"}, []string{"SYNTAX_ERROR@2-2 " + noSemicolon}},
		{"several errors", "exec sql select 'a /* \"\nfrom T\nexec sql commit;", []string{"INVALID@2-3 exec sql select 'a /* \"\nfrom T", "SQL@4-4 exec sql commit;"}, []string{"SYNTAX_ERROR@2-3 " + noQuote}},
	})
}

// damagedCodes must not be searched again and again if they are repeated.
var damagedCodes = []string{
	"f('a\n", "f('a\nb ", "f('a\n: b\n", "x = 'a\nand b\n", "(", ")", "? ", "'a\n", "f('a\n/copy B\n", "f('a\n?\n", "dcl-s a\n", "x = a\n/copy B\n", "x =\ndcl-s\n", "x =\ndcl-s\n\n\n\n// a\n", "x =\ndcl-s\n\n// a\ny ind;\n", "/copy B\n", "a ", ";",
	"(\nend-ds\n", "(\nend-ds +\n", "(\nend-ds;\n", "dcl-ds a;\nb char(\nend-ds;\n",
	"dcl-c\nk (1);\n", "dcl-c\nk (\n", "dcl-c k ((1) + (2));\n", "dcl-c\nk(1);\n",
}

// repeatedCode returns a source of about the given size.
func repeatedCode(code string, size int) string {
	return freeLine + strings.Repeat(code, size/len(code))
}

func TestRepeatedDamagedCode(t *testing.T) {
	for _, code := range damagedCodes {
		text := repeatedCode(code, 1<<12)
		source := lexer.Tokenize(text)
		statements, diagnostics := split("a.rpgle", source)
		checkInvariants(t, text, source, statements, diagnostics)
	}
}
