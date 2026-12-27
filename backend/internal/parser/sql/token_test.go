package sql

import (
	"fmt"
	"strings"
	"testing"
)

func describeTokens(tokens []token) string {
	var parts []string
	for _, t := range tokens {
		switch t.kind {
		case tokenEnd:
			parts = append(parts, "END")
		case tokenInvalid:
			parts = append(parts, "INVALID")
		case tokenString:
			parts = append(parts, "STRING")
		case tokenDelimited:
			parts = append(parts, fmt.Sprintf("%q", t.text))
		default:
			parts = append(parts, t.text)
		}
	}
	return strings.Join(parts, " ")
}

func TestTokenize(t *testing.T) {
	tests := []struct{ name, text, want string }{
		{"empty", "", "END"},
		{"names", "Select customer_Id, X$1#@ from é1", "SELECT CUSTOMER_ID , X$1#@ FROM É1 END"},
		{"names of host variables", ":customer.id:ind", ": CUSTOMER . ID : IND END"},
		{"delimited names", `"CustomerName" "SALES.ORDERS" "A""B" "a;b" """"`, `"CustomerName" "SALES.ORDERS" "A\"B" "a;b" "\"" END`},
		{"literals", `'a' '' 'it''s' 'FROM "x' X'00'`, "STRING STRING STRING STRING X STRING END"},
		{"numbers", "1 1.5 .5 1. 2E3 2e+3 2e-3x 1e t.a", "1 1.5 .5 1. 2E3 2E+3 2E-3 X 1 E T . A END"},
		{"number at the end", "a 1e", "A 1 E END"},
		{"exponent without digits at the end", "a 1e+", "A 1 E + END"},
		{"symbols", "()*,.;+-/=<>?", "( ) * , . ; + - / = <> ? END"},
		{"long symbols", "a||b!!c**d<>e!=f^=g¬=h<=i>=j!<k!>l¬<m¬>n=>o", "A || B !! C ** D <> E != F ^= G ¬= H <= I >= J !< K !> L ¬< M ¬> N => O END"},
		{"comments", "a -- 'b\n// \"c\n/* d /* e */ ' */ f/**/g", "A F G END"},
		{"comment at the end", "a -- b", "A END"},
		{"minus is not a comment", "a - -b", "A - - B END"},
		{"continued literal", "'a +\n\n  // it's\n  b' c", "STRING C END"},
		{"literal that ends after a plus", "'a +' b", "STRING B END"},
		{"blanks", "a\u00a0b\t\r\nc", "A B C END"},
		{"unknown character", "a [ b", "A INVALID END"},
		{"unknown sign", "a ! b", "A INVALID END"},
		{"broken text", "a \xff b", "A INVALID END"},
		{"literal without an end", "a 'b\nc'", "A INVALID END"},
		{"literal without an end after a plus", "a 'b +\n", "A INVALID END"},
		{"continued literal without an end", "a 'b +\nc", "A INVALID END"},
		{"name without an end", "a \"b\nc\"", "A INVALID END"},
		{"names do not continue", "a \"b +\nc\"", "A INVALID END"},
		{"empty name", `a "" b`, "A INVALID END"},
		{"comment without an end", "a /* /* */ b", "A INVALID END"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tokens := tokenize(tt.text)
			if got := describeTokens(tokens); got != tt.want {
				t.Errorf("%q\ngot  %s\nwant %s", tt.text, got, tt.want)
			}
			checkTokens(t, tt.text, tokens)
		})
	}
}

// checkTokens checks what must be true for the tokens of any text.
func checkTokens(t testing.TB, text string, tokens []token) {
	t.Helper()
	offset := -1
	for i, token := range tokens {
		if token.offset <= offset || token.offset > len(text) {
			t.Fatalf("%q: token %d is at %d after %d", text, i, token.offset, offset)
		}
		offset = token.offset
		rest := text[offset:]
		ok := true
		switch token.kind {
		case tokenEnd:
			ok = i == len(tokens)-1 && offset == len(text)
		case tokenInvalid:
			ok = i == len(tokens)-2 && rest != ""
		case tokenString:
			ok = rest[0] == '\''
		case tokenDelimited:
			ok = rest[0] == '"' && token.text != "" && strings.HasPrefix(rest[1:], strings.ReplaceAll(token.text, `"`, `""`)+`"`)
		case tokenWord, tokenNumber, tokenSymbol:
			ok = token.text != "" && strings.HasPrefix(strings.ToUpper(rest), token.text)
		}
		if !ok {
			t.Fatalf("%q: token %d is wrong: %+v", text, i, token)
		}
	}
	if last := tokens[len(tokens)-1]; last.kind != tokenEnd {
		t.Fatalf("%q: the last token is %+v", text, last)
	}
}
