package lexer

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// describe writes tokens as KIND=lexeme, without the final EOF.
func describe(t testing.TB, tokens []Token) string {
	t.Helper()
	if len(tokens) == 0 || tokens[len(tokens)-1].Kind != TokenEOF {
		t.Fatalf("the tokens do not end with EOF: %v", tokens)
	}
	var parts []string
	for _, token := range tokens[:len(tokens)-1] {
		parts = append(parts, string(token.Kind)+"="+token.Lexeme)
	}
	return strings.Join(parts, " ")
}

// describeErrors writes errors as CODE@line:column-line:column.
func describeErrors(errs []Error) string {
	var parts []string
	for _, e := range errs {
		parts = append(parts, fmt.Sprintf("%s@%d:%d-%d:%d", e.Code, e.Start.Line, e.Start.Column, e.End.Line, e.End.Column))
	}
	return strings.Join(parts, " ")
}

const freeLine = "**FREE\n"

type lexCase struct{ name, source, want, errors string }

// checkFree tokenizes fully free code. The line **FREE is added, so the code
// starts on line 2.
func checkFree(t *testing.T, tests []lexCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Tokenize(freeLine + tt.source)
			checkInvariants(t, freeLine+tt.source, result)
			got := strings.TrimPrefix(strings.TrimPrefix(describe(t, result.Tokens), "DIRECTIVE=**FREE"), " ")
			if got != tt.want {
				t.Errorf("source %s\ngot    %s\nwant   %s", tt.source, got, tt.want)
			}
			if got := describeErrors(result.Errors); got != tt.errors {
				t.Errorf("source %s\ngot errors  %s\nwant errors %s", tt.source, got, tt.errors)
			}
		})
	}
}

func TestDeclarations(t *testing.T) {
	checkFree(t, []lexCase{
		{"example of the task", "dcl-s total packed(11:2) inz(0);",
			"KEYWORD=dcl-s IDENTIFIER=total IDENTIFIER=packed LPAREN=( NUMBER=11 COLON=: NUMBER=2 RPAREN=) IDENTIFIER=inz LPAREN=( NUMBER=0 RPAREN=) SEMICOLON=;", ""},
		{"control options", "ctl-opt dftactgrp(*no);",
			"KEYWORD=ctl-opt IDENTIFIER=dftactgrp LPAREN=( SPECIAL_VALUE=*no RPAREN=) SEMICOLON=;", ""},
		{"constant", "dcl-c TAX_RATE 0.20;", "KEYWORD=dcl-c IDENTIFIER=TAX_RATE NUMBER=0.20 SEMICOLON=;", ""},
		{"data structure", "dcl-ds customer qualified;\n  name varchar(50);\nend-ds;",
			"KEYWORD=dcl-ds IDENTIFIER=customer IDENTIFIER=qualified SEMICOLON=; IDENTIFIER=name IDENTIFIER=varchar LPAREN=( NUMBER=50 RPAREN=) SEMICOLON=; KEYWORD=end-ds SEMICOLON=;", ""},
		{"unnamed", "dcl-ds *n;", "KEYWORD=dcl-ds SPECIAL_VALUE=*n SEMICOLON=;", ""},
		{"subfield without a name", "dcl-ds x;\n*n char(5);", "KEYWORD=dcl-ds IDENTIFIER=x SEMICOLON=; SPECIAL_VALUE=*n IDENTIFIER=char LPAREN=( NUMBER=5 RPAREN=) SEMICOLON=;", ""},
		{"statement over two lines", "dcl-s a\n  char(1);", "KEYWORD=dcl-s IDENTIFIER=a IDENTIFIER=char LPAREN=( NUMBER=1 RPAREN=) SEMICOLON=;", ""},
		{"special value as a constant", "dcl-c LOWEST *loval;", "KEYWORD=dcl-c IDENTIFIER=LOWEST SPECIAL_VALUE=*loval SEMICOLON=;", ""},
	})
}

func TestKeywords(t *testing.T) {
	for _, word := range []string{
		"ctl-opt", "dcl-s", "dcl-c", "dcl-ds", "dcl-pr", "dcl-pi", "dcl-f", "dcl-proc", "end-ds", "end-pr", "end-pi", "end-proc",
		"dcl-subf", "dcl-parm", "dcl-enum", "end-enum", "on-error", "on-excp", "on-exit", "eval-corr", "for-each",
		"data-into", "data-gen", "xml-into", "xml-sax", "snd-msg", "DCL-S", "Dcl-Proc", "eNd-dS",
	} {
		if got, want := describe(t, Tokenize(freeLine+word+";").Tokens), "DIRECTIVE=**FREE KEYWORD="+word+" SEMICOLON=;"; got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	checkFree(t, []lexCase{
		{"subtraction", "amount = price-tax;", "IDENTIFIER=amount EQUAL== IDENTIFIER=price MINUS=- IDENTIFIER=tax SEMICOLON=;", ""},
		{"subtraction of names that form a keyword", "x = end-ds;", "IDENTIFIER=x EQUAL== IDENTIFIER=end MINUS=- IDENTIFIER=ds SEMICOLON=;", ""},
		{"the same in parentheses", "f(dcl-s : on-error);", "IDENTIFIER=f LPAREN=( IDENTIFIER=dcl MINUS=- IDENTIFIER=s COLON=: IDENTIFIER=on MINUS=- IDENTIFIER=error RPAREN=) SEMICOLON=;", ""},
		{"the same after an operation code", "if end-ds > 0;", "IDENTIFIER=if IDENTIFIER=end MINUS=- IDENTIFIER=ds GREATER=> NUMBER=0 SEMICOLON=;", ""},
		{"the same at the start of a line", "x = 1 +\nend-ds;", "IDENTIFIER=x EQUAL== NUMBER=1 PLUS=+ IDENTIFIER=end MINUS=- IDENTIFIER=ds SEMICOLON=;", ""},
		{"longer names", "dcl-sum = 1;", "IDENTIFIER=dcl MINUS=- IDENTIFIER=sum EQUAL== NUMBER=1 SEMICOLON=;", ""},
		{"spaces", "dcl - s;", "IDENTIFIER=dcl MINUS=- IDENTIFIER=s SEMICOLON=;", ""},
		{"the same in a constant", "dcl-c X dcl-s;", "KEYWORD=dcl-c IDENTIFIER=X IDENTIFIER=dcl MINUS=- IDENTIFIER=s SEMICOLON=;", ""},
		{"end on the line of the declaration", "dcl-pi *n end-pi;", "KEYWORD=dcl-pi SPECIAL_VALUE=*n KEYWORD=end-pi SEMICOLON=;", ""},
		{"end after a keyword with arguments", "dcl-ds r extname('F') end-ds;", "KEYWORD=dcl-ds IDENTIFIER=r IDENTIFIER=extname LPAREN=( STRING='F' RPAREN=) KEYWORD=end-ds SEMICOLON=;", ""},
		{"after a missing semicolon", "dcl-s a int(10)\ndcl-s b ind;", "KEYWORD=dcl-s IDENTIFIER=a IDENTIFIER=int LPAREN=( NUMBER=10 RPAREN=) KEYWORD=dcl-s IDENTIFIER=b IDENTIFIER=ind SEMICOLON=;", ""},
		{"after a directive", "/if defined(A)\ndcl-s a ind;", "DIRECTIVE=/if defined(A) KEYWORD=dcl-s IDENTIFIER=a IDENTIFIER=ind SEMICOLON=;", ""},
		{"names without a hyphen are not reserved", "return = dcl + free;", "IDENTIFIER=return EQUAL== IDENTIFIER=dcl PLUS=+ IDENTIFIER=free SEMICOLON=;", ""},
	})
}

func TestIdentifiers(t *testing.T) {
	checkFree(t, []lexCase{
		{"special characters", "#tot@l$ = _x1;", "IDENTIFIER=#tot@l$ EQUAL== IDENTIFIER=_x1 SEMICOLON=;", ""},
		{"national characters", "Größe = наклад£;", "IDENTIFIER=Größe EQUAL== IDENTIFIER=наклад£ SEMICOLON=;", ""},
		{"qualified name", "order.item(2).price = 1;", "IDENTIFIER=order DOT=. IDENTIFIER=item LPAREN=( NUMBER=2 RPAREN=) DOT=. IDENTIFIER=price EQUAL== NUMBER=1 SEMICOLON=;", ""},
		{"continued name", "quiteLong...\n  Name = 1;", "IDENTIFIER=quiteLong...\n  Name EQUAL== NUMBER=1 SEMICOLON=;", ""},
		{"name continued twice", "a... \nb...\nc;", "IDENTIFIER=a... \nb...\nc SEMICOLON=;", ""},
		{"nothing to continue", "a...\n;", "IDENTIFIER=a DOT=. DOT=. DOT=. SEMICOLON=;", ""},
		{"dots inside a line", "a...b;", "IDENTIFIER=a DOT=. DOT=. DOT=. IDENTIFIER=b SEMICOLON=;", ""},
		{"dots inside a line before another name", "a...b\nc;", "IDENTIFIER=a DOT=. DOT=. DOT=. IDENTIFIER=b IDENTIFIER=c SEMICOLON=;", ""},
		{"continuation at the end of the text", "a...", "IDENTIFIER=a DOT=. DOT=. DOT=.", ""},
	})
}

func TestBuiltins(t *testing.T) {
	checkFree(t, []lexCase{
		{"with arguments", "%dech(amount : 11 : 2)", "BUILTIN=%dech LPAREN=( IDENTIFIER=amount COLON=: NUMBER=11 COLON=: NUMBER=2 RPAREN=)", ""},
		{"without arguments", "%date() %eof %found(CUSTOMERS)", "BUILTIN=%date LPAREN=( RPAREN=) BUILTIN=%eof BUILTIN=%found LPAREN=( IDENTIFIER=CUSTOMERS RPAREN=)", ""},
		{"percent sign alone", "x = 5 % 2;", "IDENTIFIER=x EQUAL== NUMBER=5 INVALID=% NUMBER=2 SEMICOLON=;", "UNEXPECTED_CHARACTER@2:7-2:8"},
	})
}

func TestSpecialValuesAndMultiplication(t *testing.T) {
	checkFree(t, []lexCase{
		{"multiplication", "total = price * quantity;", "IDENTIFIER=total EQUAL== IDENTIFIER=price MULTIPLY=* IDENTIFIER=quantity SEMICOLON=;", ""},
		{"without spaces", "total = price*quantity;", "IDENTIFIER=total EQUAL== IDENTIFIER=price MULTIPLY=* IDENTIFIER=quantity SEMICOLON=;", ""},
		{"space only before", "total = price *quantity;", "IDENTIFIER=total EQUAL== IDENTIFIER=price MULTIPLY=* IDENTIFIER=quantity SEMICOLON=;", ""},
		{"space only after", "total = price* quantity;", "IDENTIFIER=total EQUAL== IDENTIFIER=price MULTIPLY=* IDENTIFIER=quantity SEMICOLON=;", ""},
		{"fragment", "price*quantity", "IDENTIFIER=price MULTIPLY=* IDENTIFIER=quantity", ""},
		{"after a number", "x = 2*on;", "IDENTIFIER=x EQUAL== NUMBER=2 MULTIPLY=* IDENTIFIER=on SEMICOLON=;", ""},
		{"after parentheses", "x = (a + b)*c *d;", "IDENTIFIER=x EQUAL== LPAREN=( IDENTIFIER=a PLUS=+ IDENTIFIER=b RPAREN=) MULTIPLY=* IDENTIFIER=c MULTIPLY=* IDENTIFIER=d SEMICOLON=;", ""},
		{"after a function", "x = %len(a)*b;", "IDENTIFIER=x EQUAL== BUILTIN=%len LPAREN=( IDENTIFIER=a RPAREN=) MULTIPLY=* IDENTIFIER=b SEMICOLON=;", ""},
		{"on the next line", "x = price\n  *quantity;", "IDENTIFIER=x EQUAL== IDENTIFIER=price MULTIPLY=* IDENTIFIER=quantity SEMICOLON=;", ""},
		{"assignment", "*inlr = *on;", "SPECIAL_VALUE=*inlr EQUAL== SPECIAL_VALUE=*on SEMICOLON=;", ""},
		{"assignment without spaces", "*inlr=*on;", "SPECIAL_VALUE=*inlr EQUAL== SPECIAL_VALUE=*on SEMICOLON=;", ""},
		{"special value as a factor", "x = *month*rate;", "IDENTIFIER=x EQUAL== SPECIAL_VALUE=*month MULTIPLY=* IDENTIFIER=rate SEMICOLON=;", ""},
		{"special value after multiplication", "x = rate**month * *day;", "IDENTIFIER=x EQUAL== IDENTIFIER=rate POWER=** IDENTIFIER=month MULTIPLY=* SPECIAL_VALUE=*day SEMICOLON=;", ""},
		{"arguments", "usage(*input:*output : *update)", "IDENTIFIER=usage LPAREN=( SPECIAL_VALUE=*input COLON=: SPECIAL_VALUE=*output COLON=: SPECIAL_VALUE=*update RPAREN=)", ""},
		{"after an operation code", "return *on;", "IDENTIFIER=return SPECIAL_VALUE=*on SEMICOLON=;", ""},
		{"position and file", "setll *start ORDERS;", "IDENTIFIER=setll SPECIAL_VALUE=*start IDENTIFIER=ORDERS SEMICOLON=;", ""},
		{"after logical operators", "if a and *in01 or not *in02;", "IDENTIFIER=if IDENTIFIER=a IDENTIFIER=and SPECIAL_VALUE=*in01 IDENTIFIER=or IDENTIFIER=not SPECIAL_VALUE=*in02 SEMICOLON=;", ""},
		{"loop limit", "for i = 1 to *month;", "IDENTIFIER=for IDENTIFIER=i EQUAL== NUMBER=1 IDENTIFIER=to SPECIAL_VALUE=*month SEMICOLON=;", ""},
		{"variable named to", "x = to *rate;", "IDENTIFIER=x EQUAL== IDENTIFIER=to MULTIPLY=* IDENTIFIER=rate SEMICOLON=;", ""},
		{"after an operation extender", "test(de) *iso orderDate;", "IDENTIFIER=test LPAREN=( IDENTIFIER=de RPAREN=) SPECIAL_VALUE=*iso IDENTIFIER=orderDate SEMICOLON=;", ""},
		{"after a condition in parentheses", "if (total) *rate > 1;", "IDENTIFIER=if LPAREN=( IDENTIFIER=total RPAREN=) MULTIPLY=* IDENTIFIER=rate GREATER=> NUMBER=1 SEMICOLON=;", ""},
		{"two special values", "clear *nokey *all REC;", "IDENTIFIER=clear SPECIAL_VALUE=*nokey SPECIAL_VALUE=*all IDENTIFIER=REC SEMICOLON=;", ""},
		{"after a keyword", "on-error *file;", "KEYWORD=on-error SPECIAL_VALUE=*file SEMICOLON=;", ""},
		{"indicator array", "*in(3) = *off;", "SPECIAL_VALUE=*in LPAREN=( NUMBER=3 RPAREN=) EQUAL== SPECIAL_VALUE=*off SEMICOLON=;", ""},
		{"operand after an operation code", "if a *b > 1;", "IDENTIFIER=if IDENTIFIER=a MULTIPLY=* IDENTIFIER=b GREATER=> NUMBER=1 SEMICOLON=;", ""},
		{"special value after an operation code as a factor", "if *month *rate > 1;", "IDENTIFIER=if SPECIAL_VALUE=*month MULTIPLY=* IDENTIFIER=rate GREATER=> NUMBER=1 SEMICOLON=;", ""},
		{"after a call", "f(total) *rate; f(a : d) *rate; f(a)*rate;",
			"IDENTIFIER=f LPAREN=( IDENTIFIER=total RPAREN=) MULTIPLY=* IDENTIFIER=rate SEMICOLON=; IDENTIFIER=f LPAREN=( IDENTIFIER=a COLON=: IDENTIFIER=d RPAREN=) MULTIPLY=* IDENTIFIER=rate SEMICOLON=; " +
				"IDENTIFIER=f LPAREN=( IDENTIFIER=a RPAREN=) MULTIPLY=* IDENTIFIER=rate SEMICOLON=;", ""},
		{"after an operand and a directive", "x = a\n/if defined(B)\n*rate;", "IDENTIFIER=x EQUAL== IDENTIFIER=a DIRECTIVE=/if defined(B) MULTIPLY=* IDENTIFIER=rate SEMICOLON=;", ""},
		{"date format before another argument", "f(*hms:x)", "IDENTIFIER=f LPAREN=( SPECIAL_VALUE=*hms COLON=: IDENTIFIER=x RPAREN=)", ""},
		{"asterisk alone", "dim(*)", "IDENTIFIER=dim LPAREN=( MULTIPLY=* RPAREN=)", ""},
		{"date format with a separator", "%char(d : *ymd&) %char(d:*mdy/ )", "BUILTIN=%char LPAREN=( IDENTIFIER=d COLON=: SPECIAL_VALUE=*ymd& RPAREN=) BUILTIN=%char LPAREN=( IDENTIFIER=d COLON=: SPECIAL_VALUE=*mdy/ RPAREN=)", ""},
		{"date format without a separator", "%date(x : *ymd) / 2", "BUILTIN=%date LPAREN=( IDENTIFIER=x COLON=: SPECIAL_VALUE=*ymd RPAREN=) DIVIDE=/ NUMBER=2", ""},
	})
}

func TestOperators(t *testing.T) {
	checkFree(t, []lexCase{
		{"arithmetic", "a + b - c * d / e ** f", "IDENTIFIER=a PLUS=+ IDENTIFIER=b MINUS=- IDENTIFIER=c MULTIPLY=* IDENTIFIER=d DIVIDE=/ IDENTIFIER=e POWER=** IDENTIFIER=f", ""},
		{"comparison", "a = b <> c < d > e <= f >= g", "IDENTIFIER=a EQUAL== IDENTIFIER=b NOT_EQUAL=<> IDENTIFIER=c LESS=< IDENTIFIER=d GREATER=> IDENTIFIER=e LESS_EQUAL=<= IDENTIFIER=f GREATER_EQUAL=>= IDENTIFIER=g", ""},
		{"assignment", "a += 1; b -= 1; c *= 2; d /= 2; e **= 2;",
			"IDENTIFIER=a PLUS_ASSIGN=+= NUMBER=1 SEMICOLON=; IDENTIFIER=b MINUS_ASSIGN=-= NUMBER=1 SEMICOLON=; IDENTIFIER=c MULTIPLY_ASSIGN=*= NUMBER=2 SEMICOLON=; IDENTIFIER=d DIVIDE_ASSIGN=/= NUMBER=2 SEMICOLON=; IDENTIFIER=e POWER_ASSIGN=**= NUMBER=2 SEMICOLON=;", ""},
		{"without spaces", "a+=b/c-d;", "IDENTIFIER=a PLUS_ASSIGN=+= IDENTIFIER=b DIVIDE=/ IDENTIFIER=c MINUS=- IDENTIFIER=d SEMICOLON=;", ""},
		{"comma", "a , b", "IDENTIFIER=a COMMA=, IDENTIFIER=b", ""},
	})
}

func TestComments(t *testing.T) {
	checkFree(t, []lexCase{
		{"only comments", "// first\n   // second", "", ""},
		{"at the end of a line", "x = 1; // y = 2;\nz = 3;", "IDENTIFIER=x EQUAL== NUMBER=1 SEMICOLON=; IDENTIFIER=z EQUAL== NUMBER=3 SEMICOLON=;", ""},
		{"inside a statement", "x = // it's\n 1;", "IDENTIFIER=x EQUAL== NUMBER=1 SEMICOLON=;", ""},
		{"code in comments", "// delete from CUSTOMERS;\n// fakeProgram();\n// /copy SECRET\n// exec sql commit;\n//*inlr = *on;", "", ""},
		{"division twice is a comment", "x = a//b;", "IDENTIFIER=x EQUAL== IDENTIFIER=a", ""},
	})
}

func TestUnexpectedCharacters(t *testing.T) {
	checkFree(t, []lexCase{
		{"one error for a group", "a = b ?!{ c;\nd;", "IDENTIFIER=a EQUAL== IDENTIFIER=b INVALID=?!{ IDENTIFIER=c SEMICOLON=; IDENTIFIER=d SEMICOLON=;", "UNEXPECTED_CHARACTER@2:7-2:10"},
		{"group ends at a valid token", "a = [b];", "IDENTIFIER=a EQUAL== INVALID=[ IDENTIFIER=b INVALID=] SEMICOLON=;", "UNEXPECTED_CHARACTER@2:5-2:6 UNEXPECTED_CHARACTER@2:7-2:8"},
		{"quotation marks", `a = "b";`, `IDENTIFIER=a EQUAL== INVALID=" IDENTIFIER=b INVALID=" SEMICOLON=;`, "UNEXPECTED_CHARACTER@2:5-2:6 UNEXPECTED_CHARACTER@2:7-2:8"},
		{"non-ASCII", "a = “b;", "IDENTIFIER=a EQUAL== INVALID=“ IDENTIFIER=b SEMICOLON=;", "UNEXPECTED_CHARACTER@2:5-2:6"},
		{"invalid UTF-8", "a\xff\xfeb", "IDENTIFIER=a INVALID=\xff\xfe IDENTIFIER=b", "UNEXPECTED_CHARACTER@2:2-2:4"},
	})
}

func TestEmptySources(t *testing.T) {
	tests := []struct {
		source string
		format Format
		eof    Position
	}{
		{"", FormatColumnLimited, Position{0, 1, 1}},
		{"\n", FormatColumnLimited, Position{1, 2, 1}},
		{"\n\n  ", FormatColumnLimited, Position{4, 3, 3}},
		{"**FREE", FormatFree, Position{6, 1, 7}},
		{"**FREE\n// é", FormatFree, Position{12, 2, 5}},
	}
	for _, tt := range tests {
		result := Tokenize(tt.source)
		if result.Format != tt.format {
			t.Errorf("%q: got format %s, want %s", tt.source, result.Format, tt.format)
		}
		if len(result.Errors) != 0 {
			t.Errorf("%q: got errors %v", tt.source, result.Errors)
		}
		if n := len(result.Tokens); n == 0 || result.Tokens[n-1] != (Token{TokenEOF, "", tt.eof, tt.eof}) {
			t.Errorf("%q: got %+v, want EOF at %+v", tt.source, result.Tokens, tt.eof)
		}
	}
}

func TestPositions(t *testing.T) {
	const source = "**FREE\n\tx = 'é😀';// ü\n\n  nächste\n"
	want := []Token{
		{TokenDirective, "**FREE", Position{0, 1, 1}, Position{6, 1, 7}},
		{TokenIdentifier, "x", Position{8, 2, 2}, Position{9, 2, 3}},
		{TokenEqual, "=", Position{10, 2, 4}, Position{11, 2, 5}},
		{TokenString, "'é😀'", Position{12, 2, 6}, Position{20, 2, 10}},
		{TokenSemicolon, ";", Position{20, 2, 10}, Position{21, 2, 11}},
		{TokenIdentifier, "nächste", Position{30, 4, 3}, Position{38, 4, 10}},
		{TokenEOF, "", Position{39, 5, 1}, Position{39, 5, 1}},
	}
	result := Tokenize(source)
	checkInvariants(t, source, result)
	if !reflect.DeepEqual(result.Tokens, want) {
		t.Errorf("got  %+v\nwant %+v", result.Tokens, want)
	}
}

// checkInvariants checks what must hold for any text, valid or not. It computes
// positions independently of the lexer.
func checkInvariants(t testing.TB, source string, result Result) {
	t.Helper()
	positions := map[int]Position{}
	position := Position{0, 1, 1}
	for offset, r := range source {
		position.Offset = offset
		positions[offset] = position
		position.Column++
		if r == '\n' {
			position.Line++
			position.Column = 1
		}
	}
	position.Offset = len(source)
	positions[len(source)] = position

	previous := Position{}
	for i, token := range result.Tokens {
		if positions[token.Start.Offset] != token.Start || positions[token.End.Offset] != token.End {
			t.Fatalf("%q: wrong position of %+v", source, token)
		}
		if token.Start.Offset > token.End.Offset || source[token.Start.Offset:token.End.Offset] != token.Lexeme {
			t.Fatalf("%q: the lexeme does not match the source: %+v", source, token)
		}
		if token.Start.Offset < previous.Offset {
			t.Fatalf("%q: %+v overlaps the token before it", source, token)
		}
		if last := i == len(result.Tokens)-1; (token.Kind == TokenEOF) != last || (token.Lexeme == "") != last {
			t.Fatalf("%q: EOF must be the last and the only empty token: %+v", source, result.Tokens)
		}
		previous = token.End
	}
	if previous != position {
		t.Fatalf("%q: EOF is at %+v, want %+v", source, previous, position)
	}
	offset := 0
	for _, e := range result.Errors {
		if positions[e.Start.Offset] != e.Start || positions[e.End.Offset] != e.End || e.Start.Offset >= e.End.Offset || e.Start.Offset < offset {
			t.Fatalf("%q: wrong position or order of errors: %+v", source, result.Errors)
		}
		offset = e.Start.Offset
	}
}
