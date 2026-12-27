package lexer

import (
	"strings"
	"testing"
)

func TestDetectFormat(t *testing.T) {
	tests := []struct {
		source string
		want   Format
	}{
		{"**FREE", FormatFree},
		{"**FREE\nx;", FormatFree},
		{"**free \t \nx;", FormatFree},
		{"**Free\n", FormatFree},
		{"", FormatColumnLimited},
		{" **FREE\n", FormatColumnLimited},
		{"\n**FREE\n", FormatColumnLimited},
		{"**FREE x\n", FormatColumnLimited},
		{"**FREE// x\n", FormatColumnLimited},
		{"**FREEX\n", FormatColumnLimited},
		{"**FRE", FormatColumnLimited},
		{"     H\n", FormatColumnLimited},
	}
	for _, tt := range tests {
		if got := DetectFormat(tt.source); got != tt.want {
			t.Errorf("%q: got %s, want %s", tt.source, got, tt.want)
		}
		if got := Tokenize(tt.source).Format; got != tt.want {
			t.Errorf("%q: Tokenize got %s, want %s", tt.source, got, tt.want)
		}
	}
}

func TestColumnLimited(t *testing.T) {
	to80 := func(s string) string { return s + strings.Repeat(" ", 80-len(s)) }
	tests := []lexCase{
		{"declaration", "       dcl-s total int(10);", "KEYWORD=dcl-s IDENTIFIER=total IDENTIFIER=int LPAREN=( NUMBER=10 RPAREN=) SEMICOLON=;", ""},
		{"columns 1 to 5 are ignored", "00010  dcl-s a ind;", "KEYWORD=dcl-s IDENTIFIER=a IDENTIFIER=ind SEMICOLON=;", ""},
		{"columns 1 to 5 are not bytes", "ééééé  dcl-s a ind;", "KEYWORD=dcl-s IDENTIFIER=a IDENTIFIER=ind SEMICOLON=;", ""},
		{"columns after 80 are ignored", to80("       dcl-s a ind;") + "'\"exec sql", "KEYWORD=dcl-s IDENTIFIER=a IDENTIFIER=ind SEMICOLON=;", ""},
		{"a token ends at column 80", strings.Repeat(" ", 77) + "abcdef", "IDENTIFIER=abc", ""},
		{"blank lines", "\n     \n12345\n" + to80("") + "x", "", ""},
		{"comments", "      * don't\n     C* don't\n     // don't\n      // don't\n             // don't\n       x; // don't", "IDENTIFIER=x SEMICOLON=;", ""},
		{"comment in columns 1 to 5 only", "  //   x;", "IDENTIFIER=x SEMICOLON=;", ""},
		{"directives", "      /copy A,B\n     D/COPY C\n         /include d/e.rpgleinc // text", "DIRECTIVE=/copy A,B DIRECTIVE=/COPY C DIRECTIVE=/include d/e.rpgleinc", ""},
		{"directive ends at column 80", to80("      /copy A,B") + "C", "DIRECTIVE=/copy A,B", ""},
		{"directive starts in column 7", "     /copy A", "FIXED_LINE=/copy A", ""},
		{"fixed-format lines", "     HDFTACTGRP(*NO)\n     C                   EVAL      A = 'x\n     C/EXEC SQL\n     C+ COMMIT\n      x = 1;",
			"FIXED_LINE=HDFTACTGRP(*NO) FIXED_LINE=C                   EVAL      A = 'x FIXED_LINE=C/EXEC SQL FIXED_LINE=C+ COMMIT FIXED_LINE=x = 1;", ""},
		{"fixed-format line ends at column 80", to80("     D rate") + "comment", "FIXED_LINE=D rate", ""},
		{"statement over several lines", "       dcl-s a\n      * comment\n\n         ind;", "KEYWORD=dcl-s IDENTIFIER=a IDENTIFIER=ind SEMICOLON=;", ""},
		{"keyword after a fixed-format line", "     D a\n       dcl-s b ind;", "FIXED_LINE=D a KEYWORD=dcl-s IDENTIFIER=b IDENTIFIER=ind SEMICOLON=;", ""},
		{"continued literal", "       dcl-c A 'x +\n12345    y';", "KEYWORD=dcl-c IDENTIFIER=A STRING='x +\n12345    y' SEMICOLON=;", ""},
		{"continued literal starts in column 8", "       dcl-c A 'x -\n1234567y';", "KEYWORD=dcl-c IDENTIFIER=A INVALID='x - FIXED_LINE=67y';", "UNTERMINATED_STRING@1:16-1:20"},
		{"fixed-format line ends a statement", "       x =\n     D b\n       end-ds;\n       x\n     D b\n       *inlr = *on;", "IDENTIFIER=x EQUAL== FIXED_LINE=D b KEYWORD=end-ds SEMICOLON=; IDENTIFIER=x FIXED_LINE=D b SPECIAL_VALUE=*inlr EQUAL== SPECIAL_VALUE=*on SEMICOLON=;", ""},
		{"literal continued after comments", "       dcl-c A 'x +\n      * it's\n\n12345 // no'\n         y';", "KEYWORD=dcl-c IDENTIFIER=A STRING='x +\n      * it's\n\n12345 // no'\n         y' SEMICOLON=;", ""},
		{"name continued after comments", "       dcl-s quite...\n      * comment\n12345\n         Long ind;", "KEYWORD=dcl-s IDENTIFIER=quite...\n      * comment\n12345\n         Long IDENTIFIER=ind SEMICOLON=;", ""},
		{"name is not continued by a fixed-format line", "       a...\n\n     D b\n       c;", "IDENTIFIER=a DOT=. DOT=. DOT=. FIXED_LINE=D b IDENTIFIER=c SEMICOLON=;", ""},
		{"literal is not continued by a fixed-format line", "       dcl-c A 'x +\n      * y';\n     C z'\n       b;", "KEYWORD=dcl-c IDENTIFIER=A INVALID='x + FIXED_LINE=C z' IDENTIFIER=b SEMICOLON=;", "UNTERMINATED_STRING@1:16-1:20"},
		{"literal is not continued by a directive", "       dcl-c A 'x +\n      /copy B'", "KEYWORD=dcl-c IDENTIFIER=A INVALID='x + DIRECTIVE=/copy B'", "UNTERMINATED_STRING@1:16-1:20"},
		{"SQL comment after a damaged one", "       exec sql /* a\n     C\n       exec sql /* b; */ commit;", "SQL_BLOCK=exec sql /* a FIXED_LINE=C SQL_BLOCK=exec sql /* b; */ commit;",
			"UNTERMINATED_SQL@1:8-1:21 UNTERMINATED_COMMENT@1:17-1:19"},
		{"SQL", "       exec sql select 'a;'\n      * don't;\n\n12345    from T; x;", "SQL_BLOCK=exec sql select 'a;'\n      * don't;\n\n12345    from T; IDENTIFIER=x SEMICOLON=;", ""},
		{"SQL ends at a fixed-format line", "       exec sql commit\n     C  x;", "SQL_BLOCK=exec sql commit FIXED_LINE=C  x;", "UNTERMINATED_SQL@1:8-1:23"},
		{"SQL ends at a directive", "       exec sql commit\n      /eof", "SQL_BLOCK=exec sql commit DIRECTIVE=/eof", "UNTERMINATED_SQL@1:8-1:23"},
		{"compile-time data", "       x;\n**CTDATA A\n     C '", "IDENTIFIER=x SEMICOLON=; DIRECTIVE=**CTDATA A", ""},
		{"a tab is one column", "\t\t\t\t\t\t\tx;", "IDENTIFIER=x SEMICOLON=;", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Tokenize(tt.source)
			checkInvariants(t, tt.source, result)
			if got := describe(t, result.Tokens); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
			if got := describeErrors(result.Errors); got != tt.errors {
				t.Errorf("got errors  %s\nwant errors %s", got, tt.errors)
			}
		})
	}
}
