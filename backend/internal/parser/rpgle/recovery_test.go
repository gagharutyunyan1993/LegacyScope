package rpgle

import (
	"strings"
	"testing"
	"time"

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

// Damaged code must not be searched again and again. The limit is far above
// the normal time of a few milliseconds.
func TestDamagedCodeIsFast(t *testing.T) {
	const size = 1 << 19
	for _, code := range []string{
		"f('a\n", "f('a\nb ", "f('a\n: b\n", "x = 'a\nand b\n", "(", ")", "? ", "'a\n", "f('a\n/copy B\n", "f('a\n?\n", "dcl-s a\n", "x = a\n/copy B\n", "/copy B\n", "a ", ";",
	} {
		source := lexer.Tokenize(freeLine + strings.Repeat(code, size/len(code)))
		start := time.Now()
		split("a.rpgle", source)
		if took := time.Since(start); took > 2*time.Second {
			t.Errorf("%q: %d KB took %v", code, size>>10, took)
		}
	}
}
