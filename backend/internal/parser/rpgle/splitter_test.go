package rpgle

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

const freeLine = "**FREE\n"

var kindNames = map[statementKind]string{
	statementRPG: "RPG", statementSQL: "SQL", statementDirective: "DIRECTIVE", statementFixed: "FIXED", statementInvalid: "INVALID",
}

// describe writes a statement as KIND@line-line and its lexemes.
func describe(s statement) string {
	parts := []string{fmt.Sprintf("%s@%d-%d", kindNames[s.Kind], s.Location.StartLine, s.Location.EndLine)}
	for _, token := range s.Tokens {
		parts = append(parts, token.Lexeme)
	}
	return strings.Join(parts, " ")
}

func describeAll(statements []statement) string {
	var lines []string
	for _, s := range statements {
		lines = append(lines, describe(s))
	}
	return strings.Join(lines, "\n")
}

// describeDiagnostics writes diagnostics as CODE@line-line message.
func describeDiagnostics(diagnostics []model.Diagnostic) string {
	var lines []string
	for _, d := range diagnostics {
		lines = append(lines, fmt.Sprintf("%s@%d-%d %s", d.Code, d.Location.StartLine, d.Location.EndLine, d.Message))
	}
	return strings.Join(lines, "\n")
}

type splitCase struct {
	name, source string
	want         []string
	diagnostics  []string
}

// checkFree splits fully free code. The line **FREE is added, so the code
// starts on line 2.
func checkFree(t *testing.T, tests []splitCase) {
	t.Helper()
	for i := range tests {
		tests[i].source = freeLine + tests[i].source
		tests[i].want = append([]string{"DIRECTIVE@1-1 **FREE"}, tests[i].want...)
	}
	checkSplit(t, tests)
}

func checkSplit(t *testing.T, tests []splitCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source := lexer.Tokenize(tt.source)
			statements, diagnostics := split("a.rpgle", source)
			checkInvariants(t, tt.source, source, statements, diagnostics)
			if got, want := describeAll(statements), strings.Join(tt.want, "\n"); got != want {
				t.Errorf("source\n%s\ngot\n%s\nwant\n%s", tt.source, got, want)
			}
			if got, want := describeDiagnostics(diagnostics), strings.Join(tt.diagnostics, "\n"); got != want {
				t.Errorf("source\n%s\ngot diagnostics\n%s\nwant\n%s", tt.source, got, want)
			}
		})
	}
}

// checkInvariants checks what must be true for every source.
func checkInvariants(t testing.TB, text string, source lexer.Result, statements []statement, diagnostics []model.Diagnostic) {
	t.Helper()
	if want := lexer.Tokenize(text); !reflect.DeepEqual(source, want) {
		t.Fatalf("%q: the tokens were changed", text)
	}

	// Every token belongs to exactly one statement.
	found := map[int]lexer.Token{}
	start, end := -1, 0
	kinds := map[statementKind]int{}
	for _, s := range statements {
		kinds[s.Kind]++
		first, last := s.Tokens[0], s.Tokens[len(s.Tokens)-1]
		if want := (model.SourceLocation{File: "a.rpgle", StartLine: first.Start.Line, EndLine: last.End.Line}); s.Location != want {
			t.Fatalf("%q: got location %+v, want %+v", text, s.Location, want)
		}
		// Only a directive can lie inside another statement.
		if first.Start.Offset <= start || s.Kind != statementDirective && first.Start.Offset < end {
			t.Fatalf("%q: wrong order:\n%s", text, describeAll(statements))
		}
		start, end = first.Start.Offset, max(end, last.End.Offset)
		for i, token := range s.Tokens {
			if _, ok := found[token.Start.Offset]; ok || i > 0 && token.Start.Offset < s.Tokens[i-1].End.Offset {
				t.Fatalf("%q: %+v is repeated or out of order", text, token)
			}
			found[token.Start.Offset] = token
		}
		checkKind(t, text, s)
	}
	if len(found) != len(source.Tokens)-1 {
		t.Fatalf("%q: got %d of %d tokens", text, len(found), len(source.Tokens)-1)
	}
	conditional := false
	for _, token := range source.Tokens[:len(source.Tokens)-1] {
		if found[token.Start.Offset] != token {
			t.Fatalf("%q: %+v is missing", text, token)
		}
		conditional = conditional || token.Kind == lexer.TokenDirective && isConditional(token.Lexeme)
	}

	// Every lexical error belongs to a damaged statement.
	for _, e := range source.Errors {
		damaged := false
		for _, s := range statements {
			damaged = damaged || s.Kind == statementInvalid && s.Tokens[0].Start.Offset <= e.Start.Offset && e.Start.Offset < s.Tokens[len(s.Tokens)-1].End.Offset
		}
		if !damaged {
			t.Fatalf("%q: no damaged statement for %+v", text, e)
		}
	}

	codes := map[model.DiagnosticCode]int{}
	for _, d := range diagnostics {
		codes[d.Code]++
		want, err := model.NewDiagnostic(d.Code, "file:a.rpgle", d.Location, d.Message)
		if err != nil || d != want || d.Message == "" || d.Location == nil || d.Location.File != "a.rpgle" {
			t.Fatalf("%q: wrong diagnostic %+v", text, d)
		}
	}
	want := map[model.DiagnosticCode]int{}
	if n := kinds[statementInvalid]; n > 0 {
		want[model.DiagnosticSyntaxError] = n
	}
	if n := kinds[statementFixed]; n > 0 {
		want[model.DiagnosticUnsupportedSyntax] = n
	}
	if conditional {
		want[model.DiagnosticConditionalCompilation] = 1
	}
	if !reflect.DeepEqual(codes, want) {
		t.Fatalf("%q: got diagnostics %v, want %v", text, codes, want)
	}
}

// checkKind checks that a statement has the form that its kind promises.
func checkKind(t testing.TB, text string, s statement) {
	t.Helper()
	ok, depth := true, 0
	for i, token := range s.Tokens {
		switch token.Kind {
		case lexer.TokenLParen:
			depth++
		case lexer.TokenRParen:
			depth--
		case lexer.TokenSemicolon:
			ok = ok && i == len(s.Tokens)-1
		case lexer.TokenDirective:
			ok = ok && s.Kind == statementDirective
		case lexer.TokenSQLBlock:
			ok = ok && len(s.Tokens) == 1
		case lexer.TokenFixedLine:
			ok = ok && s.Kind == statementFixed
		case lexer.TokenInvalid:
			ok = ok && s.Kind == statementInvalid
		}
		ok = ok && (depth >= 0 || s.Kind == statementInvalid)
	}
	switch s.Kind {
	case statementRPG:
		ok = ok && depth == 0 && s.Tokens[len(s.Tokens)-1].Kind == lexer.TokenSemicolon
	case statementSQL:
		ok = ok && s.Tokens[0].Kind == lexer.TokenSQLBlock
	case statementDirective:
		ok = ok && len(s.Tokens) == 1 && s.Tokens[0].Kind == lexer.TokenDirective
	case statementFixed:
		for i, token := range s.Tokens {
			ok = ok && token.Kind == lexer.TokenFixedLine && token.Start.Line == s.Tokens[0].Start.Line+i
		}
	}
	if !ok {
		t.Fatalf("%q: wrong kind: %s", text, describe(s))
	}
}

func isConditional(directive string) bool {
	switch strings.ToLower(strings.Fields(directive)[0]) {
	case "/if", "/elseif", "/else", "/endif", "/define", "/undefine", "/eof":
		return true
	}
	return false
}

func TestStatements(t *testing.T) {
	checkFree(t, []splitCase{
		{"example of the task", `
dcl-s customerId int(10);

dcl-s customerName
    varchar(100);

exec sql
    select NAME
    into :customerName
    from CUSTOMERS
    where ID = :customerId;

printInvoice(customerId);

*inlr = *on;
`, []string{
			"RPG@3-3 dcl-s customerId int ( 10 ) ;",
			"RPG@5-6 dcl-s customerName varchar ( 100 ) ;",
			"SQL@8-12 exec sql\n    select NAME\n    into :customerName\n    from CUSTOMERS\n    where ID = :customerId;",
			"RPG@14-14 printInvoice ( customerId ) ;",
			"RPG@16-16 *inlr = *on ;",
		}, nil},
		{"nothing", "", nil, nil},
		{"only comments", "// a;\n\n  // b\n", nil, nil},
		{"one statement", "x = 1;", []string{"RPG@2-2 x = 1 ;"}, nil},
		{"two on one line", "x = 1; y = 2;", []string{"RPG@2-2 x = 1 ;", "RPG@2-2 y = 2 ;"}, nil},
		{"semicolon in a literal", "dcl-c SEP ';';", []string{"RPG@2-2 dcl-c SEP ';' ;"}, nil},
		{"slashes in a literal", "dcl-c URL 'https://example.com';", []string{"RPG@2-2 dcl-c URL 'https://example.com' ;"}, nil},
		{"comment inside", "x = 1 // ;\n  + 2; // y = 3;", []string{"RPG@2-3 x = 1 + 2 ;"}, nil},
		{"semicolon on its own line", "x = 1\n;", []string{"RPG@2-3 x = 1 ;"}, nil},
		{"name after a literal on the next line", "dsply 'a'\n  reply;", []string{"RPG@2-3 dsply 'a' reply ;"}, nil},
		{"empty statement", "x = 1;;", []string{"RPG@2-2 x = 1 ;", "RPG@2-2 ;"}, nil},
		{"SQL between statements", "x = 1; exec sql commit; y = 2;", []string{"RPG@2-2 x = 1 ;", "SQL@2-2 exec sql commit;", "RPG@2-2 y = 2 ;"}, nil},
		{"parentheses in SQL are not checked", "exec sql select (A from T;", []string{"SQL@2-2 exec sql select (A from T;"}, nil},
		{"continued name and literal", "get...\n  Name('a+\n b');", []string{"RPG@2-4 get...\n  Name ( 'a+\n b' ) ;"}, nil},
		{"nested parentheses", "x = (a + (b)) * c(d(1) : (2));", []string{"RPG@2-2 x = ( a + ( b ) ) * c ( d ( 1 ) : ( 2 ) ) ;"}, nil},
	})
}

func TestDeclarationsWithTheirEnd(t *testing.T) {
	checkFree(t, []splitCase{
		{"on one line", "dcl-pi *n end-pi; dcl-ds a likeds(b) end-ds; dcl-pr c end-pr;",
			[]string{"RPG@2-2 dcl-pi *n end-pi ;", "RPG@2-2 dcl-ds a likeds ( b ) end-ds ;", "RPG@2-2 dcl-pr c end-pr ;"}, nil},
		{"on another line", "DCL-PI *n int(10)\n  End-Pi;", []string{"RPG@2-3 DCL-PI *n int ( 10 ) End-Pi ;"}, nil},
		{"without a name", "dcl-pi\nend-pi;\ndcl-ds end-ds;\ndcl-pr\n/copy A\nend-pr;", []string{"RPG@2-3 dcl-pi end-pi ;", "RPG@4-4 dcl-ds end-ds ;", "RPG@5-7 dcl-pr end-pr ;", "DIRECTIVE@6-6 /copy A"}, nil},
		{"procedure", "dcl-proc p end-proc; dcl-proc end-proc p;", []string{"INVALID@2-2 dcl-proc p", "RPG@2-2 end-proc ;", "INVALID@2-2 dcl-proc", "RPG@2-2 end-proc p ;"},
			[]string{"SYNTAX_ERROR@2-2 " + missingSemicolon, "SYNTAX_ERROR@2-2 " + missingSemicolon}},
		{"end of another declaration on the same line", "dcl-s a ind end-proc;\ndcl-pi *n b like(c end-proc;", []string{"INVALID@2-2 dcl-s a ind", "RPG@2-2 end-proc ;", "INVALID@3-3 dcl-pi *n b like ( c", "RPG@3-3 end-proc ;"},
			[]string{"SYNTAX_ERROR@2-2 " + missingSemicolon, "SYNTAX_ERROR@3-3 " + missingParenthesis}},
		{"end of another declaration", "dcl-pi *n\nend-ds;", []string{"INVALID@2-2 dcl-pi *n", "RPG@3-3 end-ds ;"},
			[]string{"SYNTAX_ERROR@2-2 The semicolon at the end of the statement is missing."}},
		{"a procedure needs its semicolon", "dcl-proc a\nend-proc;", []string{"INVALID@2-2 dcl-proc a", "RPG@3-3 end-proc ;"},
			[]string{"SYNTAX_ERROR@2-2 The semicolon at the end of the statement is missing."}},
		{"with a body", "dcl-pr a;\n  b int(10);\nend-pr;", []string{"RPG@2-2 dcl-pr a ;", "RPG@3-3 b int ( 10 ) ;", "RPG@4-4 end-pr ;"}, nil},
	})
}

func TestDirectives(t *testing.T) {
	const conditional = " Conditional compilation directives are not evaluated. All branches are analyzed."
	checkFree(t, []splitCase{
		{"includes", "/copy A,B\n/include 'c.rpgleinc'\nx = 1;", []string{"DIRECTIVE@2-2 /copy A,B", "DIRECTIVE@3-3 /include 'c.rpgleinc'", "RPG@4-4 x = 1 ;"}, nil},
		{"compile-time data", "x = 1;\n**CTDATA a\ny = (2;\n'", []string{"RPG@2-2 x = 1 ;", "DIRECTIVE@3-3 **CTDATA a"}, nil},
		{"compile-time data after an unfinished statement", "x = 1\n** \ny;", []string{"INVALID@2-2 x = 1", "DIRECTIVE@3-3 **"},
			[]string{"SYNTAX_ERROR@2-2 The semicolon at the end of the statement is missing."}},
		{"conditional", "/IF defined(A)\nx = 1;\n/elseif defined(B)\nx = 2;\n/else\nx = 3;\n/endif\n/eof\ny = 1;",
			[]string{"DIRECTIVE@2-2 /IF defined(A)", "RPG@3-3 x = 1 ;", "DIRECTIVE@4-4 /elseif defined(B)", "RPG@5-5 x = 2 ;", "DIRECTIVE@6-6 /else", "RPG@7-7 x = 3 ;",
				"DIRECTIVE@8-8 /endif", "DIRECTIVE@9-9 /eof", "RPG@10-10 y = 1 ;"},
			[]string{"CONDITIONAL_COMPILATION@2-2" + conditional}},
		{"definition only", "x = 1;\n/define A\n/undefine A", []string{"RPG@2-2 x = 1 ;", "DIRECTIVE@3-3 /define A", "DIRECTIVE@4-4 /undefine A"},
			[]string{"CONDITIONAL_COMPILATION@3-3" + conditional}},
		{"end of file directive only", "/eof", []string{"DIRECTIVE@2-2 /eof"}, []string{"CONDITIONAL_COMPILATION@2-2" + conditional}},
		{"undefine only", "/undefine A", []string{"DIRECTIVE@2-2 /undefine A"}, []string{"CONDITIONAL_COMPILATION@2-2" + conditional}},
		{"other directives", "/title if\n/eject\n/free", []string{"DIRECTIVE@2-2 /title if", "DIRECTIVE@3-3 /eject", "DIRECTIVE@4-4 /free"}, nil},
		{"inside a statement", "x = a\n/if defined(B)\n  + b\n/endif\n;\ny = 1;",
			[]string{"RPG@2-6 x = a + b ;", "DIRECTIVE@3-3 /if defined(B)", "DIRECTIVE@5-5 /endif", "RPG@7-7 y = 1 ;"},
			[]string{"CONDITIONAL_COMPILATION@3-3" + conditional}},
		{"both branches inside a statement", "f(\n/if defined(B)\n  b\n/else\n  c\n/endif\n);",
			[]string{"RPG@2-8 f ( b c ) ;", "DIRECTIVE@3-3 /if defined(B)", "DIRECTIVE@5-5 /else", "DIRECTIVE@7-7 /endif"},
			[]string{"CONDITIONAL_COMPILATION@3-3" + conditional}},
		{"between a damaged statement and the next one", "dcl-s x int(10)\n/copy A\ndcl-s y char(3);",
			[]string{"INVALID@2-2 dcl-s x int ( 10 )", "DIRECTIVE@3-3 /copy A", "RPG@4-4 dcl-s y char ( 3 ) ;"},
			[]string{"SYNTAX_ERROR@2-2 The semicolon at the end of the statement is missing."}},
		{"inside a damaged statement", "x = (a\n/copy B\n+ b;\ny = 1;", []string{"INVALID@2-4 x = ( a + b ;", "DIRECTIVE@3-3 /copy B", "RPG@5-5 y = 1 ;"},
			[]string{"SYNTAX_ERROR@2-4 A closing parenthesis is missing."}},
	})
}

func TestColumnLimited(t *testing.T) {
	const fixed = " Fixed-format code is not supported."
	const conditional = " Conditional compilation directives are not evaluated. All branches are analyzed."
	checkSplit(t, []splitCase{
		{"empty", "", nil, nil},
		{"declarations", "      * comment\n       dcl-s a\n12345    char(1);" + strings.Repeat(" ", 63) + "ignored;\n      /COPY B\n       dcl-c X '+';",
			[]string{"RPG@2-3 dcl-s a char ( 1 ) ;", "DIRECTIVE@4-4 /COPY B", "RPG@5-5 dcl-c X '+' ;"}, nil},
		{"one block", "     D a\n     D b\n     D c", []string{"FIXED@1-3 D a D b D c"}, []string{"UNSUPPORTED_SYNTAX@1-3" + fixed}},
		{"blocks divided by other lines", "     D a\n\n     D b\n      * c\n     D d\n      /copy E\n     D f\n     D g\n       dcl-s h ind;\n     D i",
			[]string{"FIXED@1-1 D a", "FIXED@3-3 D b", "FIXED@5-5 D d", "DIRECTIVE@6-6 /copy E", "FIXED@7-8 D f D g", "RPG@9-9 dcl-s h ind ;", "FIXED@10-10 D i"},
			[]string{"UNSUPPORTED_SYNTAX@1-1" + fixed, "UNSUPPORTED_SYNTAX@3-3" + fixed, "UNSUPPORTED_SYNTAX@5-5" + fixed, "UNSUPPORTED_SYNTAX@7-8" + fixed, "UNSUPPORTED_SYNTAX@10-10" + fixed}},
		{"fixed-format line in an unfinished statement", "       dcl-s a\n     D b\n       dcl-s c ind;", []string{"INVALID@1-1 dcl-s a", "FIXED@2-2 D b", "RPG@3-3 dcl-s c ind ;"},
			[]string{"SYNTAX_ERROR@1-1 The semicolon at the end of the statement is missing.", "UNSUPPORTED_SYNTAX@2-2" + fixed}},
		{"fixed-format line after a damaged literal", "       f('broken\n       g\n     D b\n       h);", []string{"INVALID@1-1 f ( 'broken", "INVALID@2-2 g", "FIXED@3-3 D b", "INVALID@4-4 h ) ;"},
			[]string{"SYNTAX_ERROR@1-1 " + noQuote, "SYNTAX_ERROR@2-2 " + noSemicolon, "UNSUPPORTED_SYNTAX@3-3" + fixed, "SYNTAX_ERROR@4-4 " + noOpening}},
		{"conditional", "      /if defined(A)\n     D a\n      /endif", []string{"DIRECTIVE@1-1 /if defined(A)", "FIXED@2-2 D a", "DIRECTIVE@3-3 /endif"},
			[]string{"CONDITIONAL_COMPILATION@1-1" + conditional, "UNSUPPORTED_SYNTAX@2-2" + fixed}},
	})
}

// Statements share the tokens of the lexer unless there is a directive inside.
func TestTokensAreShared(t *testing.T) {
	source := lexer.Tokenize(freeLine + "x = 1;\ny = 2;")
	statements, _ := split("a.rpgle", source)
	if len(statements) != 3 || &statements[1].Tokens[0] != &source.Tokens[1] || &statements[2].Tokens[0] != &source.Tokens[5] {
		t.Fatal("the tokens were copied")
	}
	// Appending to a statement must not overwrite the next one.
	_ = append(statements[1].Tokens, lexer.Token{})
	if source.Tokens[5].Lexeme != "y" {
		t.Error("the statements are not independent")
	}
}
