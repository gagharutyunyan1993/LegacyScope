package sql

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

var fuzzSeeds = []string{
	"select A.B, C.*, count(*) into :a:b from S.D as A join \"e.f\" C on A.B = C.D where F in (1, :g) order by H", "insert into A (B) select case when C = 1 then D else E end from F", "update A set (B, C) = (1, D), E = F where current of G",
	"delete from A/B X where X.C between 1 and 2 with nc", "declare A cursor with hold for select sum(B) over(partition by C order by D rows 1 preceding) from E for update of F", "select cast(trim(both 'a' from B) as char(1)) from C where D like 'x' escape 'y'",
	"include A", "prepare A from :b", "merge into A", "select 'a +\n // it's\n b' from C -- d\n;", "/* /* */ */ commit", "select A from ((B join C on D = 1) join E on F = 2), G", "((((", "case case case", "select A from B union select C from D", "\"\"", "'", "/*", "select * from A, A.B, B.A",
}

// FuzzTokenize checks that the tokens cover any text, and that they agree with
// the lexer about the end of a statement.
func FuzzTokenize(f *testing.F) {
	for _, text := range fuzzSeeds {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		tokens := tokenize(text)
		checkTokens(t, text, tokens)

		source := lexer.Tokenize("**FREE\nexec sql " + text)
		if len(source.Tokens) < 2 || source.Tokens[1].Kind != lexer.TokenSQLBlock || len(source.Errors) > 0 && source.Errors[0].Start.Offset < source.Tokens[1].End.Offset {
			return
		}
		block := source.Tokens[1].Lexeme
		tokens = tokenize(block)
		checkTokens(t, block, tokens)
		for i, token := range tokens {
			if token.isSymbol(";") && token.offset != len(block)-1 {
				t.Fatalf("%q: token %d ends the statement too early", block, i)
			}
			if rest := block[token.offset:]; token.kind == tokenInvalid && (rest[0] == '\'' || rest[0] == '"' && !strings.HasPrefix(rest, `""`) || strings.HasPrefix(rest, "/*")) {
				t.Fatalf("%q: token %d has no end", block, i)
			}
		}
	})
}

// FuzzParse checks the result for any text.
func FuzzParse(f *testing.F) {
	for _, text := range fuzzSeeds {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		references, diagnostic := Parse(text, testLocation, []string{"SEND"})
		checkResult(t, text, references, diagnostic)
		again, _ := Parse(text, testLocation, []string{"SEND"})
		if !reflect.DeepEqual(references, again) {
			t.Fatalf("%q: the result is not always the same", text)
		}
	})
}

// FuzzColumns builds statements from known parts, so that all references are
// known. Names that must not be found start with FAKE.
func FuzzColumns(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19})
	f.Add([]byte{1, 5, 0, 1, 1, 9, 9, 0, 3, 7, 0, 2, 0, 12, 0, 0, 0, 13, 5, 6, 1, 0, 2, 11, 3})
	f.Add([]byte{2, 0, 10, 0, 4, 0, 14, 0, 0, 0, 15, 0, 0, 16, 0, 5})
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) > 1000 {
			return
		}
		take := func() byte {
			if len(program) == 0 {
				return 0
			}
			b := program[0]
			program = program[1:]
			return b
		}
		var want []string
		var use model.DependencyType
		column := func() string {
			name := fmt.Sprintf("c%d", len(want))
			tables := "T1|T2"
			switch take() % 5 {
			case 1:
				tables, name = "T1", "\"LIMIT\"."+name
			case 2:
				tables, name = "T2", "t2 . "+name
			case 3:
				tables, name = "T2", "T2."+name
			case 4: // keywords at other places
				name = []string{"OCTETS", "ISO", "CLIENT", "B", "NEXTVAL"}[len(want)%5]
			}
			parts := strings.Split(name, ".")
			want = append(want, fmt.Sprintf("%s %s.%s", use, tables, strings.ToUpper(strings.TrimSpace(parts[len(parts)-1]))))
			return name
		}
		var expression func(depth int) string
		expression = func(depth int) string {
			kind := take()
			if depth > 6 {
				kind %= 6
			}
			inner := func() string { return expression(depth + 1) }
			switch kind % 22 {
			case 1:
				return "'fake1 '' from fake2'"
			case 2:
				return ":fake3.fake4 :fake5"
			case 3:
				return "-1.5e3 /* fake6; ' /* */ */"
			case 4:
				return "current date - 3 days -- fake7'\n"
			case 5:
				return "count(*)"
			case 6:
				return inner() + " + " + inner()
			case 7:
				return "(" + inner() + ")"
			case 8:
				return "fakeFunction(" + inner() + ", " + inner() + ")"
			case 9:
				return "case when " + inner() + " = " + inner() + " then " + inner() + " else " + inner() + " end"
			case 10:
				return "case " + inner() + " when 1 then " + inner() + " end"
			case 11:
				return "cast(" + inner() + " as decimal(9, 2))"
			case 12:
				return "trim(both 'x' from " + inner() + ")"
			case 13:
				return "sum(" + inner() + ") over(partition by " + inner() + " order by " + inner() + " desc)"
			case 14:
				return "FAKE.FAKE(" + inner() + ") || " + inner()
			case 15:
				return "substring(" + inner() + " from 1 for " + inner() + ")"
			case 16:
				return "case when " + inner() + " not between 1 and " + inner() + " or not " + inner() + " is not null then 1 end"
			case 17:
				return "char(" + inner() + ", iso)"
			case 18:
				return "trim(" + inner() + ")"
			case 19:
				return "char_length(" + inner() + ", octets)"
			case 20:
				return "nextval for fake.fake"
			case 21:
				return "substring(" + inner() + " from " + inner() + " for 2)"
			}
			return column()
		}

		use = model.DependencyReads
		text := "select " + expression(0) + " \"USERID\", " + expression(0) + " as fakeName2, (" + expression(0) + ") year into :fake8, :fake9 from t1 \"LIMIT\" join t2"
		want = append(want, "READS T1", "READS T2")
		use = model.DependencyReferences
		text += " on " + expression(0) + " = 1"
		if take()%2 == 0 {
			text += " where " + expression(0) + " <> " + expression(0) + " and " + expression(0) + " in (" + expression(0) + ", 2)"
		}
		if take()%2 == 0 {
			text += " group by " + expression(0) + ", " + expression(0) + " having " + expression(0) + " like 'fake10'"
		}
		text += " order by " + expression(0) + " desc, userid, year fetch first 5 rows only"

		references, diagnostic := Parse(text, testLocation, []string{"SEND"})
		checkResult(t, text, references, diagnostic)
		if got := describeReferences(references); diagnostic != nil || got != strings.Join(want, "\n") {
			t.Fatalf("%s\ngot %+v\n%s\nwant\n%s", text, diagnostic, got, strings.Join(want, "\n"))
		}
	})
}
