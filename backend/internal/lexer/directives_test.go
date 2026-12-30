package lexer

import (
	"fmt"
	"strings"
	"testing"

	"legacyscope/internal/measure"
)

func TestDirectives(t *testing.T) {
	var tests []lexCase
	for _, directive := range []string{
		"/copy QRPGLEREF,CUSTPR", "/include copybooks/pricing.rpgleinc", "/if defined(CUSTOMER_TYPES)", "/elseif not defined(A)", "/else", "/endif",
		"/define CUSTOMER_TYPES", "/undefine X", "/eof", "/COPY A,B", "/Include 'my dir/a.rpgleinc'", "/free", "/end-free",
		"/title Customer's list", "/eject", "/space 3", "/set ccsid(*char : *utf8)", "/restore ccsid(*char)", "/overload detail", "/charcount natural",
		"/copy dir//file.rpgleinc", "/copy 'a // b'", `/copy "a // b"`, `/copy "it's // b"`, `/copy 'a " // b'`,
	} {
		tests = append(tests, lexCase{directive, "  " + directive + "  \nx;", "DIRECTIVE=" + directive + " IDENTIFIER=x SEMICOLON=;", ""})
	}
	tests = append(tests,
		lexCase{"comment", "/copy A,B // don't", "DIRECTIVE=/copy A,B", ""},
		lexCase{"comment after quotes", "/copy \"a // b\" // it's\n/copy 'a' // \"", "DIRECTIVE=/copy \"a // b\" DIRECTIVE=/copy 'a'", ""},
		lexCase{"inside a declaration", "dcl-ds a;\n/copy B\nend-ds;", "KEYWORD=dcl-ds IDENTIFIER=a SEMICOLON=; DIRECTIVE=/copy B KEYWORD=end-ds SEMICOLON=;", ""},
		lexCase{"inside a statement", "x = a *\n/if defined(B)\n*day;", "IDENTIFIER=x EQUAL== IDENTIFIER=a MULTIPLY=* DIRECTIVE=/if defined(B) SPECIAL_VALUE=*day SEMICOLON=;", ""},
		lexCase{"not at the start of a line", "x /copy", "IDENTIFIER=x DIVIDE=/ IDENTIFIER=copy", ""},
		lexCase{"division at the start of a line", "x = a\n/ b\n/count\n/copyright;", "IDENTIFIER=x EQUAL== IDENTIFIER=a DIVIDE=/ IDENTIFIER=b DIVIDE=/ IDENTIFIER=count DIVIDE=/ IDENTIFIER=copyright SEMICOLON=;", ""},
	)
	checkFree(t, tests)
}

func TestCompileTimeData(t *testing.T) {
	for _, marker := range []string{"**", "** ", "**CTDATA", "**ctdata NAMES", "**CTDATA(NAMES)", "**FTRANS", "**ALTSEQ"} {
		checkFree(t, []lexCase{
			{marker, "return;\n" + marker + "\nDon't; exec sql\n**CTDATA B\n'", "IDENTIFIER=return SEMICOLON=; DIRECTIVE=" + trimBlanks(marker), ""},
		})
	}
	checkFree(t, []lexCase{
		{"not in column 1", "x = a\n **b;", "IDENTIFIER=x EQUAL== IDENTIFIER=a POWER=** IDENTIFIER=b SEMICOLON=;", ""},
		{"power in column 1", "x = a\n**b;", "IDENTIFIER=x EQUAL== IDENTIFIER=a POWER=** IDENTIFIER=b SEMICOLON=;", ""},
	})
}

func TestSQLBlocks(t *testing.T) {
	var tests []lexCase
	for name, sql := range map[string]string{
		"one line":                          "exec sql commit;",
		"example of the task":               "exec sql\n  select NAME, CREDIT_LIMIT\n    into :customerName, :creditLimit\n    from CUSTOMERS\n    where CUSTOMER_ID = :customerId;",
		"case and spaces":                   "EXEC  \t Sql\n\n  commit ;",
		"semicolon in a literal":            "exec sql SELECT 'A;B' FROM CUSTOMERS;",
		"semicolon in a delimited name":     `exec sql SELECT "NET;TOTAL" FROM "SALES.ORDERS";`,
		"doubled quotes":                    `exec sql SELECT 'it''s; ' , "a"";b" FROM T;`,
		"quotes in quotes":                  `exec sql SELECT '"' , "'" , '--;' , '/*;' FROM T;`,
		"line comment":                      "exec sql select A -- don't; \"\n  from T;",
		"line comment without a space":      "exec sql select A--;\n  from T;",
		"RPG comment":                       "exec sql select A // don't; stop\n  // second;\n  from T;",
		"block comment":                     "exec sql select /* don't; */ A from T;",
		"block comment over several lines":  "exec sql select /* one;\n ' two; \" -- \n exec sql\n three */ A from T;",
		"nested comments":                   "exec sql\n  select\n    /* outer\n       /* inner */\n       ; fakeCall();\n    */\n    NAME into :customerName\n  from CUSTOMERS;",
		"comments nested three levels":      "exec sql select /*;/*;/*;*/;*/;*/ A from T;",
		"neighboring nested comments":       "exec sql select /* /* a; */ b; /* c; */ d; */ A /*;*/ from T;",
		"quotes and hyphens in a comment":   "exec sql select /* ' -- /* \" // */ ; */ A from T;",
		"asterisk after a nested comment":   "exec sql select /* /* */* ; */ A from T;",
		"comment without content":           "exec sql select /**/ A /*/ ; */ from T;",
		"continued literal before a word":   "exec sql select 'a +\n b;'from T;",
		"literal continued after a comment": "exec sql select 'a +\n  // it's;\n\n b;' from T;",
		"multiplication before a comment":   "exec sql select A */* ; */ B from T;",
		"minus and division":                "exec sql set :a = :b - 1 / 2;",
		"continued literal":                 "exec sql select 'a; +\n   b;' from T;",
		"lines that look like code":         "exec sql select A\n/ B,\n/copy ,\n dcl , end from T;",
		"Unicode":                           "exec sql select 'é;' as Größe from 注文;",
		"no statement":                      "exec sql;",
	} {
		tests = append(tests, lexCase{name, sql + "\nx = 1;", "SQL_BLOCK=" + sql + " IDENTIFIER=x EQUAL== NUMBER=1 SEMICOLON=;", ""})
	}
	tests = append(tests,
		lexCase{"more code on the line", "exec sql commit; return;", "SQL_BLOCK=exec sql commit; IDENTIFIER=return SEMICOLON=;", ""},
		lexCase{"after a missing semicolon", "x = 1\nexec sql commit;", "IDENTIFIER=x EQUAL== NUMBER=1 SQL_BLOCK=exec sql commit;", ""},
		lexCase{"other names", "exec sqlx; execsql; exec\nsql;", "IDENTIFIER=exec IDENTIFIER=sqlx SEMICOLON=; IDENTIFIER=execsql SEMICOLON=; IDENTIFIER=exec IDENTIFIER=sql SEMICOLON=;", ""},
		lexCase{"keyword after a block", "exec sql commit;\nend-proc;", "SQL_BLOCK=exec sql commit; KEYWORD=end-proc SEMICOLON=;", ""},
	)
	checkFree(t, tests)
}

func TestDamagedSQL(t *testing.T) {
	checkFree(t, []lexCase{
		{"end of the text", "exec sql select A\n  from T  // no end\n", "SQL_BLOCK=exec sql select A\n  from T", "UNTERMINATED_SQL@2:1-3:9"},
		{"only the keywords", "exec sql", "SQL_BLOCK=exec sql", "UNTERMINATED_SQL@2:1-2:9"},
		{"next SQL statement", "exec sql commit\nexec sql delete from T;", "SQL_BLOCK=exec sql commit SQL_BLOCK=exec sql delete from T;", "UNTERMINATED_SQL@2:1-2:16"},
		{"next declaration", "exec sql commit\n\n  dcl-s a ind;", "SQL_BLOCK=exec sql commit KEYWORD=dcl-s IDENTIFIER=a IDENTIFIER=ind SEMICOLON=;", "UNTERMINATED_SQL@2:1-2:16"},
		{"end of the procedure", "exec sql commit\nend-proc;", "SQL_BLOCK=exec sql commit KEYWORD=end-proc SEMICOLON=;", "UNTERMINATED_SQL@2:1-2:16"},
		{"compile-time data", "exec sql commit\n**CTDATA X\n;", "SQL_BLOCK=exec sql commit DIRECTIVE=**CTDATA X", "UNTERMINATED_SQL@2:1-2:16"},
		{"literal", "exec sql delete from T where A = 'x;\nexec sql delete from U where A = 'y';",
			"SQL_BLOCK=exec sql delete from T where A = 'x; SQL_BLOCK=exec sql delete from U where A = 'y';", "UNTERMINATED_STRING@2:34-2:37"},
		{"literal, statement continues", "exec sql select 'x, B\n  from T;\ny;", "SQL_BLOCK=exec sql select 'x, B\n  from T; IDENTIFIER=y SEMICOLON=;", "UNTERMINATED_STRING@2:17-2:22"},
		{"literal continued with a hyphen", "exec sql select 'x -\ny' from T;", "SQL_BLOCK=exec sql select 'x -\ny' from T;", "UNTERMINATED_STRING@2:17-2:21 UNTERMINATED_STRING@3:2-3:11"},
		{"delimited name", "exec sql select \"x +\n\" from T;", "SQL_BLOCK=exec sql select \"x +\n\" from T;", "UNTERMINATED_STRING@2:17-2:21 UNTERMINATED_STRING@3:1-3:10"},
		{"block comment", "exec sql select /* A from T;\nexec sql /* B;\nx;", "SQL_BLOCK=exec sql select /* A from T; SQL_BLOCK=exec sql /* B; IDENTIFIER=x SEMICOLON=;", "UNTERMINATED_COMMENT@2:17-2:19 UNTERMINATED_COMMENT@3:10-3:12"},
		{"outer comment", "exec sql select /* A /* B; */ from T;\nx;", "SQL_BLOCK=exec sql select /* A /* B; */ from T; IDENTIFIER=x SEMICOLON=;", "UNTERMINATED_COMMENT@2:17-2:19"},
		{"outer comment before a valid block", "exec sql /* A;\nexec sql /* ; /* ; */ */ commit;", "SQL_BLOCK=exec sql /* A; SQL_BLOCK=exec sql /* ; /* ; */ */ commit;", "UNTERMINATED_COMMENT@2:10-2:12"},
		{"two of three comments", "exec sql /* A /* B /* C; */ D;", "SQL_BLOCK=exec sql /* A /* B /* C; */ D;", "UNTERMINATED_COMMENT@2:10-2:12 UNTERMINATED_COMMENT@2:15-2:17"},
		{"directive after a missing semicolon", "exec sql select A from T\n/copy copybooks/invoice.rpgleinc\nexec sql commit;",
			"SQL_BLOCK=exec sql select A from T\n/copy copybooks/invoice.rpgleinc SQL_BLOCK=exec sql commit;", "UNTERMINATED_SQL@2:1-3:33"},
		{"block comment and no semicolon", "exec sql select /* A", "SQL_BLOCK=exec sql select /* A", "UNTERMINATED_SQL@2:1-2:21 UNTERMINATED_COMMENT@2:17-2:19"},
	})
}

// SQL comments can be nested to any depth.
func TestDeeplyNestedComments(t *testing.T) {
	for _, depth := range []int{1, 2, 3, 1000} {
		open, end := strings.Repeat("/* ; ' ", depth), strings.Repeat("*/ ; ", depth-1)
		block := "exec sql select " + open + end + "*/ A from T;"
		checkFree(t, []lexCase{
			{fmt.Sprint(depth, " levels"), block + " x;", "SQL_BLOCK=" + block + " IDENTIFIER=x SEMICOLON=;", ""},
			{fmt.Sprint(depth, " levels in lines"), strings.ReplaceAll(block, " ; ", "\n;\n") + " x;", "SQL_BLOCK=" + strings.ReplaceAll(block, " ; ", "\n;\n") + " IDENTIFIER=x SEMICOLON=;", ""},
		})
	}
}

// Comments without an end must not affect valid ones far behind them.
func TestValidCommentAfterManyDamagedOnes(t *testing.T) {
	const last = "exec sql /* ; */ commit;"
	padding := strings.Repeat("// padding\n", 1<<19/11)
	result := Tokenize(freeLine + "exec sql " + strings.Repeat("/* ", 200) + ";\n" + padding + last)
	if got := result.Tokens[len(result.Tokens)-2].Lexeme; got != last {
		t.Errorf("got %q, want %q", got, last)
	}
	if len(result.Errors) != 200 {
		t.Errorf("got %d errors, want 200", len(result.Errors))
	}
}

// No amount of damage may change how the valid code behind it is read. Else
// text of a comment would look like calls.
func TestValidCodeAfterDamagedComments(t *testing.T) {
	const rest = " IDENTIFIER=realCall LPAREN=( RPAREN=) SEMICOLON=;"
	for _, count := range []int{1, 1000, 2000, 5000} {
		for _, damage := range []string{"exec sql '/*' */* ;\n", "exec sql /*;\n", "exec sql '/*/*/*' */*/*/ /*/ ;\n"} {
			for _, block := range []string{
				"exec sql select /* ; fakeCall(); */ A from T;",
				"exec sql select\n/* ; /* fakeCall();\n/* ; */ */ fakeCall(); */ A from T;",
			} {
				damaged := Tokenize(freeLine + strings.Repeat(damage, count))
				result := Tokenize(freeLine + strings.Repeat(damage, count) + block + "\nrealCall();")
				if len(result.Errors) != len(damaged.Errors) || len(result.Errors) < count {
					t.Errorf("%d times %q: got %d errors, want %d", count, damage, len(result.Errors), len(damaged.Errors))
				}
				last := result.Tokens[max(0, len(result.Tokens)-6):]
				if got, want := describe(t, last), "SQL_BLOCK="+block+rest; got != want {
					t.Errorf("%d times %q:\ngot  %s\nwant %s", count, damage, got, want)
				}
			}
		}
	}
}

// Damaged SQL at the end of the text is still reported after a lot of damage.
func TestDamagedSQLAtEndAfterDamagedComments(t *testing.T) {
	const count, last = 3000, "exec sql select /* ; fakeCall()"
	result := Tokenize(freeLine + strings.Repeat("exec sql '/*' */* ;\n", count) + last)
	line := count + 2
	want := fmt.Sprintf("UNTERMINATED_COMMENT@%d:17-%d:19", line, line)
	if got := describeErrors(result.Errors[count:]); got != want {
		t.Errorf("got errors %s, want %s", got, want)
	}
	if got := result.Tokens[count+1].Lexeme; got != "exec sql select /* ;" {
		t.Errorf("got block %q", got)
	}
}

// damagedCodes must not be searched again and again if they are repeated.
var damagedCodes = []string{
	"exec sql /* ; ", "exec sql /*;\n", "/*", "/* /* */ ", "'/*' */* ", "/* */* ", "*/*", "//*\n", "/*/", "exec sql '/*' */* ;\n",
	"a...\n", "a...\n\n\n\n;\n", "a...\n// b\n", "'a+\n", "'a+\n\n\n", "'a-\n// b'\n", "'a+\nb'c\n", "?%", "?*a", "x =\ndcl-s\n\n\n\n", "x =\ndcl-s // a\n// b\n// c\n", "x =\ndcl-s\n\n// a\ny ",
	"(\nend-ds\n", "(\nend-ds +\n", "(\nend-ds // a\n\n b\n// c\n", "(\nend-ds a...\n", "f(\nend-ds;\n",
}

// repeatedCode returns a source of about the given size.
func repeatedCode(code string, size int) string {
	source := freeLine
	if strings.Contains(code, "/*") {
		source += "exec sql "
	}
	return source + strings.Repeat(code, size/len(code))
}

func TestRepeatedDamagedCode(t *testing.T) {
	for _, code := range damagedCodes {
		source := repeatedCode(code, 1<<12)
		checkInvariants(t, source, Tokenize(source))
	}
}

// longName returns a declaration in an unfinished statement. The lexer looks
// at the start of the name to recognize the declaration, and must not put all
// its parts together for that.
func longName(parts int) string {
	return freeLine + "x =\ndcl-s\n" + strings.Repeat("a...\n", parts) + "b ind;"
}

func TestLongNames(t *testing.T) {
	for _, parts := range []int{1, 2, 10, 1000} {
		source := longName(parts)
		result := Tokenize(source)
		checkInvariants(t, source, result)
		isFound := false
		for _, token := range result.Tokens {
			isFound = isFound || token.Kind == TokenIdentifier && result.Name(token) == strings.Repeat("a", parts)+"b"
		}
		if !isFound {
			t.Errorf("the name with %d parts was not found", parts)
		}
	}
}

func TestMemoryOfLongNames(t *testing.T) {
	small, large := longName(1000), longName(8000)
	measure.MemoryGrowth(t, "long name", 8, func() { Tokenize(small) }, func() { Tokenize(large) })
}
