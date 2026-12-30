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
		{"declaration after an operator", "x =\ndcl-s y ind;", "IDENTIFIER=x EQUAL== KEYWORD=dcl-s IDENTIFIER=y IDENTIFIER=ind SEMICOLON=;", ""},
		{"words without a name on a new line", "x = a\nend-ds;\nx = 1\non-error;\nx = a\ndcl-ds *n;", "IDENTIFIER=x EQUAL== IDENTIFIER=a KEYWORD=end-ds SEMICOLON=; IDENTIFIER=x EQUAL== NUMBER=1 KEYWORD=on-error SEMICOLON=; IDENTIFIER=x EQUAL== IDENTIFIER=a KEYWORD=dcl-ds SPECIAL_VALUE=*n SEMICOLON=;", ""},
		{"word without a name after a damaged name and a directive", "a...\n/copy B\nend-ds;", "IDENTIFIER=a DOT=. DOT=. DOT=. DIRECTIVE=/copy B KEYWORD=end-ds SEMICOLON=;", ""},
		{"words without a name after damage", "a...\nend-ds;\nx = 1 + ...\non-error;", "IDENTIFIER=a DOT=. DOT=. DOT=. KEYWORD=end-ds SEMICOLON=; IDENTIFIER=x EQUAL== NUMBER=1 PLUS=+ DOT=. DOT=. DOT=. KEYWORD=on-error SEMICOLON=;", ""},
		{"subtraction on a new line", "x =\ndcl-s;", "IDENTIFIER=x EQUAL== IDENTIFIER=dcl MINUS=- IDENTIFIER=s SEMICOLON=;", ""},
		{"subtraction on a new line and an operator", "x =\ndcl-s * y -\ndcl-s *y;", "IDENTIFIER=x EQUAL== IDENTIFIER=dcl MINUS=- IDENTIFIER=s MULTIPLY=* IDENTIFIER=y MINUS=- IDENTIFIER=dcl MINUS=- IDENTIFIER=s MULTIPLY=* IDENTIFIER=y SEMICOLON=;", ""},
		{"subtraction on a new line and a word", "if x =\ndcl-s and y >\ndcl-s OR z;", "IDENTIFIER=if IDENTIFIER=x EQUAL== IDENTIFIER=dcl MINUS=- IDENTIFIER=s IDENTIFIER=and IDENTIFIER=y GREATER=> IDENTIFIER=dcl MINUS=- IDENTIFIER=s IDENTIFIER=OR IDENTIFIER=z SEMICOLON=;", ""},
		{"subtraction on a new line in a loop", "for i =\ndcl-s to 5; for i =\ndcl-s DOWNTO 5; for i = 1 to 5 by (\ndcl-s by 5);",
			"IDENTIFIER=for IDENTIFIER=i EQUAL== IDENTIFIER=dcl MINUS=- IDENTIFIER=s IDENTIFIER=to NUMBER=5 SEMICOLON=; IDENTIFIER=for IDENTIFIER=i EQUAL== IDENTIFIER=dcl MINUS=- IDENTIFIER=s IDENTIFIER=DOWNTO NUMBER=5 SEMICOLON=; " +
				"IDENTIFIER=for IDENTIFIER=i EQUAL== NUMBER=1 IDENTIFIER=to NUMBER=5 IDENTIFIER=by LPAREN=( IDENTIFIER=dcl MINUS=- IDENTIFIER=s IDENTIFIER=by NUMBER=5 RPAREN=) SEMICOLON=;", ""},
		{"name on a later line", "x =\nDcl-S // a\n\n  // b\n  y ind;", "IDENTIFIER=x EQUAL== KEYWORD=Dcl-S IDENTIFIER=y IDENTIFIER=ind SEMICOLON=;", ""},
		{"subtraction before a line with an operator", "x =\n    dcl-s\n    + tax;", "IDENTIFIER=x EQUAL== IDENTIFIER=dcl MINUS=- IDENTIFIER=s PLUS=+ IDENTIFIER=tax SEMICOLON=;", ""},
		{"subtraction before a line with an asterisk", "x =\ndcl-s // a\n\n* y;", "IDENTIFIER=x EQUAL== IDENTIFIER=dcl MINUS=- IDENTIFIER=s MULTIPLY=* IDENTIFIER=y SEMICOLON=;", ""},
		{"subtraction before a line with a word", "if x =\ndcl-s\nand y >\ndcl-s // a\nOR z;", "IDENTIFIER=if IDENTIFIER=x EQUAL== IDENTIFIER=dcl MINUS=- IDENTIFIER=s IDENTIFIER=and IDENTIFIER=y GREATER=> IDENTIFIER=dcl MINUS=- IDENTIFIER=s IDENTIFIER=OR IDENTIFIER=z SEMICOLON=;", ""},
		{"subtraction before a line with the end of a loop", "for i =\ndcl-s\n\nto 5;", "IDENTIFIER=for IDENTIFIER=i EQUAL== IDENTIFIER=dcl MINUS=- IDENTIFIER=s IDENTIFIER=to NUMBER=5 SEMICOLON=;", ""},
		{"subtraction in arguments", "f(dcl-s : on-error);\nf(\ndcl-s\n: on-error\n);", "IDENTIFIER=f LPAREN=( IDENTIFIER=dcl MINUS=- IDENTIFIER=s COLON=: IDENTIFIER=on MINUS=- IDENTIFIER=error RPAREN=) SEMICOLON=; " +
			"IDENTIFIER=f LPAREN=( IDENTIFIER=dcl MINUS=- IDENTIFIER=s COLON=: IDENTIFIER=on MINUS=- IDENTIFIER=error RPAREN=) SEMICOLON=;", ""},
		{"subtraction before a line that starts with the end of a declaration", "x =\ndcl-ds\nend-ds;", "IDENTIFIER=x EQUAL== IDENTIFIER=dcl MINUS=- IDENTIFIER=ds KEYWORD=end-ds SEMICOLON=;", ""},
		{"subtraction on the same line and a name on the next one", "x = dcl-s\ny;", "IDENTIFIER=x EQUAL== IDENTIFIER=dcl MINUS=- IDENTIFIER=s IDENTIFIER=y SEMICOLON=;", ""},
		{"subtraction on the same line", "x = dcl-s y;", "IDENTIFIER=x EQUAL== IDENTIFIER=dcl MINUS=- IDENTIFIER=s IDENTIFIER=y SEMICOLON=;", ""},
		{"end of a declaration after an operator", "x = a +\nend-ds b;", "IDENTIFIER=x EQUAL== IDENTIFIER=a PLUS=+ IDENTIFIER=end MINUS=- IDENTIFIER=ds IDENTIFIER=b SEMICOLON=;", ""},
		{"end on the line of the declaration", "dcl-pi *n end-pi;", "KEYWORD=dcl-pi SPECIAL_VALUE=*n KEYWORD=end-pi SEMICOLON=;", ""},
		{"end after a keyword with arguments", "dcl-ds r extname('F') end-ds;", "KEYWORD=dcl-ds IDENTIFIER=r IDENTIFIER=extname LPAREN=( STRING='F' RPAREN=) KEYWORD=end-ds SEMICOLON=;", ""},
		{"after a missing semicolon", "dcl-s a int(10)\ndcl-s b ind;", "KEYWORD=dcl-s IDENTIFIER=a IDENTIFIER=int LPAREN=( NUMBER=10 RPAREN=) KEYWORD=dcl-s IDENTIFIER=b IDENTIFIER=ind SEMICOLON=;", ""},
		{"after a directive", "/if defined(A)\ndcl-s a ind;", "DIRECTIVE=/if defined(A) KEYWORD=dcl-s IDENTIFIER=a IDENTIFIER=ind SEMICOLON=;", ""},
		{"names without a hyphen are not reserved", "return = dcl + free;", "IDENTIFIER=return EQUAL== IDENTIFIER=dcl PLUS=+ IDENTIFIER=free SEMICOLON=;", ""},
	})
}

// ISSUE-035: only a name can follow a word that starts or ends a declaration,
// so a word with a hyphen is never a subtraction there.
func TestKeywordsAfterDeclarationKeywords(t *testing.T) {
	headers := []string{"ctl-opt", "dcl-s", "dcl-c", "dcl-ds", "dcl-pr", "dcl-pi", "dcl-f", "dcl-proc", "dcl-subf", "dcl-parm", "dcl-enum", "end-ds", "end-pr", "end-pi", "end-proc", "end-enum"}
	for _, header := range headers {
		for word := range keywords {
			for between, directive := range map[string]string{" ": "", "\n": "", "\n\n": "", " // a\n // b\n": "", " ? ": " INVALID=?", "\n/copy A\n": " DIRECTIVE=/copy A"} {
				for _, spelled := range []string{word, strings.ToUpper(word), strings.ToUpper(word[:1]) + word[1:]} {
					header := header
					if spelled != word {
						header = strings.ToUpper(header)
					}
					want := "KEYWORD=" + header + directive + " KEYWORD=" + spelled + " SEMICOLON=;"
					text := "x = 1;\n" + header + between + spelled + ";"
					for _, source := range []string{freeLine + text, "       " + strings.ReplaceAll(text, "\n", "\n       ")} {
						result := Tokenize(source)
						checkInvariants(t, source, result)
						if got := describe(t, result.Tokens); !strings.HasSuffix(got, "SEMICOLON=; "+want) {
							t.Errorf("%q\ngot  %s\nwant %s", source, got, want)
						}
					}
				}
			}
		}
	}
	checkFree(t, []lexCase{
		{"names that are a part of a keyword", "dcl-proc end;\nend-proc end;\ndcl-proc dcl;\nend-proc;\ndcl-ds\n  end\n  qualified;\ndcl-s on ind;",
			"KEYWORD=dcl-proc IDENTIFIER=end SEMICOLON=; KEYWORD=end-proc IDENTIFIER=end SEMICOLON=; KEYWORD=dcl-proc IDENTIFIER=dcl SEMICOLON=; KEYWORD=end-proc SEMICOLON=; KEYWORD=dcl-ds IDENTIFIER=end IDENTIFIER=qualified SEMICOLON=; KEYWORD=dcl-s IDENTIFIER=on IDENTIFIER=ind SEMICOLON=;", ""},
		{"negative constant", "dcl-c end -5;\ndcl-c dcl -s;", "KEYWORD=dcl-c IDENTIFIER=end MINUS=- NUMBER=5 SEMICOLON=; KEYWORD=dcl-c IDENTIFIER=dcl MINUS=- IDENTIFIER=s SEMICOLON=;", ""},
		{"longer names", "dcl-s end-dsx;\ndcl-s end-ds_;", "KEYWORD=dcl-s IDENTIFIER=end MINUS=- IDENTIFIER=dsx SEMICOLON=; KEYWORD=dcl-s IDENTIFIER=end MINUS=- IDENTIFIER=ds_ SEMICOLON=;", ""},
		{"subtractions", "x = end-proc;\nx = end-ds;\nx = dcl-s;", "IDENTIFIER=x EQUAL== IDENTIFIER=end MINUS=- IDENTIFIER=proc SEMICOLON=; IDENTIFIER=x EQUAL== IDENTIFIER=end MINUS=- IDENTIFIER=ds SEMICOLON=; IDENTIFIER=x EQUAL== IDENTIFIER=dcl MINUS=- IDENTIFIER=s SEMICOLON=;", ""},
		{"subtraction in a parameter", "dcl-proc p extproc(end-proc);", "KEYWORD=dcl-proc IDENTIFIER=p IDENTIFIER=extproc LPAREN=( IDENTIFIER=end MINUS=- IDENTIFIER=proc RPAREN=) SEMICOLON=;", ""},
		{"operation codes with a hyphen have operands", "on-error end-ds;\ndata-into dcl-s;\nsnd-msg\nend-pr;", "KEYWORD=on-error IDENTIFIER=end MINUS=- IDENTIFIER=ds SEMICOLON=; KEYWORD=data-into IDENTIFIER=dcl MINUS=- IDENTIFIER=s SEMICOLON=; KEYWORD=snd-msg IDENTIFIER=end MINUS=- IDENTIFIER=pr SEMICOLON=;", ""},
	})
}

// ISSUE-037 and ISSUE-038: an open parenthesis before "end-proc;" or "end-ds;"
// can never be closed, so this is the end of a procedure or data structure and
// not a subtraction.
func TestEndOfBlockAfterOpenParenthesis(t *testing.T) {
	for _, word := range []string{"proc", "ds", "pr", "pi", "enum"} {
		checkEndAfterOpenParenthesis(t, word)
	}
	// All other words with a hyphen are still operands there.
	for _, word := range []string{"on-exit", "on-excp", "snd-msg", "ctl-opt", "dcl-ds", "dcl-pr", "dcl-enum"} {
		source := freeLine + "y = f(\n" + word + ";"
		if got := describe(t, Tokenize(source).Tokens); strings.Contains(got, "KEYWORD") {
			t.Errorf("%q: got %s", source, got)
		}
	}
}

func checkEndAfterOpenParenthesis(t *testing.T, word string) {
	replace := func(code string) string { // both words and their upper-case letters
		code = strings.ReplaceAll(code, "end-proc", "end-"+word)
		return strings.ReplaceAll(code, "End-Proc", "End-"+strings.ToUpper(word[:1])+word[1:])
	}
	for _, before := range []string{"y = f(", "y = 1 + (", "y = f(a :", "y = (a +", "y = f((a) +", "y = ) + (", "dcl-s x char(", "dcl-ds s dim(", "x packed(11:", "x char(%len(", "dcl-proc p export(", "f(a.", "f(-", "y = f( // a", "y = f(\n/copy A", "y = f( ? +"} {
		for _, end := range []string{"end-proc;", "End-Proc ;", "end-proc p;", "end-proc // a;\n\n  ;", "end-proc\n  p // a\n;", "end-proc p...\n  q...\n  r;"} {
			for _, between := range []string{"\n", "\n\n  // b\n  "} {
				text := before + between + replace(end) + " a;"
				for _, source := range []string{freeLine + text, "       " + strings.ReplaceAll(text, "\n", "\n       ")} {
					result := Tokenize(source)
					checkInvariants(t, source, result)
					if got := describe(t, result.Tokens); !strings.Contains(got, " KEYWORD="+replace(end[:len("end-proc")])+" ") {
						t.Errorf("%q: got %s", source, got)
					}
				}
			}
		}
	}
	for _, code := range []string{
		"x = end-proc;", "y = 1 +\nend-proc;", "y = f(\nend-proc);", "y = (\nend-proc);", "y = f(\n  end-proc : a);", "y = (\nend-proc + 1;", "y = (\nend-proc p);", "y = (\nend-proc and a;", "y = (\nend-proc.a;",
		"y = f(a) +\nend-proc;", "y = (1) +\nend-proc;", "y = f(end-proc;", "y = f( end-proc p;", "y = f(\nend-proc", "y = f(\nend-proc p", "y = f(\nend-proc // ;", "y = f(\nend-proc\n/copy A\n;", "y = f(\nend-proc a...\n;",
		"y = f(\nend-procs;", "y = f(\nend-proc_;", "y = f(\nend - proc;", "y = f(\nend -proc;", "y = f(\nbend-proc;", "y = f(;\nx = 1 +\nend-proc;", "y = f(\ndcl-c a 1 +\nend-proc;",
		"y = f(\n  end-proc + 1);", "y = f(\n'end-proc;');", "y = f(\n// end-proc;\n1);", "y = f('a+\n  end-proc;');",
	} {
		code = replace(code)
		result := Tokenize(freeLine + code)
		checkInvariants(t, freeLine+code, result)
		if got := describe(t, result.Tokens); strings.Contains(strings.ToLower(got), "keyword=end") {
			t.Errorf("%q: got %s", code, got)
		}
	}
}

func TestIdentifiers(t *testing.T) {
	checkFree(t, []lexCase{
		{"special characters", "#tot@l$ = _x1;", "IDENTIFIER=#tot@l$ EQUAL== IDENTIFIER=_x1 SEMICOLON=;", ""},
		{"national characters", "Größe = наклад£;", "IDENTIFIER=Größe EQUAL== IDENTIFIER=наклад£ SEMICOLON=;", ""},
		{"qualified name", "order.item(2).price = 1;", "IDENTIFIER=order DOT=. IDENTIFIER=item LPAREN=( NUMBER=2 RPAREN=) DOT=. IDENTIFIER=price EQUAL== NUMBER=1 SEMICOLON=;", ""},
		{"continued name", "quiteLong...\n  Name = 1;", "IDENTIFIER=quiteLong...\n  Name EQUAL== NUMBER=1 SEMICOLON=;", ""},
		{"name continued twice", "a... \nb...\nc;", "IDENTIFIER=a... \nb...\nc SEMICOLON=;", ""},
		{"continued after a comment", "get...\n// Calculate current price\n  Price();", "IDENTIFIER=get...\n// Calculate current price\n  Price LPAREN=( RPAREN=) SEMICOLON=;", ""},
		{"continued after a blank line", "long...\n\n  Name();", "IDENTIFIER=long...\n\n  Name LPAREN=( RPAREN=) SEMICOLON=;", ""},
		{"continued after blank lines and comments", "a...\n\n \t\n// it's\n\n  // exec sql\nb...\n\nc = 1;", "IDENTIFIER=a...\n\n \t\n// it's\n\n  // exec sql\nb...\n\nc EQUAL== NUMBER=1 SEMICOLON=;", ""},
		{"comment after the dots", "get... // part 1\n Price;", "IDENTIFIER=get... // part 1\n Price SEMICOLON=;", ""},
		{"a declaration does not continue a name", "a...\n\ndcl-s b ind;", "IDENTIFIER=a DOT=. DOT=. DOT=. KEYWORD=dcl-s IDENTIFIER=b IDENTIFIER=ind SEMICOLON=;", ""},
		{"qualified name split at its period", "a.\nend-ds;", "IDENTIFIER=a DOT=. IDENTIFIER=end MINUS=- IDENTIFIER=ds SEMICOLON=;", ""},
		{"declaration after a damaged name and a directive", "a...\n/copy B\ndcl-s c ind;", "IDENTIFIER=a DOT=. DOT=. DOT=. DIRECTIVE=/copy B KEYWORD=dcl-s IDENTIFIER=c IDENTIFIER=ind SEMICOLON=;", ""},
		{"an SQL statement does not continue a name", "a...\nexec sql commit;", "IDENTIFIER=a DOT=. DOT=. DOT=. SQL_BLOCK=exec sql commit;", ""},
		{"a directive does not continue a name", "a...\n/copy B\nc;", "IDENTIFIER=a DOT=. DOT=. DOT=. DIRECTIVE=/copy B IDENTIFIER=c SEMICOLON=;", ""},
		{"compile-time data does not continue a name", "a...\n\n**CTDATA\nb", "IDENTIFIER=a DOT=. DOT=. DOT=. DIRECTIVE=**CTDATA", ""},
		{"only comments follow", "a...\n\n// b", "IDENTIFIER=a DOT=. DOT=. DOT=.", ""},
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
		{"after a split operator", "if a an...\nd *in03 O... // b\n\nR *in04;", "IDENTIFIER=if IDENTIFIER=a IDENTIFIER=an...\nd SPECIAL_VALUE=*in03 IDENTIFIER=O... // b\n\nR SPECIAL_VALUE=*in04 SEMICOLON=;", ""},
		{"in a split for", "fo...\nr i = 1 t...\no *hival;", "IDENTIFIER=fo...\nr IDENTIFIER=i EQUAL== NUMBER=1 IDENTIFIER=t...\no SPECIAL_VALUE=*hival SEMICOLON=;", ""},
		{"in a split clear", "cle...\nar *nokey *all A;", "IDENTIFIER=cle...\nar SPECIAL_VALUE=*nokey SPECIAL_VALUE=*all IDENTIFIER=A SEMICOLON=;", ""},
		{"in a split reset", "res...\net *nokey *all A;", "IDENTIFIER=res...\net SPECIAL_VALUE=*nokey SPECIAL_VALUE=*all IDENTIFIER=A SEMICOLON=;", ""},
		{"after a split extender", "test(d...\ne) *iso a;", "IDENTIFIER=test LPAREN=( IDENTIFIER=d...\ne RPAREN=) SPECIAL_VALUE=*iso IDENTIFIER=a SEMICOLON=;", ""},
		{"after a split name", "x = an...\ndy *rate;", "IDENTIFIER=x EQUAL== IDENTIFIER=an...\ndy MULTIPLY=* IDENTIFIER=rate SEMICOLON=;", ""},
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
		{"before a function", "x = ?%trim(name);", "IDENTIFIER=x EQUAL== INVALID=? BUILTIN=%trim LPAREN=( IDENTIFIER=name RPAREN=) SEMICOLON=;", "UNEXPECTED_CHARACTER@2:5-2:6"},
		{"before a function, other character", "x = !%char(amount);", "IDENTIFIER=x EQUAL== INVALID=! BUILTIN=%char LPAREN=( IDENTIFIER=amount RPAREN=) SEMICOLON=;", "UNEXPECTED_CHARACTER@2:5-2:6"},
		{"group before a function", "x = ??%len(value);", "IDENTIFIER=x EQUAL== INVALID=?? BUILTIN=%len LPAREN=( IDENTIFIER=value RPAREN=) SEMICOLON=;", "UNEXPECTED_CHARACTER@2:5-2:7"},
		{"before a function without arguments", "x = ?%date();", "IDENTIFIER=x EQUAL== INVALID=? BUILTIN=%date LPAREN=( RPAREN=) SEMICOLON=;", "UNEXPECTED_CHARACTER@2:5-2:6"},
		{"before a function with a file", "x = ?%found(CUSTOMERS);", "IDENTIFIER=x EQUAL== INVALID=? BUILTIN=%found LPAREN=( IDENTIFIER=CUSTOMERS RPAREN=) SEMICOLON=;", "UNEXPECTED_CHARACTER@2:5-2:6"},
		{"percent signs", "x = %%trim(a) ?% 5%;", "IDENTIFIER=x EQUAL== INVALID=% BUILTIN=%trim LPAREN=( IDENTIFIER=a RPAREN=) INVALID=?% NUMBER=5 INVALID=% SEMICOLON=;", "UNEXPECTED_CHARACTER@2:5-2:6 UNEXPECTED_CHARACTER@2:15-2:17 UNEXPECTED_CHARACTER@2:19-2:20"},
		{"before a special value", "x = ?*on;", "IDENTIFIER=x EQUAL== INVALID=? SPECIAL_VALUE=*on SEMICOLON=;", "UNEXPECTED_CHARACTER@2:5-2:6"},
		{"before a multiplication", "x = a ?*b;", "IDENTIFIER=x EQUAL== IDENTIFIER=a INVALID=? MULTIPLY=* IDENTIFIER=b SEMICOLON=;", "UNEXPECTED_CHARACTER@2:7-2:8"},
		{"before a keyword", "?dcl-s a ind;", "INVALID=? KEYWORD=dcl-s IDENTIFIER=a IDENTIFIER=ind SEMICOLON=;", "UNEXPECTED_CHARACTER@2:1-2:2"},
		{"declaration on the next line", "x = ?\ndcl-s a ind;", "IDENTIFIER=x EQUAL== INVALID=? KEYWORD=dcl-s IDENTIFIER=a IDENTIFIER=ind SEMICOLON=;", "UNEXPECTED_CHARACTER@2:5-2:6"},
		{"word without a name on the next line", "x = ?\nend-proc;", "IDENTIFIER=x EQUAL== INVALID=? KEYWORD=end-proc SEMICOLON=;", "UNEXPECTED_CHARACTER@2:5-2:6"},
		{"subtraction on the same line", "x = ? end-ds;", "IDENTIFIER=x EQUAL== INVALID=? IDENTIFIER=end MINUS=- IDENTIFIER=ds SEMICOLON=;", "UNEXPECTED_CHARACTER@2:5-2:6"},
		{"before an operation code", "?return *on;", "INVALID=? IDENTIFIER=return SPECIAL_VALUE=*on SEMICOLON=;", "UNEXPECTED_CHARACTER@2:1-2:2"},
		{"before other tokens", "?'a' ?5 ?D'2025-01-31' ?exec sql commit;", "INVALID=? STRING='a' INVALID=? NUMBER=5 INVALID=? STRING=D'2025-01-31' INVALID=? SQL_BLOCK=exec sql commit;",
			"UNEXPECTED_CHARACTER@2:1-2:2 UNEXPECTED_CHARACTER@2:6-2:7 UNEXPECTED_CHARACTER@2:9-2:10 UNEXPECTED_CHARACTER@2:24-2:25"},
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

// The words that can follow a subtraction are recognized by the whole name,
// not by its first part.
func TestContinuedNamesAfterDeclarationKeywords(t *testing.T) {
	tests := []struct {
		first, second string
		declaration   bool
	}{
		{"or", "derId", true}, {"an", "dRate", true}, {"and", "1", false}, // a part cannot start with a digit
		{"To", "tal", true}, {"downto", "wn", true}, {"BY", "tes", true}, {"and", "roid", true}, {"d", "own", true},
		{"o", "r", false}, {"An", "d", false}, {"t", "O", false}, {"down", "to", false}, {"DOWNT", "o", false}, {"b", "y", false},
	}
	between := []string{"...\n", "... // it's\n\n  // b;\n  "}
	for _, tt := range tests {
		for _, between := range between {
			for _, sameLine := range []string{" ", "\n    "} {
				for _, indent := range []string{"", "       "} {
					text := "x =\ndcl-s" + sameLine + tt.first + between + tt.second + " int(10);"
					if indent == "" {
						text = freeLine + text
					} else {
						text = indent + strings.ReplaceAll(text, "\n", "\n"+indent)
					}
					got := false
					for _, token := range Tokenize(text).Tokens {
						got = got || token.Kind == TokenKeyword
					}
					if got != tt.declaration {
						t.Errorf("%q: declaration %t, want %t", text, got, tt.declaration)
					}
				}
			}
		}
	}

	got := describe(t, Tokenize(freeLine+"x =\ndcl-s\n    o...\n\n    r...\n// c\n    derId int(10);").Tokens)
	if want := "IDENTIFIER=x EQUAL== KEYWORD=dcl-s IDENTIFIER=o...\n\n    r...\n// c\n    derId IDENTIFIER=int LPAREN=( NUMBER=10 RPAREN=) SEMICOLON=;"; !strings.HasSuffix(got, want) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestNameLength(t *testing.T) {
	for text, want := range map[string]int{"": 0, "A": 1, "Customer_1 b": 10, "A$#@.b": 4, "1a": 0, "'a'": 0, ":a": 0, "Größe=1": 7} {
		if got := NameLength(text); got != want {
			t.Errorf("%q: got %d, want %d", text, got, want)
		}
	}
}
