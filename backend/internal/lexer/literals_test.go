package lexer

import "testing"

func TestStrings(t *testing.T) {
	var tests []lexCase
	for _, literal := range []string{
		"'Hello'", "'Customer''s order'", "'Hello; World'", "'https://example.com'", "'// This is text'", "''", "''''", "'a'''",
		"'Größe 注文 😀'", "'\"'", "'/copy X'", "'exec sql'",
		"X'F1F2'", "x'00'", "D'2025-01-31'", "T'10.30.00'", "Z'2025-01-31-10.30.00'", "U'0041'", "G'ab'",
		"'continued +\n   text'", "'continued -  \n text'", "'three +\n lines -\nlong'",
		"'alpha+\n  // comment\n  beta'", "'alpha-\n\n// it''s; +\n\nbeta +\n // two\n gamma'", "'a+\n/copy b'", "'a +\ndcl-s b'", "'a +\nit''s +\nb'", "'a+\n b;+\n dcl-s c+\n d'",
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
		{"operator directly after a continued literal", "if x = 'a +\nb'and y = 'c +\nd'OR z;",
			"IDENTIFIER=if IDENTIFIER=x EQUAL== STRING='a +\nb' IDENTIFIER=and IDENTIFIER=y EQUAL== STRING='c +\nd' IDENTIFIER=OR IDENTIFIER=z SEMICOLON=;", ""},
		{"name directly after a literal", "x = 'a'b;", "IDENTIFIER=x EQUAL== STRING='a' IDENTIFIER=b SEMICOLON=;", ""},
		{"special value on the next line", "x = 'a\n*inlr = *on;", "IDENTIFIER=x EQUAL== INVALID='a SPECIAL_VALUE=*inlr EQUAL== SPECIAL_VALUE=*on SEMICOLON=;", "UNTERMINATED_STRING@2:5-2:7"},
		{"operation code on the next line", "x = 'a\nreturn *on;", "IDENTIFIER=x EQUAL== INVALID='a IDENTIFIER=return SPECIAL_VALUE=*on SEMICOLON=;", "UNTERMINATED_STRING@2:5-2:7"},
		{"only comments after a continuation", "x = 'a +\n\n// b'\n", "IDENTIFIER=x EQUAL== INVALID='a +", "UNTERMINATED_STRING@2:5-2:9"},
		{"declaration after a continuation", "x = 'a +\n\ndcl-s b char(1) inz(' ');", "IDENTIFIER=x EQUAL== INVALID='a + KEYWORD=dcl-s IDENTIFIER=b IDENTIFIER=char LPAREN=( NUMBER=1 RPAREN=) IDENTIFIER=inz LPAREN=( STRING=' ' RPAREN=) SEMICOLON=;", "UNTERMINATED_STRING@2:5-2:9"},
		{"assignment after a continuation", "x = 'a +\n// b\ny = 'c';", "IDENTIFIER=x EQUAL== INVALID='a + IDENTIFIER=y EQUAL== STRING='c' SEMICOLON=;", "UNTERMINATED_STRING@2:5-2:9"},
		{"call after a continuation", "x = 'a -\nf('1' : 'b');", "IDENTIFIER=x EQUAL== INVALID='a - IDENTIFIER=f LPAREN=( STRING='1' COLON=: STRING='b' RPAREN=) SEMICOLON=;", "UNTERMINATED_STRING@2:5-2:9"},
		{"SQL after a continuation", "x = 'a +\nexec sql delete from T where A = ' ';", "IDENTIFIER=x EQUAL== INVALID='a + SQL_BLOCK=exec sql delete from T where A = ' ';", "UNTERMINATED_STRING@2:5-2:9"},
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
