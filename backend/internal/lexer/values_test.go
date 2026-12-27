package lexer

import (
	"reflect"
	"strings"
	"testing"
)

// firstToken returns the first token of the given kind.
func firstToken(t testing.TB, result Result, kind TokenKind) Token {
	t.Helper()
	for _, token := range result.Tokens {
		if token.Kind == kind {
			return token
		}
	}
	t.Fatalf("no %s in %+v", kind, result.Tokens)
	return Token{}
}

func TestName(t *testing.T) {
	tests := []struct{ name, source, want string }{
		{"one line", freeLine + "customerId;", "customerId"},
		{"case is kept", freeLine + "CustomerID;", "CustomerID"},
		{"two lines", freeLine + "get...\n    Customer();", "getCustomer"},
		{"comment and blank line", freeLine + "calculate...\n    // intermediate comment\n\n    Total();", "calculateTotal"},
		{"comment after the dots", freeLine + "calculate... // it's\nTotal();", "calculateTotal"},
		{"comment with dots", freeLine + "a...\n// b...\n// c\nd();", "ad"},
		{"several parts", freeLine + "a...\nb...\n\n\n  c1...\n_d;", "abc1_d"},
		{"Unicode", freeLine + "größe...\n  Übertrag§;", "größeÜbertrag§"},
		{"not continued", freeLine + "a...\n+ b;", "a"},
		{"column-limited", "       get...\n      * comment\n12345\n12345  // comment\n12345     Customer ind;", "getCustomer"},
		{"column-limited, text after column 80", "       get..." + strings.Repeat(" ", 67) + "ignored\n         Customer" + strings.Repeat(" ", 56) + "x", "getCustomer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Tokenize(tt.source)
			token := firstToken(t, result, TokenIdentifier)
			if got := result.Name(token); got != tt.want {
				t.Errorf("%q: got %q, want %q", token.Lexeme, got, tt.want)
			}
		})
	}
}

func TestNameOfOtherTokens(t *testing.T) {
	result := Tokenize(freeLine + "dcl-s x char(1) inz(%trim('a+\nb') + *blank);\nexec sql\ncommit;")
	for _, token := range result.Tokens {
		if got := result.Name(token); got != token.Lexeme {
			t.Errorf("%+v: got %q", token, got)
		}
	}
}

func TestLiteral(t *testing.T) {
	tests := []struct{ name, source, prefix, text string }{
		{"plain", freeLine + "'IBM'", "", "IBM"},
		{"doubled quote", freeLine + "'O''Brien'", "", "O'Brien"},
		{"empty", freeLine + "''", "", ""},
		{"only quotes", freeLine + "''''''", "", "''"},
		{"case is kept", freeLine + "'Abc aBC'", "", "Abc aBC"},
		{"plus", freeLine + "'ABC+\n   DEF'", "", "ABCDEF"},
		{"minus", freeLine + "'ABC-\n   DEF'", "", "ABC   DEF"},
		{"plus and a comment", freeLine + "'ABC+\n// comment\n   DEF'", "", "ABCDEF"},
		{"minus, a comment and blank lines", freeLine + "'ABC-\n\n  // it's; +\n \t\n DEF'", "", "ABC DEF"},
		{"several parts", freeLine + "'A +\n  B-\n  C+\n\n  D'", "", "A B  CD"},
		{"blanks before the sign are kept", freeLine + "'A  +  \n  B'", "", "A  B"},
		{"signs inside a line", freeLine + "'A+B-C +\n+-'", "", "A+B-C +-"},
		{"doubled quotes around a continuation", freeLine + "'it''+\n''s'", "", "it''s"},
		{"slashes in the text", freeLine + "'http://a+\n/b // c'", "", "http://a/b // c"},
		{"looks like a directive", freeLine + "'a +\n/copy b'", "", "a /copy b"},
		{"looks like a directive after a minus", freeLine + "'a-\n  /copy b'", "", "a  /copy b"},
		{"Unicode", freeLine + "'Größe €+\n  日本'", "", "Größe €日本"},
		{"end on a line of its own", freeLine + "'A-\n'", "", "A"},
		{"hexadecimal", freeLine + "X'F1F2'", "X", "F1F2"},
		{"prefix in lower case", freeLine + "x'f1'", "X", "f1"},
		{"date", freeLine + "D'2025-01-31'", "D", "2025-01-31"},
		{"time", freeLine + "T'10.00.00'", "T", "10.00.00"},
		{"timestamp", freeLine + "z'2025-01-31-+\n   10.00.00'", "Z", "2025-01-31-10.00.00"},
		{"hexadecimal continued with minus", freeLine + "X'F1-\n   F2'", "X", "F1F2"},
		{"UCS-2 continued with minus", freeLine + "U'0041-\n   0042'", "U", "00410042"},
		{"graphic continued with minus", freeLine + "G'日-\n   本'", "G", "日本"},
		{"column-limited, plus", "       dcl-c A 'x +\n12345     y';", "", "x y"},
		{"column-limited, minus", "       dcl-c A 'x-\n12345    y';", "", "x  y"},
		{"column-limited, minus in column 8", "       dcl-c A 'x-\n12345  y';", "", "xy"},
		{"column-limited, comments", "       dcl-c A 'x+\n      * it's\n\n12345  // no'\n         y';", "", "xy"},
		{"column-limited, text after column 80", "       dcl-c A 'x+" + strings.Repeat(" ", 62) + "no'\n12345  y-" + strings.Repeat(" ", 71) + "'no\n        z''" + strings.Repeat(" ", 3) + "';", "", "xy z'   "},
		{"column-limited, sign in column 80", "       dcl-c A '" + strings.Repeat("a", 63) + "+' no\n         b';", "", strings.Repeat("a", 63) + "b"},
		{"column-limited, sign in column 80, Unicode", "       dcl-c A 'é" + strings.Repeat("ü", 62) + "-' no\n        b';", "", "é" + strings.Repeat("ü", 62) + " b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Tokenize(tt.source)
			token := firstToken(t, result, TokenString)
			prefix, text := result.Literal(token)
			if prefix != tt.prefix || text != tt.text {
				t.Errorf("%q: got %q, %q, want %q, %q", token.Lexeme, prefix, text, tt.prefix, tt.text)
			}
		})
	}
}

func TestLiteralOfOtherTokens(t *testing.T) {
	result := Tokenize(freeLine + "x = 5 + 'broken\nexec sql select 'a' from T;")
	for _, token := range result.Tokens {
		if prefix, text := result.Literal(token); prefix != "" || text != "" {
			t.Errorf("%+v: got %q, %q, want nothing", token, prefix, text)
		}
	}
}

// Reading a value must not change the tokens.
func TestValuesKeepTokens(t *testing.T) {
	source := freeLine + "a...\nb = 'c''+\n d' + X'F1';"
	result := Tokenize(source)
	for _, token := range result.Tokens {
		result.Name(token)
		result.Literal(token)
	}
	if want := Tokenize(source); !reflect.DeepEqual(result, want) {
		t.Errorf("got %+v, want %+v", result, want)
	}
}
