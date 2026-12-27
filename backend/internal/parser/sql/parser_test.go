package sql

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

func describeTable(name model.NameExpression) string {
	if name.Qualifier != nil {
		return *name.Qualifier + "/" + name.Text
	}
	return name.Text
}

// describeReference writes a table as "READS LIBRARY/TABLE", with " *" if all
// columns may be meant, a column as "READS TABLE.COLUMN" with all tables that
// can own it, and a file with its patterns.
func describeReference(r model.Reference) string {
	text := string(r.Type) + " "
	switch r.TargetKind {
	case model.TargetTable:
		text += describeTable(r.Name)
	case model.TargetColumn:
		var tables []string
		for _, table := range r.CandidateTables {
			tables = append(tables, describeTable(table))
		}
		text += strings.Join(tables, "|") + "." + r.Name.Text
	default:
		text += r.Name.Text + " " + strings.Join(r.PathPatterns, " ")
	}
	if r.AllColumns {
		text += " *"
	}
	return text
}

func describeReferences(references []Reference) string {
	var lines []string
	for _, r := range references {
		lines = append(lines, describeReference(r.Reference))
	}
	return strings.Join(lines, "\n")
}

var testLocation = model.SourceLocation{File: "src/orders/ORDER.sqlrpgle", StartLine: 3, EndLine: 7}

type parseCase struct {
	name, text string
	want       []string
}

func checkParse(t *testing.T, tests []parseCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			texts := []string{"exec sql " + tt.text + ";", tt.text}
			if !strings.Contains(tt.text, "'") {
				texts = append(texts, "Exec\tSQL -- 'c\n"+strings.ReplaceAll(tt.text, " ", " /* from X; */\n ")+"\n;")
			}
			for _, text := range texts {
				references, diagnostic := Parse(text, testLocation, []string{"SEND"})
				checkResult(t, text, references, diagnostic)
				if diagnostic != nil {
					t.Fatalf("%s\ngot %s: %s", text, diagnostic.Code, diagnostic.Message)
				}
				if got, want := describeReferences(references), strings.Join(tt.want, "\n"); got != want {
					t.Fatalf("%s\ngot\n%s\nwant\n%s", text, got, want)
				}
			}
		})
	}
}

// checkResult checks what must be true for the result of any text.
func checkResult(t testing.TB, text string, references []Reference, diagnostic *model.Diagnostic) {
	t.Helper()
	if diagnostic != nil {
		fits := diagnostic.Code == model.DiagnosticSyntaxError || diagnostic.Code == model.DiagnosticDynamicSQL || diagnostic.Code == model.DiagnosticUnsupportedSQL
		if !fits || len(references) > 0 || *diagnostic.Location != testLocation || diagnostic.FileID != model.FileID(testLocation.File) || diagnostic.Message == "" {
			t.Fatalf("%q: got %+v and %d references", text, diagnostic, len(references))
		}
		return
	}
	if !slices.IsSortedFunc(references, func(a, b Reference) int { return cmp.Compare(a.Offset, b.Offset) }) {
		t.Fatalf("%q: the references are not in the order of the text", text)
	}
	tables := map[string]bool{}
	for _, r := range references {
		if r.TargetKind == model.TargetTable {
			tables[describeTable(r.Name)] = true
		}
	}
	for _, r := range references {
		what := describeReference(r.Reference)
		name := r.Name.Text
		if rest := text[r.Offset:]; !strings.HasPrefix(strings.ToUpper(rest), name) && !strings.HasPrefix(rest, `"`+strings.ReplaceAll(name, `"`, `""`)+`"`) {
			t.Fatalf("%q: %s is not at offset %d", text, what, r.Offset)
		}
		if name == "" || r.Name.Kind != model.NameLiteral || r.Location != testLocation || r.CandidateTables == nil || r.PathPatterns == nil || strings.Join(r.Scope, "/") != "SEND" {
			t.Fatalf("%q: the fields of %s are wrong: %+v", text, what, r)
		}
		fits := false
		switch r.TargetKind {
		case model.TargetTable:
			fits = len(r.CandidateTables) == 0 && len(r.PathPatterns) == 0
		case model.TargetColumn:
			fits = len(r.CandidateTables) > 0 && len(r.PathPatterns) == 0 && !r.AllColumns && r.Name.Qualifier == nil
			for i, table := range r.CandidateTables {
				fits = fits && tables[describeTable(table)] && !slices.ContainsFunc(r.CandidateTables[:i], func(other model.NameExpression) bool { return describeTable(other) == describeTable(table) })
			}
		case model.TargetFile:
			fits = r.Type == model.DependencyIncludes && len(r.PathPatterns) == 1 && !r.AllColumns
		}
		if !fits {
			t.Fatalf("%q: the fields of %s do not fit: %+v", text, what, r)
		}
	}
}

func TestSelect(t *testing.T) {
	checkParse(t, []parseCase{
		{"one column", "select NAME into :name from CUSTOMERS where CUSTOMER_ID = :id", []string{"READS CUSTOMERS.NAME", "READS CUSTOMERS", "REFERENCES CUSTOMERS.CUSTOMER_ID"}},
		{"all columns", "select * into :row from CUSTOMERS", []string{"READS CUSTOMERS *"}},
		{"all columns and one more", "select *, NAME from CUSTOMERS", []string{"READS CUSTOMERS.NAME", "READS CUSTOMERS *"}},
		{"all columns of a join", "select * from A, B join C on 1 = 1", []string{"READS A *", "READS B *", "READS C *"}},
		{"all columns of one table", "select C.*, O.ID from CUSTOMERS C join ORDERS as O on C.ID = O.ID", []string{"READS ORDERS.ID", "READS CUSTOMERS *", "READS ORDERS", "REFERENCES CUSTOMERS.ID", "REFERENCES ORDERS.ID"}},
		{"all columns of a table with a schema", "select SALES.ORDERS.*, CUSTOMERS.* from SALES.ORDERS, CUSTOMERS, ITEMS", []string{"READS SALES/ORDERS *", "READS CUSTOMERS *", "READS ITEMS"}},
		{"count", "select count(*), COUNT_BIG( * ) into :a, :b from T", []string{"READS T"}},
		{"distinct", "select distinct A, count(distinct B), sum(all C) from T", []string{"READS T.A", "READS T.B", "READS T.C", "READS T"}},
		{"all rows", "select all A from T", []string{"READS T.A", "READS T"}},
		{"ambiguous column", "select C.NAME, STATUS into :customerName, :status from CUSTOMERS C join INVOICES I on I.CUSTOMER_ID = C.CUSTOMER_ID",
			[]string{"READS CUSTOMERS.NAME", "READS CUSTOMERS|INVOICES.STATUS", "READS CUSTOMERS", "READS INVOICES", "REFERENCES INVOICES.CUSTOMER_ID", "REFERENCES CUSTOMERS.CUSTOMER_ID"}},
		{"table with itself", "select A.X, Y, B.* from T A, T as B, T", []string{"READS T.X", "READS T.Y", "READS T", "READS T *", "READS T"}},
		{"names for results", "select A as B, C D, E as \"F\", G \"H\", (I) as FROM_, J year from T", []string{"READS T.A", "READS T.C", "READS T.E", "READS T.G", "READS T.I", "READS T.J", "READS T"}},
		{"repeated names", "select A, A + a from T where A = 1", []string{"READS T.A", "READS T.A", "READS T.A", "READS T", "REFERENCES T.A"}},
		{"grouping", "select A, sum(B) from T where C > 0 group by A, year(D) having max(E) > 1 and count(*) > 2 order by F desc, 1 asc nulls first, G nulls last",
			[]string{"READS T.A", "READS T.B", "READS T", "REFERENCES T.C", "REFERENCES T.A", "REFERENCES T.D", "REFERENCES T.E", "REFERENCES T.F", "REFERENCES T.G"}},
		{"grouping sets", "select 1 from T group by grouping sets ((A, B), (C), ()), rollup(D, (E, F)), cube(G), GROUPING", []string{"READS T", "REFERENCES T.A", "REFERENCES T.B", "REFERENCES T.C", "REFERENCES T.D", "REFERENCES T.E", "REFERENCES T.F", "REFERENCES T.G", "REFERENCES T.GROUPING"}},
		{"sorted by the name of a result", "select A + 1 as TOTAL, B from T where TOTAL = 1 order by TOTAL, abs(total), T.TOTAL, B", []string{"READS T.A", "READS T.B", "READS T", "REFERENCES T.TOTAL", "REFERENCES T.TOTAL", "REFERENCES T.B"}},
		{"names of one source with another case", `select A "x" from T order by "x", X`, []string{"READS T.A", "READS T", "REFERENCES T.X"}},
		{"indicators", "select A, B, C into :a :ai, :ds.b:ds.bi, : c indicator : ci from T", []string{"READS T.A", "READS T.B", "READS T.C", "READS T"}},
	})
}

func TestTables(t *testing.T) {
	checkParse(t, []parseCase{
		{"schema", "select ORDERS.A, sales.orders.B from Sales.Orders", []string{"READS SALES/ORDERS.A", "READS SALES/ORDERS.B", "READS SALES/ORDERS"}},
		{"library", "select ORDERS.A from SALES/ORDERS", []string{"READS SALES/ORDERS.A", "READS SALES/ORDERS"}},
		{"delimited name with a dot", `select "NET.TOTAL" from "SALES.ORDERS" where "SALES.ORDERS".A = 1`, []string{"READS SALES.ORDERS.NET.TOTAL", "READS SALES.ORDERS", "REFERENCES SALES.ORDERS.A"}},
		{"delimited names", `select "CustomerName", "NAME", "A""B" from "Sales"."orders" "o" where "o"."x" = 1`, []string{"READS Sales/orders.CustomerName", "READS Sales/orders.NAME", `READS Sales/orders.A"B`, "READS Sales/orders", "REFERENCES Sales/orders.x"}},
		{"delimited keywords", `select "FROM", "NULL", "CASE" from "WHERE" "ON" where "ON"."SELECT" = 1`, []string{"READS WHERE.FROM", "READS WHERE.NULL", "READS WHERE.CASE", "READS WHERE", "REFERENCES WHERE.SELECT"}},
		{"delimited name in upper case", `select "CUSTOMERS".A, customers.B from CUSTOMERS`, []string{"READS CUSTOMERS.A", "READS CUSTOMERS.B", "READS CUSTOMERS"}},
		{"schema only in the column", "select SALES.ORDERS.A from ORDERS", []string{"READS ORDERS.A", "READS ORDERS"}},
		{"same name in two schemas", "select ORDERS.A, B.ORDERS.C, D from A.ORDERS, B.ORDERS", []string{"READS A/ORDERS|B/ORDERS.A", "READS B/ORDERS.C", "READS A/ORDERS|B/ORDERS.D", "READS A/ORDERS", "READS B/ORDERS"}},
		{"all kinds of joins", "select 1 from A inner join B on A.X = B.X left join C on C.X = 1 left outer join D on D.X = 1 right join E on E.X = 1 full outer join F on F.X = 1 exception join G on G.X = 1 left exception join H on H.X = 1 cross join I, J join K on K.X = 1 where Y = 1",
			[]string{"READS A", "READS B", "REFERENCES A.X", "REFERENCES B.X", "READS C", "REFERENCES C.X", "READS D", "REFERENCES D.X", "READS E", "REFERENCES E.X", "READS F", "REFERENCES F.X", "READS G", "REFERENCES G.X", "READS H", "REFERENCES H.X", "READS I", "READS J", "READS K", "REFERENCES K.X", "REFERENCES A|B|C|D|E|F|G|H|I|J|K.Y"}},
		{"nested joins", "select 1 from A left join (B join C on B.X = C.X) on A.X = B.X", []string{"READS A", "READS B", "READS C", "REFERENCES B.X", "REFERENCES C.X", "REFERENCES A.X", "REFERENCES B.X"}},
		{"conditions after several joins", "select 1 from A join B join C on B.X = C.X on A.X = B.X", []string{"READS A", "READS B", "READS C", "REFERENCES B.X", "REFERENCES C.X", "REFERENCES A.X", "REFERENCES B.X"}},
		{"names that are also keywords", "select LEFT, T.ORDER, YEAR, DATE, STATUS, LIMIT, ROW from T", []string{"READS T.LEFT", "READS T.ORDER", "READS T.YEAR", "READS T.DATE", "READS T.STATUS", "READS T.LIMIT", "READS T.ROW", "READS T"}},
	})
}

func TestExpressions(t *testing.T) {
	// Every expression stands in a select list, once alone and once in others.
	tests := []struct{ expression, columns string }{
		{"A", "A"}, {"-A + +B - -1", "A B"}, {"A * B / C ** 2 || D !! 'x' concat E", "A B C D E"}, {"((A))", "A"},
		{"'A' || X'00' || G'B' || date '2025-01-01' || UX'0041'", ""}, {"'it''s A' || \"b\"", "b"}, {"1.5 + .5 + 2E3", ""},
		{":a + :b.c - :d :e + ?", ""}, {"f(A, g(B), 'C', :d)", "A B"}, {"LIB.F(A)", "A"}, {"f() + A", "A"}, {"now()", ""},
		{"sum(AMOUNT)", "AMOUNT"}, {"DATE(DATE)", "DATE"}, {"left(A, 3) || right(B, 1) || insert(C, 1, 2, D) || replace(E, 'a', 'b')", "A B C D E"},
		{"case when A = 1 then B when C is null then D else E end", "A B C D E"}, {"case A when 1 then 'x' when B then case when C > 1 then 1 end end + D", "A B C D"}, {"case when A = 1 and B = 2 or not C = 3 then null end", "A B C"},
		{"cast(A as decimal(9, 2)) + B", "A B"}, {"cast(A as varchar(10) ccsid 37)", "A"}, {"cast(null as date)", ""}, {"cast(A + B as MYLIB.MONEY)", "A B"}, {"interpret(A as char(4))", "A"}, {"cast(cast(A as int) as char(5) for bit data)", "A"},
		{"current date + 1 day - A days", "A"}, {"current timestamp - 2 months + B microseconds", "B"}, {"current_date || current time || current_timestamp || current timestamp(6) || current_timestamp(3)", ""},
		{"user || session_user || current user || current schema || current server || current client_applname || client applname || current time zone || current function path", ""}, {"CLIENT", "CLIENT"},
		{"current debug mode || current decfloat rounding mode || current implicit xmlparse option || current temporal system_time || current timezone || current_user", ""},
		{"char(ORDER_DATE, ISO) || char(A, usa) || varchar(ISO, eur)", "ORDER_DATE A ISO"}, {"trim(both ' ' from A) || trim(leading from B) || trim(C) || trim(B) || trim(L 'x' from D) || trim(trailing :x from E)", "A B C B D E"}, {"strip(A, both, ' ') || strip(B, L) || strip(L)", "A B L"},
		{"extract(year from A)", "A"}, {"substring(A from 1 for B) || substr(C, 1, 2)", "A B C"}, {"substring(A, 1, 2, codeunits32) || char_length(B, octets) || char_length(C using octets)", "A B C"}, {"position('a' in A)", "A"}, {"overlay(A placing 'b' from B for 1)", "A B"},
		{"row_number() over(partition by A, B order by C desc nulls last, D)", "A B C D"}, {"sum(A) over(order by B rows between unbounded preceding and current row)", "A B"}, {"count(*) over()", ""}, {"rank() over(partition by A)", "A"}, {"sum(A) over(rows 2 preceding)", "A"},
		{"listagg(A, ', ') within group (order by B)", "A B"}, {"array_agg(A order by B desc)", "A B"}, {"lag(A, 1) ignore nulls over(order by B)", "A B"}, {"lag(A) respect nulls over(order by B)", "A B"},
		{"rrn(T) + A", "A"}, {"rid(T)", ""}, {"LIB.RRN(A) || \"RRN\"(B)", "A B"}, {"nextval || T.\"NEXTVAL\"", "NEXTVAL NEXTVAL"}, {"f(current_date, A) || (current_time + B)", "A B"}, {"next value for LIB.SEQ + A", "A"}, {"previous value for SEQ", ""}, {"SEQ.nextval + LIB.SEQ.currval + A", "A"},
		{"coalesce(A, 0, default, true, false)", "A"}, {"MAX(A, B) - (C - (D))", "A B C D"},
	}
	for _, tt := range tests {
		for _, form := range []string{"%s", "f(%s)", "(1 + (%s))", "case when 1 = (%s) then 1 end", "%s as RESULT"} {
			text := "select " + fmt.Sprintf(form, tt.expression) + " from T"
			references, diagnostic := Parse(text, testLocation, []string{"SEND"})
			checkResult(t, text, references, diagnostic)
			var want []string
			for _, column := range strings.Fields(tt.columns) {
				want = append(want, "READS T."+column)
			}
			want = append(want, "READS T")
			if got := describeReferences(references); diagnostic != nil || got != strings.Join(want, "\n") {
				t.Errorf("%s\ngot %+v\n%s\nwant\n%s", text, diagnostic, got, strings.Join(want, "\n"))
			}
		}
	}
}

// queryForms are the statements that contain a query, with the references that
// come before those of the query.
var queryForms = []struct{ start, want string }{
	{"", ""}, {"declare c cursor for ", ""}, {"insert into LOG (X) ", "WRITES LOG\nWRITES LOG.X\n"},
}

// checkQuery checks a query in all statements that can contain it.
func checkQuery(t *testing.T, query, want string) {
	t.Helper()
	for _, form := range queryForms {
		text := form.start + query
		references, diagnostic := Parse(text, testLocation, []string{"SEND"})
		checkResult(t, text, references, diagnostic)
		if got := describeReferences(references); diagnostic != nil || got != form.want+want {
			t.Errorf("%s\ngot %+v\n%s\nwant\n%s", text, diagnostic, got, form.want+want)
		}
	}
}

// A name in quotes is never a keyword.
func TestNamesInQuotes(t *testing.T) {
	for _, name := range strings.Fields("CONNECT LEFT LIMIT MINUS NATURAL OFFSET OPTIMIZE OVERRIDING RIGHT SKIP START TABLESAMPLE USE WAIT") {
		checkQuery(t, fmt.Sprintf(`select "%s".ID from ORDERS "%[1]s"`, name), "READS ORDERS.ID\nREADS ORDERS")
	}
	for _, name := range strings.Fields("ACCTNG APPLNAME PROGRAMID USERID WRKSTNNAME") {
		checkQuery(t, fmt.Sprintf(`select CLIENT "%s" from CUSTOMERS`, name), "READS CUSTOMERS.CLIENT\nREADS CUSTOMERS")
	}

	// All words with a meaning, at all places where a name can stand.
	for _, words := range []map[string]bool{
		reservedWords, wordsAfterTable, clientRegisters, registerWords, constants, literalTypes, durations, stringUnits, trimSides, dateFormats, tableFunctions, setOperations, ignoredStatements, plainStatements,
		wordSet("ALL DISTINCT ASC DESC NULLS FIRST LAST OVER IGNORE RESPECT WITHIN ROWS ROW NEXTVAL PREVVAL NEXT PREVIOUS VALUE COUNT TRIM EXTRACT GROUPING SETS INDICATOR SYSTEM_TIME DELETE UPDATE INSERT SQLCA"),
	} {
		for word := range words {
			checkQuery(t, fmt.Sprintf(`select CLIENT "%s", f("%[1]s"), char(A, "%[1]s"), "%[1]s"."%[1]s" "%[1]s" from "%[1]s"."%[1]s" "%[1]s" join OTHER on "%[1]s"."%[1]s" = B where C = "%[1]s" group by "%[1]s" order by OTHER."%[1]s"`, word),
				strings.NewReplacer("$", word, "@", word+"/"+word+"|OTHER").Replace("READS @.CLIENT\nREADS @.$\nREADS @.A\nREADS @.$\nREADS $/$.$\nREADS $/$\nREADS OTHER\nREFERENCES $/$.$\nREFERENCES @.B\nREFERENCES @.C\nREFERENCES @.$\nREFERENCES @.$\nREFERENCES OTHER.$"))
		}
	}
}

// Units of strings, sides and formats are only keywords as certain arguments
// of certain functions. Everywhere else they are names of columns.
func TestKeywordsAsArguments(t *testing.T) {
	positions := map[string]int{} // of the keyword, for each function and keyword
	add := func(functions string, position int, words string) {
		for _, function := range strings.Fields(functions) {
			for _, word := range strings.Fields(words) {
				positions[function+" "+word] = position
			}
		}
	}
	const units = "CODEUNITS16 CODEUNITS32 OCTETS"
	add("CHAR_LENGTH CHARACTER_LENGTH LENGTH", 2, units)
	add("LEFT RIGHT STRLEFT STRRIGHT POSITION", 3, units)
	add("SUBSTRING LOCATE", 4, units)
	add("LOCATE_IN_STRING INSTR INSERT OVERLAY REGEXP_COUNT REGEXP_LIKE", 5, units)
	add("REGEXP_REPLACE REGEXP_SUBSTR", 7, units)
	add("REGEXP_INSTR", 8, units)
	add("CHAR VARCHAR GRAPHIC VARGRAPHIC NCHAR NVARCHAR", 2, "EUR ISO JIS LOCAL USA")
	add("STRIP", 2, "B BOTH L LEADING T TRAILING")

	functions := map[string]bool{"COALESCE": true, "MAX": true, "CONCAT": true, "SUBSTR": true, "TRIM": true, "LIB.CHAR_LENGTH": true, `"CHAR_LENGTH"`: true, "LIB.CHAR": true}
	for key := range positions {
		functions[strings.Fields(key)[0]] = true
	}
	for function := range functions {
		for _, word := range strings.Fields(units + " EUR ISO JIS LOCAL USA B BOTH L LEADING T TRAILING") {
			for count := 1; count <= 9; count++ {
				for position := 1; position <= count; position++ {
					arguments := strings.Split(strings.Repeat("1 ", count-1)+"1", " ")
					arguments[position-1] = word
					want := "READS ITEMS.PRICE\nREADS ITEMS." + word + "\nREADS ITEMS"
					if positions[function+" "+word] == position {
						want = "READS ITEMS.PRICE\nREADS ITEMS"
					}
					checkQuery(t, fmt.Sprintf("select PRICE, %s(%s) from ITEMS", function, strings.Join(arguments, ", ")), want)
				}
			}
		}
	}

	checkQuery(t, "select coalesce(PRICE, OCTETS), char_length(coalesce(A, OCTETS), OCTETS), coalesce(char_length(B, OCTETS), OCTETS), trim(B concat 'x'), trim(L || 'x') from ITEMS",
		"READS ITEMS.PRICE\nREADS ITEMS.OCTETS\nREADS ITEMS.A\nREADS ITEMS.OCTETS\nREADS ITEMS.B\nREADS ITEMS.OCTETS\nREADS ITEMS.B\nREADS ITEMS.L\nREADS ITEMS")
}

func TestSequences(t *testing.T) {
	for _, words := range []string{"next value for", "nextval for", "previous value for", "prevval for"} {
		for _, sequence := range []string{"SEQ", "LIB.SEQ", "LIB/SEQ", `"lib"."seq"`} {
			use := words + " " + sequence
			checkParse(t, []parseCase{
				{use, "insert into LOGS (ID, VAL) values (" + use + ", :v)", []string{"WRITES LOGS", "WRITES LOGS.ID", "WRITES LOGS.VAL"}},
				{use, "update LOGS set ID = " + use + ", VAL = f(" + use + ") + A where B = 1", []string{"UPDATES LOGS", "UPDATES LOGS.ID", "UPDATES LOGS.VAL", "READS LOGS.A", "REFERENCES LOGS.B"}},
			})
			checkQuery(t, "select "+use+", A from T", "READS T.A\nREADS T")
		}
	}
	checkParse(t, []parseCase{
		{"columns", "select NEXTVAL, PREVVAL + 1, substring(A from NEXTVAL for 2), substring(A from PREVVAL for B) from T order by NEXTVAL for update of C",
			[]string{"READS T.NEXTVAL", "READS T.PREVVAL", "READS T.A", "READS T.NEXTVAL", "READS T.A", "READS T.PREVVAL", "READS T.B", "READS T", "REFERENCES T.NEXTVAL", "REFERENCES T.C"}},
		{"sequences in functions with FOR", "select substring(A from 1 for nextval for S), substring(B, nextval for S, 2), substring(nextval for S from 1 for 2), overlay(C placing 'x' from (prevval for S) for nextval for S) from T",
			[]string{"READS T.A", "READS T.B", "READS T.C", "READS T"}},
		{"columns in functions with FOR", "select overlay(A placing 'x' from 1 + NEXTVAL for PREVVAL), trim('x' from nextval for S) from T", []string{"READS T.A", "READS T.NEXTVAL", "READS T.PREVVAL", "READS T"}},
		{"read only", "select A from T where B = PREVVAL for read only", []string{"READS T.A", "READS T", "REFERENCES T.B", "REFERENCES T.PREVVAL"}},
		{"fetch only", "select A from T order by NEXTVAL for fetch only", []string{"READS T.A", "READS T", "REFERENCES T.NEXTVAL"}},
	})
}

// In SUBSTRING and OVERLAY, FOR also stands before the length. If the length
// has a FOR of its own, a short form means the same as the full one.
func TestSequencesBeforeLength(t *testing.T) {
	forms := []struct{ short, full string }{{"nextval", "next value"}, {"prevval", "previous value"}}
	for _, function := range []string{"substring(A from ", "overlay(A placing 'x' from "} {
		for _, form := range forms {
			for _, sequence := range []string{"SEQ", "LIB.SEQ", "LIB/SEQ", `"MySchema"."S"`} {
				for _, length := range []struct{ text, want string }{{"2", ""}, {"N", "READS T.N\n"}} {
					for _, words := range []string{form.short, form.full} {
						checkQuery(t, "select "+function+words+" for "+sequence+" for "+length.text+") from T", "READS T.A\n"+length.want+"READS T")
					}
				}
			}
		}
	}

	// $ is the short or the full form.
	for _, tt := range []struct{ expression, columns string }{
		{"substring(A from $ for S + B for C)", "A B C"}, {"substring(A from B + $ for S for 2)", "A B"}, {"substring(A from $ for S + $ for LIB.S for 2)", "A"},
		{"substring(A from $ for S + T.PREVVAL for 2)", "A PREVVAL"}, {"substring(A from $ for S + S2.NEXTVAL for B)", "A B"}, {"substring(A from $ for S + NEXTVAL for 2)", "A NEXTVAL"}, {"substring(A from $ for S for $ for S)", "A"}, {"substring(A from $ for S for NEXTVAL)", "A NEXTVAL"},
		{"substring(A from $ for S + f(B) for 2)", "A B"}, {"substring(A from substring(B from $ for S for 1) + $ for S for 2)", "A B"}, {"substring(A from ($ for S) for B)", "A B"}, {"substring(A from f($ for S))", "A"},
		{"substring(A from case when $ for S = 1 then $ for S end for 2)", "A"}, {"substring(A from $ for NEXTVAL for 2)", "A"},
		{"$ for UPDATE", ""}, {"f($ for UPDATE)", ""}, {"$ for READ", ""},
	} {
		want := "READS T"
		columns := strings.Fields(tt.columns)
		slices.Reverse(columns)
		for _, column := range columns {
			want = "READS T." + column + "\n" + want
		}
		for _, form := range forms {
			checkQuery(t, "select "+strings.ReplaceAll(tt.expression, "$", form.short)+" from T", want)
			checkQuery(t, "select "+strings.ReplaceAll(tt.expression, "$", form.full)+" from T", want)
		}
	}

	for _, form := range forms {
		for _, words := range []string{form.short, form.full} {
			checkQuery(t, "select A from T where B = "+words+" for READ and C = 1", "READS T.A\nREADS T\nREFERENCES T.B\nREFERENCES T.C")
			checkQuery(t, "select A from T where B = ("+words+" for UPDATE)", "READS T.A\nREADS T\nREFERENCES T.B")
		}
	}

	// With one FOR only, it is the one of the length.
	for _, tt := range []struct{ expression, want string }{
		{"substring(A from NEXTVAL for B)", "READS T.A\nREADS T.NEXTVAL\nREADS T.B\n"}, {"overlay(A placing 'x' from PREVVAL for T.B)", "READS T.A\nREADS T.PREVVAL\nREADS T.B\n"},
		{"substring(A from NEXTVAL for nextval for S)", "READS T.A\nREADS T.NEXTVAL\n"}, {"substring(A from NEXTVAL for next value for S)", "READS T.A\nREADS T.NEXTVAL\n"}, {"substring(A from PREVVAL for previous value for LIB.FOR)", "READS T.A\nREADS T.PREVVAL\n"},
		{"substring(A from NEXTVAL for substring(B from 1 for 2))", "READS T.A\nREADS T.NEXTVAL\nREADS T.B\n"}, {"substring(substring(A from NEXTVAL for B) from 1 for 2)", "READS T.A\nREADS T.NEXTVAL\nREADS T.B\n"},
	} {
		checkQuery(t, "select "+tt.expression+" from T", tt.want+"READS T")
	}
}

// A unit of time after an operand of + or - belongs to a duration. Otherwise
// it is the name of the result.
func TestUnitsAsNames(t *testing.T) {
	units := strings.Fields("YEAR YEARS MONTH MONTHS DAY DAYS HOUR HOURS MINUTE MINUTES SECOND SECONDS MICROSECOND MICROSECONDS")
	if len(units) != len(durations) {
		t.Errorf("got %d units, want %d", len(units), len(durations))
	}
	for _, unit := range units {
		// The unit is the name of the result, with and without AS.
		for _, tt := range []struct{ expression, columns string }{
			{"A", "A"}, {"5", ""}, {"-A", "A"}, {":v", ""}, {"f(A)", "A"}, {"(A + B)", "A B"}, {"A * B", "A B"}, {"A + B * C", "A B C"}, {"A || B", "A B"}, {"A = B", "A B"}, {"A + B = C", "A B C"}, {"case when A = 1 then B + 1 end", "A B"},
			{"sum(A) over(order by B)", "A B"}, {"(A + 1 DAY)", "A"}, {"current date", ""}, {unit, unit}, {"A + 1 " + unit + " - B * C", "A B C"},
		} {
			want := ""
			for _, column := range strings.Fields(tt.columns) {
				want += "READS T." + column + "\n"
			}
			for _, as := range []string{" ", " as "} {
				checkQuery(t, "select "+tt.expression+as+unit+", Z into :a, :b from T order by "+unit+", T."+unit, want+"READS T.Z\nREADS T\nREFERENCES T."+unit)
				checkQuery(t, "select Z, "+tt.expression+as+unit+" from T order by abs("+unit+")", "READS T.Z\n"+want+"READS T")
			}
		}

		// The unit belongs to a duration, so the name in ORDER BY is a column.
		for _, tt := range []struct{ expression, columns string }{
			{"A + 1 $", "A"}, {"current date - 5 $", ""}, {"A + B $", "A B"}, {"A - -1 $", "A"}, {"A + (B * C) $", "A B C"}, {"A + f(B * C) $", "A B C"}, {"A - f(B - 1 $) $", "A B"}, {"A + case when B = 1 then C * 2 end $", "A B C"}, {"A + sum(B) over(partition by C) $", "A B C"}, {"A + 1 $ - B $", "A B"},
			{"5 $ + A", "A"}, {"A + 1 $ OTHER", "A"}, {"A + 1 $ as OTHER", "A"}, {"A, $", "A " + unit}, {"$ + $ $", unit + " " + unit}, {"f(A) + (B - 1 $)", "A B"},
		} {
			want := ""
			for _, column := range strings.Fields(tt.columns) {
				want += "READS T." + column + "\n"
			}
			checkQuery(t, "select "+strings.ReplaceAll(tt.expression, "$", unit)+" from T where A > B - 1 "+unit+" order by "+unit, want+"READS T\nREFERENCES T.A\nREFERENCES T.B\nREFERENCES T."+unit)
		}

		// Every result has its own name.
		checkQuery(t, "select A + 1, B "+unit+" from T order by "+unit, "READS T.A\nREADS T.B\nREADS T")
		// Both.
		checkQuery(t, "select A + 1 "+unit+" "+unit+" from T order by "+unit, "READS T.A\nREADS T")
	}
}

func TestConditions(t *testing.T) {
	tests := []struct{ condition, columns string }{
		{"A = 1", "A"}, {"not A <> B", "A B"}, {"A = 1 and (B < 2 or C >= 3) and not (D <= 4)", "A B C D"}, {"A in (1, B, :c)", "A B"}, {"A not in ('x')", "A"}, {"A between B and C and D = 1", "A B C D"}, {"A not between 1 and 2", "A"},
		{"A like 'x%' escape '+' or B not like :c", "A B"}, {"A is null and B is not null", "A B"}, {"A is distinct from B or C is not distinct from D", "A B C D"}, {"(A, B) = (1, C)", "A B C"}, {"A is true or B is not unknown", "A B"},
		{"A ¬= 1 and B != 2 and C ^= 3 and D !< 4 and E !> 5 and F ¬< 6 and G ¬> 7", "A B C D E F G"}, {"regexp_like(A, 'b')", "A"}, {"DATE >= current date - 7 days and YEAR = 2025", "DATE YEAR"}, {"A = 'FROM FAKE_TABLE where X = 1'", "A"},
		{"A = 'x +\n  select B from C' and D = 1", "A D"},
	}
	for _, tt := range tests {
		for _, start := range []string{"select 1 from T where ", "select 1 from T group by 1 having ", "delete from T where ", "delete T where ", "update T set ROW = :row where ", "select 1 from S join T on ", "declare c cursor for select 1 from T where "} {
			text := start + tt.condition
			references, diagnostic := Parse(text, testLocation, []string{"SEND"})
			checkResult(t, text, references, diagnostic)
			if diagnostic != nil {
				t.Errorf("%s: %+v", text, diagnostic)
				continue
			}
			var got []string
			for _, r := range references {
				if r.TargetKind == model.TargetColumn && r.Type == model.DependencyReferences {
					got = append(got, r.Name.Text)
				} else if r.TargetKind == model.TargetColumn {
					t.Errorf("%s: got %s", text, describeReference(r.Reference))
				}
			}
			if got := strings.Join(got, " "); got != tt.columns {
				t.Errorf("%s: got %s, want %s", text, got, tt.columns)
			}
		}
	}
}

func TestChanges(t *testing.T) {
	checkParse(t, []parseCase{
		{"update", "update CUSTOMERS set CREDIT_LIMIT = CREDIT_LIMIT + BONUS_LIMIT, STATUS = 'A' where CUSTOMER_ID = :customerId",
			[]string{"UPDATES CUSTOMERS", "UPDATES CUSTOMERS.CREDIT_LIMIT", "READS CUSTOMERS.CREDIT_LIMIT", "READS CUSTOMERS.BONUS_LIMIT", "UPDATES CUSTOMERS.STATUS", "REFERENCES CUSTOMERS.CUSTOMER_ID"}},
		{"update with a short name", "update SALES/ORDERS as O set O.A = default, B = null where O.C = 1", []string{"UPDATES SALES/ORDERS", "UPDATES SALES/ORDERS.A", "UPDATES SALES/ORDERS.B", "REFERENCES SALES/ORDERS.C"}},
		{"update of several columns at once", "update T set (A, B) = (C, 1), D = E", []string{"UPDATES T", "UPDATES T.A", "UPDATES T.B", "READS T.C", "UPDATES T.D", "READS T.E"}},
		{"update of a row", "update T set row = :ds where A = 1", []string{"UPDATES T *", "REFERENCES T.A"}},
		{"update of a column with the name row", "update T set A = 1, T.ROW = 2", []string{"UPDATES T", "UPDATES T.A", "UPDATES T.ROW"}},
		{"update at a cursor", "update T set A = :a where current of c1", []string{"UPDATES T", "UPDATES T.A"}},
		{"update with other clauses", "update T overriding user value set A = 1 where B = 2 order by C offset 2 rows fetch first 3 rows only with nc", []string{"UPDATES T", "UPDATES T.A", "REFERENCES T.B", "REFERENCES T.C"}},
		{"delete", "delete from CUSTOMERS where STATUS = 'C'", []string{"DELETES CUSTOMERS", "REFERENCES CUSTOMERS.STATUS"}},
		{"delete all", "delete from ARCHIVE.AUDIT_LOG", []string{"DELETES ARCHIVE/AUDIT_LOG"}},
		{"delete with a short name", "delete from T X where X.A = 1 with ur", []string{"DELETES T", "REFERENCES T.A"}},
		{"delete at a cursor", "delete from T where current of c1", []string{"DELETES T"}},
		{"insert", "insert into CUSTOMER_LOG (CUSTOMER_ID, ACTION) values (:customerId, 'LIMIT')", []string{"WRITES CUSTOMER_LOG", "WRITES CUSTOMER_LOG.CUSTOMER_ID", "WRITES CUSTOMER_LOG.ACTION"}},
		{"insert without columns", "insert into T values (1, :b, default, current date), (2, null, f(3), GLOBAL)", []string{"WRITES T *"}},
		{"insert of one value", "insert into S.T (A) values 1, :b with nc", []string{"WRITES S/T", "WRITES S/T.A"}},
		{"insert of several rows", "insert into T (A) 10 rows values (:ds)", []string{"WRITES T", "WRITES T.A"}},
		{"insert of a variable number of rows", "insert into T :n rows values (:ds)", []string{"WRITES T *"}},
		{"insert of defaults", "insert into T default values", []string{"WRITES T *"}},
		{"insert with an identity", "insert into T (A, B) overriding system value values (1, 2)", []string{"WRITES T", "WRITES T.A", "WRITES T.B"}},
		{"insert from a query", "insert into CUSTOMER_ARCHIVE select * from CUSTOMERS where STATUS = 'C'", []string{"WRITES CUSTOMER_ARCHIVE *", "READS CUSTOMERS *", "REFERENCES CUSTOMERS.STATUS"}},
		{"insert of columns from a query", "insert into T (A, B) select C, U.D from U join T on T.A = U.A", []string{"WRITES T", "WRITES T.A", "WRITES T.B", "READS U|T.C", "READS U.D", "READS U", "READS T", "REFERENCES T.A", "REFERENCES U.A"}},
	})
}

func TestCursors(t *testing.T) {
	query := []string{"READS T.A", "READS T"}
	var tests []parseCase
	for _, options := range []string{"cursor", "insensitive scroll cursor", "sensitive dynamic scroll cursor", "asensitive no scroll cursor", "dynamic scroll cursor", "cursor with hold", "cursor without hold with return to caller", "cursor with return to client with hold", "cursor with extended indicators"} {
		tests = append(tests, parseCase{options, "declare c1 " + options + " for select A from T", query})
	}
	for _, end := range []string{"for read only", "for fetch only", "for update", "optimize for 10 rows", "optimize for all rows", "optimize for :n rows", "with ur", "with cs keep locks", "with rs use and keep exclusive locks", "for read only with rr use and keep exclusive locks",
		"skip locked data", "use currently committed", "wait for outcome", "fetch first 5 rows only", "fetch first row only", "fetch next :n rows only", "fetch first 5 rows with ties", "offset 5 rows fetch next 5 rows only", "limit 5", "limit 5 offset :n", "offset :n + 1 rows"} {
		tests = append(tests, parseCase{end, "declare c1 cursor for select A from T " + end, query}, parseCase{end + " after a short name", "select A from T X " + end, query})
	}
	checkParse(t, append(tests, []parseCase{
		{"columns to update", "declare c1 cursor for select A from T for update of B, C", []string{"READS T.A", "READS T", "REFERENCES T.B", "REFERENCES T.C"}},
		{"order and update", "declare c1 cursor for select A from T where B = 1 order by C for update of A with cs", []string{"READS T.A", "READS T", "REFERENCES T.B", "REFERENCES T.C", "REFERENCES T.A"}},
		{"prepared statement", "declare c1 cursor for s1", nil},
		{"prepared statement with hold", "declare c1 cursor with hold for s1", nil},
	}...))
}

func TestIgnoredStatements(t *testing.T) {
	var tests []parseCase
	for _, text := range []string{"open c1", "open c1 using :a, :b.c", "open c1 using descriptor :sqlda", "fetch next from c1 into :a, :b :c", "fetch c1 into :a", "fetch relative -1 from c1 for 10 rows into :ds", "close c1", "commit", "commit work hold", "rollback", "rollback to savepoint s1",
		"execute s1", "execute s1 using :a", "connect to :db user :u using :p", "disconnect all", "set :total = :a + f(1)", "set option commit = *none, datfmt = *iso", "set transaction isolation level ur", "set schema MYLIB", "set current schema = 'A'", "values current date into :d", "values(f(:a)) into :b",
		"begin declare section", "end declare section", "whenever sqlerror goto :a", "whenever not found continue", "get diagnostics :n = row_count", "signal sqlstate '75000' set message_text = 'from X'", "savepoint s1 on rollback retain cursors", "release savepoint s1", "describe s1 into :sqlda",
		"allocate descriptor 'A'", "deallocate descriptor 'A'", "associate locators (:a) with procedure P", "free locator :a", "hold locator :a", "declare s1, s2 statement", "declare s1 statement", "declare :a variable ccsid 37", "include sqlca", "INCLUDE SQLDA"} {
		tests = append(tests, parseCase{text, text, nil})
	}
	checkParse(t, tests)
}

func TestInclude(t *testing.T) {
	checkParse(t, []parseCase{
		{"member", "include MYCOPY", []string{"INCLUDES MYCOPY src/orders/MYCOPY.*"}},
		{"lower case", "Include custTypes", []string{"INCLUDES CUSTTYPES src/orders/CUSTTYPES.*"}},
	})
	location := testLocation
	location.File = "ORDER.sqlrpgle"
	references, _ := Parse("include A", location, []string{})
	if got := describeReferences(references); got != "INCLUDES A A.*" {
		t.Errorf("got %s", got)
	}
}

func TestDiagnostics(t *testing.T) {
	tests := []struct {
		code    model.DiagnosticCode
		message string
		texts   []string
	}{
		{model.DiagnosticDynamicSQL, dynamicStatement, []string{"prepare s1 from :text", "execute immediate :text", "execute immediate 'delete from CUSTOMERS'", "PREPARE s1 into :sqlda from 'select A from B'"}},
		{model.DiagnosticUnsupportedSQL, unsupportedStatement, []string{"merge into A using B on A.X = B.X when matched then update set Y = 1", "call PROC(:a)", "create table A (B int)", "alter table A add column B int", "drop table A", "truncate table A", "grant select on A to B", "lock table A in share mode",
			"label on table A is 'B'", "refresh table A", "rename table A to B", "declare global temporary table A (B int)", "declare P procedure (:a in char(1))", "describe table :t into :d", "begin atomic delete from A; end", "sellect A from B", "begin"}},
		{model.DiagnosticUnsupportedSQL, unsupportedQuery, []string{"with X as (select A from B) select A from X", "select A from B union select C from D", "select A from B union all select C from D order by 1", "select A from B except select C from D", "select A from B intersect all select C from D", "(select A from B)", "((select A from B) union select C from D)",
			"select A from B where C = (select max(C) from D)", "select A from B where C in (select D from E)", "select A from B where exists (select 1 from E)", "select A from B where not exists((select 1 from E))", "select A from B where C > all (select D from E)", "select A from B where C = any(select D from E)", "select A, (select 1 from C) from B", "select A from B where f((values 1)) = 1",
			"select A from (select B from C) X", "select A from B join (select C from D) X on X.C = B.C", "select A from B, lateral (select C from D) X", "select A from table(select B from C) X", "insert into A (select B from C)", "insert into A (B) (select B from C)", "insert into A with X as (select 1 from B) select * from X", "insert into A values ((select max(B) from C), 1)",
			"update A set B = (select C from D)", "update A set (B, C) = (select D, E from F) where G = 1", "delete from A where B in (select C from D)", "declare c cursor for with X as (select 1 from B) select * from X", "declare c cursor for (select A from B)", "declare c cursor for select A from B union select C from D",
			"set :a = (select max(B) from C)", "values (select max(B) from C) into :a", "select A from B where C = 1 minus select D from E", "select A from B start with C = 1 connect by prior D = E", "select A from B connect by prior D = E"}},
		{model.DiagnosticUnsupportedSQL, unsupportedTable, []string{"select A from table(f(1)) X", "select A from f(1)", "select A from final table (insert into B values (1))", "select A from B as X (C, D)", "select A from DB.LIB.B", "select A from B join C using (D)", "select A from B for system_time as of :t", "select A from xmltable('$d' passing A) X",
			"select A from B tablesample system (10)", "select A from unnest(:a) X", "delete from DB.LIB.B", "select A from B natural join C"}},
		{model.DiagnosticUnsupportedSQL, unsupportedExpression, []string{"select json_object(key 'a' value B) from C", "select xmlelement(name \"a\", B) from C", "select f(A => 1) from B", "select A from B where C is json", "select listagg(A, ',' on overflow truncate) from B", "select DB.LIB.B.C from B", "update B set DB.LIB.B.C = 1"}},
		{model.DiagnosticUnsupportedSQL, unsupportedInclude, []string{"include 'copy/a.rpgleinc'", "include LIB/FILE(MEMBER)", "include FILE(MEMBER)", "include *LIBL/FILE(A)", `include "a b"`}},
		{model.DiagnosticUnsupportedSQL, unknownQualifier, []string{"select X.A from B", "select B.A from B X", "select LIB.B.A from OTHER.B", "select X.* from B", "update A set B.C = 1", "delete from A where B.C = 1", "select A from B join C on X.D = 1", "select A from B X where B.C = 1", "insert into A (X.B) values (1)"}},
		{model.DiagnosticSyntaxError, damagedStatement, []string{"", ";", "select", "select A", "select from B", "select A, from B", "select , A from B", "select A into from B", "select A into :a, from B", "select A into a from B", "select A into : from B", "select A into :a. from B", "select A from", "select A from ,", "select A from where B = 1", "select A from B,", "select A from B where",
			"select A from B where C =", "select A from B where = 1", "select A from B where C = 1 D", "select A from B where C = 1 and", "select A from B where C in", "select A from B where C not 1", "select A from B where (C = 1", "select A from B where C = 1)", "select f(A from B", "select f(A,) from B", "select f(,A) from B", "select () from B", "select A) from B",
			"select A B C from D", "select A from B C D", "select A as from B", "select A from B as", "select A from B as where C = 1", "select A from B group A", "select A from B group by", "select A from B group by A,", "select A from B having", "select A from B order A", "select A from B order by", "select A from B order by A desc asc", "select A from B order by A nulls", "select A.B. from A", "select A. from A",
			"select A from B.", "select A from B/", "select A from :b", "select A from 'B'", "select A from 1", "select A from B join", "select A from B join C", "select A from B join C on", "select A from B on A = 1", "select A from B left C on A = 1", "select A from B cross join C on A = 1", "select A from (B", "select A from B)", "select A from (B join C) on A = 1", "select A from B inner", "select case A end from B", "select case when A then end from B",
			"select case when A = 1 then 2 from B", "select case when A = 1 else 2 end from B", "select case A then 1 end from B", "select case when A = 1 when 2 end from B", "select case when A = 1 then 2 else 3 else 4 end from B", "select case when A = 1 then 2, 3 end from B", "select (case when A = 1 then 2) from B", "select A then B from C", "select cast(A) from B", "select cast(A as) from B", "select cast(A as int from B", "select cast(A as =) from B", "select f(A as B) from C", "select current A from B", "select current from B", "select current timestamp(A) from B", "select current timestamp 6) from B",
			"select char_length(A using B) from C", "select char_length(A using \"OCTETS\") from C", "select nextval for from C", "select substring(A from nextval for S", "select ) + substring(A from nextval for S for 2) from C", "select nextval for 1 from C", "select prevval for LIB. from C", "select sum(*) over from B", "select sum(A) over B from C", "select sum(A) over(order B) from C", "select sum(A) over(A) from C", "select sum(A) over(asc) from C", "select sum(A) over(partition A) from C", "select sum(A) over(order by B rows from C", "select sum(A) within B from C", "select * A from B", "select A * from B", "select f(* A) from B", "select f(1 *) from B", "select * + 1 from B", "select rrn() from B", "select rrn(1) from B", "select rrn(A, B) from B", "select extract(A) from B", "select next value SEQ from B", "select next value for from B",
			"select A from B fetch first 1", "select A from B fetch 1 rows only", "select A from B fetch first 1 rows", "select A from B for", "select A from B for update of", "select A from B for update of 1", "select A from B offset rows", "select A from B limit", "select A from B with", "select A from B with X", "select A from B optimize for", "select A from B optimize 1 rows", "select A from B skip locked", "select A from B where current of c1",
			"select A from B; select C from D", "select A from B;;", "select 'A from B", "select A from B where C = 'x", "select A /* from B", "select A [1] from B", "commit \x01", "open c1 [", "set :a = 'b", "select A from B where C is", "select A from B where C is not", "select A from B where C is distinct B", "select A from B where C and", "select A 'x' from B", "select 1 2 from B", "select A from B where A = 1 'x'", "select :a :b :c from B", "select A from B where A like",
			"update", "update A", "update A set", "update A set B", "update A set B =", "update A set B = 1,", "update A set B = 1 C = 2", "update A set = 1", "update A set (B = 1", "update A set (B, C) 1", "update A set () = (1)", "update A set 1 = 2", "update set A = 1", "update A set B = 1 where current of", "update A set B = 1 where current c1", "update A where B = 1", "update A set B > 1",
			"delete", "delete from", "delete from where A = 1", "delete from A set B = 1", "delete from A, B", "delete from A where", "insert", "insert into", "insert A values (1)", "insert into A", "insert into A (B)", "insert into A () values (1)", "insert into A (B, ) values (1)", "insert into A (1) values (1)", "insert into A values", "insert into A values (1", "insert into A values (1),", "insert into A (B) set C = 1", "insert into A default", "insert into A 5 values (1)", "insert into A 5 rows (1)", "insert into A values (1) where B = 1", "insert into A X values (1)", "insert into A overriding values (1)", "insert into A overriding value values (1)", "select A from B fetch first 1 only", "select A from B optimize for 1", "select A into :1 from B", "select A into :b.'c' from B",
			"declare", "declare c1", "declare c1 cursor", "declare c1 cursor for", "declare c1 cursor for s1 s2", "declare c1 cursor for 1", "declare c1 cursor for update A set B = 1", "declare c1 cursor hold", "declare c1 cursor select A from B", "include", "include A B", "include 1", "close c1 x = f(1)", "close c1 callProc(1)", "open c1 x += 1", "commit (", "fetch c1 into :a = 1", "execute s1 (1)", "rollback 'x'", "5", "= 1", "'a'", ")"}},
	}
	for _, tt := range tests {
		for _, text := range tt.texts {
			for _, text := range []string{"exec sql " + text, text} {
				references, diagnostic := Parse(text, testLocation, []string{"SEND"})
				checkResult(t, text, references, diagnostic)
				if diagnostic == nil {
					t.Errorf("%s: got no diagnostic, want %s, but\n%s", text, tt.code, describeReferences(references))
				} else if diagnostic.Code != tt.code || diagnostic.Message != tt.message {
					t.Errorf("%s: got %s %q, want %s %q", text, diagnostic.Code, diagnostic.Message, tt.code, tt.message)
				}
			}
		}
	}
}

// A statement of the lexer always ends where the tokens say that it does.
func TestStatementsOfTheLexer(t *testing.T) {
	for _, sql := range []string{"select ';' from \"a;b\" -- c;\n// d;\n/* e; /* f; */ */ where G = 'h +\n // it's;\n i;' ", "commit "} {
		source := lexer.Tokenize("**FREE\nexec sql " + sql + "; x = 1;")
		tokens := tokenize(source.Tokens[1].Lexeme)
		if last := tokens[len(tokens)-2]; last.text != ";" || last.offset != len(source.Tokens[1].Lexeme)-1 {
			t.Errorf("%s: got %s", sql, describeTokens(tokens))
		}
	}
}
