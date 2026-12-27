package lexer

import "testing"

func TestStrings(t *testing.T) {
	var tests []lexCase
	for _, literal := range []string{
		"'Hello'", "'Customer''s order'", "'Hello; World'", "'https://example.com'", "'// This is text'", "''", "''''", "'a'''",
		"'Größe 注文 😀'", "'\"'", "'/copy X'", "'exec sql'",
		"X'F1F2'", "x'00'", "D'2025-01-31'", "T'10.30.00'", "Z'2025-01-31-10.30.00'", "U'0041'", "G'ab'",
		"'continued +\n   text'", "'continued -  \n text'", "'three +\n lines -\nlong'",
	} {
		tests = append(tests, lexCase{literal, "a = " + literal + ";", "IDENTIFIER=a EQUAL== STRING=" + literal + " SEMICOLON=;", ""})
	}
	tests = append(tests,
		lexCase{"two literals", "'a' 'b'", "STRING='a' STRING='b'", ""},
		lexCase{"name that ends with a prefix letter", "ax'1'", "IDENTIFIER=ax STRING='1'", ""},
		lexCase{"after a continuation", "'a+\n b' + c;", "STRING='a+\n b' PLUS=+ IDENTIFIER=c SEMICOLON=;", ""},
	)
	checkFree(t, tests)
}

func TestUnterminatedStrings(t *testing.T) {
	const next = "\ndcl-s id int(10);"
	const nextTokens = "KEYWORD=dcl-s IDENTIFIER=id IDENTIFIER=int LPAREN=( NUMBER=10 RPAREN=) SEMICOLON=;"
	checkFree(t, []lexCase{
		{"without a semicolon", "dcl-c message 'Broken string" + next,
			"KEYWORD=dcl-c IDENTIFIER=message INVALID='Broken string " + nextTokens, "UNTERMINATED_STRING@2:15-2:29"},
		{"the final semicolon ends the statement", "dcl-c message 'Broken string;  " + next,
			"KEYWORD=dcl-c IDENTIFIER=message INVALID='Broken string SEMICOLON=; " + nextTokens, "UNTERMINATED_STRING@2:15-2:29"},
		{"other semicolons do not", "x = 'a; b" + next, "IDENTIFIER=x EQUAL== INVALID='a; b " + nextTokens, "UNTERMINATED_STRING@2:5-2:10"},
		{"doubled quote at the end", "x = 'it''" + next, "IDENTIFIER=x EQUAL== INVALID='it'' " + nextTokens, "UNTERMINATED_STRING@2:5-2:10"},
		{"only a quote", "x = ';", "IDENTIFIER=x EQUAL== INVALID=' SEMICOLON=;", "UNTERMINATED_STRING@2:5-2:6"},
		{"with a prefix", "x = d'2025;", "IDENTIFIER=x EQUAL== INVALID=d'2025 SEMICOLON=;", "UNTERMINATED_STRING@2:5-2:11"},
		{"continuation without an end", "x = 'a +\n b;" + next, "IDENTIFIER=x EQUAL== INVALID='a + IDENTIFIER=b SEMICOLON=; " + nextTokens, "UNTERMINATED_STRING@2:5-2:9"},
		{"continuation at the end of the text", "x = 'a +", "IDENTIFIER=x EQUAL== INVALID='a +", "UNTERMINATED_STRING@2:5-2:9"},
		{"several", "a = 'x;\nb = 'y;", "IDENTIFIER=a EQUAL== INVALID='x SEMICOLON=; IDENTIFIER=b EQUAL== INVALID='y SEMICOLON=;", "UNTERMINATED_STRING@2:5-2:7 UNTERMINATED_STRING@3:5-3:7"},
	})
}

func TestNumbers(t *testing.T) {
	var tests []lexCase
	for _, number := range []string{"0", "123", "12.50", "0.20", "1000000", ".5", "5.", "1,5", "1E5", "1.2e-10", "67,89E+3", "99999999999999999999999999999999.999"} {
		tests = append(tests, lexCase{number, "x = " + number + ";", "IDENTIFIER=x EQUAL== NUMBER=" + number + " SEMICOLON=;", ""})
	}
	tests = append(tests,
		lexCase{"sign", "x = -5;", "IDENTIFIER=x EQUAL== MINUS=- NUMBER=5 SEMICOLON=;", ""},
		lexCase{"not an exponent", "5e 5e+ 5ex", "NUMBER=5 IDENTIFIER=e NUMBER=5 IDENTIFIER=e PLUS=+ NUMBER=5 IDENTIFIER=ex", ""},
		lexCase{"comma without a digit", "1, 2", "NUMBER=1 COMMA=, NUMBER=2", ""},
		lexCase{"field after a name", "a.b1", "IDENTIFIER=a DOT=. IDENTIFIER=b1", ""},
	)
	checkFree(t, tests)
}
