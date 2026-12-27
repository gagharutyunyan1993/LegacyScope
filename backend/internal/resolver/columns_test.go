package resolver

import (
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// lines adds the common part to lines such as "2 READS table:T EXACT".
func lines(short string) string {
	result := strings.Split(short, "\n")
	for i, line := range result {
		number, rest, _ := strings.Cut(line, " ")
		if strings.Contains(rest, " ") {
			rest = "program:A " + rest
		}
		result[i] = "A.rpgle:" + number + " " + rest
	}
	return strings.Join(result, "\n")
}

func TestColumns(t *testing.T) {
	checkDatabase(t, []databaseCase{
		{"one table", a("exec sql select NAME into :n from CUSTOMERS;"), lines("2 READS column:CUSTOMERS.NAME EXACT\n2 READS table:CUSTOMERS EXACT")},
		{"update", a("exec sql update SALES.CUSTOMERS set CREDIT_LIMIT = :newLimit where CUSTOMER_ID = :customerId;"),
			lines("2 UPDATES table:SALES.CUSTOMERS EXACT\n2 UPDATES column:SALES.CUSTOMERS.CREDIT_LIMIT EXACT\n2 REFERENCES column:SALES.CUSTOMERS.CUSTOMER_ID EXACT")},
		{"insert", a("exec sql insert into LOG (A, B) select C, B from T;"), lines("2 WRITES table:LOG EXACT\n2 WRITES column:LOG.A EXACT\n2 WRITES column:LOG.B EXACT\n2 READS column:T.C EXACT\n2 READS column:T.B EXACT\n2 READS table:T EXACT")},
		{"delete", a("exec sql delete from T where A = 1;"), lines("2 DELETES table:T EXACT\n2 REFERENCES column:T.A EXACT")},
		{"join", a("exec sql select STATUS into :s from CUSTOMERS C join INVOICES I on C.CUSTOMER_ID = I.CUSTOMER_ID;"),
			lines("2 READS column:CUSTOMERS.STATUS AMBIGUOUS\n2 READS column:INVOICES.STATUS AMBIGUOUS\n2 READS table:CUSTOMERS EXACT\n2 READS table:INVOICES EXACT\n2 REFERENCES column:CUSTOMERS.CUSTOMER_ID EXACT\n2 REFERENCES column:INVOICES.CUSTOMER_ID EXACT\n2 AMBIGUOUS_REFERENCE")},
		{"self-join", a("exec sql select A.X, Y into :x, :y from T A join T B on A.X = B.X;"), lines("2 READS column:T.X EXACT\n2 READS column:T.Y EXACT\n2 READS table:T EXACT\n2 REFERENCES column:T.X EXACT")},
		{"several types", a("exec sql update T set A = A + B, B = 1 where A = B;"), lines("2 UPDATES table:T EXACT\n2 UPDATES column:T.A EXACT\n2 READS column:T.A EXACT\n2 READS column:T.B EXACT\n2 UPDATES column:T.B EXACT\n2 REFERENCES column:T.A EXACT\n2 REFERENCES column:T.B EXACT")},
		{"repeated", a("exec sql select A, A, T.A into :a, :b, :c from T where A = 1 and A = 2;\nexec sql select A into :a from T;"),
			lines("2 READS column:T.A EXACT\n2 READS table:T EXACT\n2 REFERENCES column:T.A EXACT\n3 READS column:T.A EXACT\n3 READS table:T EXACT")},
		{"all columns", a("exec sql select * into :r from T;\nexec sql select T.*, A into :r, :a from T;"), lines("2 READS table:T EXACT *\n3 READS column:T.A EXACT\n3 READS table:T EXACT *")},
		{"special names", a("exec sql select \"a.b\", \"Größe\", 表 into :x, :y, :z from \"S.T\";"), lines("2 READS column:S%2ET.a%2Eb EXACT\n2 READS column:S%2ET.Größe EXACT\n2 READS column:S%2ET.表 EXACT\n2 READS table:S%2ET EXACT")},
		{"procedure and copybook", append(a("dcl-proc p;\nexec sql delete from T where A = 1;\nend-proc;"), source("c.rpgleinc", "exec sql delete from T where A = 1;")),
			"A.rpgle:3 procedure:A.P DELETES table:T EXACT\nA.rpgle:3 procedure:A.P REFERENCES column:T.A EXACT\nc.rpgleinc:2 file:c.rpgleinc DELETES table:T EXACT\nc.rpgleinc:2 file:c.rpgleinc REFERENCES column:T.A EXACT"},
		{"unused code", a("dcl-proc p;\nend-proc;\ndcl-proc p;\nexec sql delete from T where A = 1;\nend-proc;"), ""},

		// Another statement that names the column with one of the tables proves nothing.
		{"known from another statement", a("exec sql select A.X into :x from A;\nexec sql select X into :x from A join B on 1 = 1;"),
			lines("2 READS column:A.X EXACT\n2 READS table:A EXACT\n3 READS column:A.X AMBIGUOUS\n3 READS column:B.X AMBIGUOUS\n3 READS table:A EXACT\n3 READS table:B EXACT\n3 AMBIGUOUS_REFERENCE")},
	})
}

func TestAmbiguousColumns(t *testing.T) {
	const others = "\nexec sql delete from S.T;"
	checkDatabase(t, []databaseCase{
		{"schema", a("exec sql delete from T where A = 1;" + others), lines("2 DELETES table:S.T AMBIGUOUS\n2 DELETES table:T AMBIGUOUS\n2 REFERENCES column:S.T.A AMBIGUOUS\n2 REFERENCES column:T.A AMBIGUOUS\n3 DELETES table:S.T EXACT\n2 AMBIGUOUS_REFERENCE\n2 AMBIGUOUS_REFERENCE")},
		{"schema and table", a("exec sql select A into :a from T join U on 1 = 1;" + others),
			lines("2 READS column:S.T.A AMBIGUOUS\n2 READS column:T.A AMBIGUOUS\n2 READS column:U.A AMBIGUOUS\n2 READS table:S.T AMBIGUOUS\n2 READS table:T AMBIGUOUS\n2 READS table:U EXACT\n3 DELETES table:S.T EXACT\n2 AMBIGUOUS_REFERENCE\n2 AMBIGUOUS_REFERENCE")},
		{"overlapping candidates", a("exec sql select A, Y.A into :a, :b from T X join S.T Y on 1 = 1;"),
			lines("2 READS column:S.T.A EXACT\n2 READS column:T.A AMBIGUOUS\n2 READS table:S.T EXACT\n2 READS table:T AMBIGUOUS\n2 AMBIGUOUS_REFERENCE\n2 AMBIGUOUS_REFERENCE")},
		{"with a schema", a("exec sql delete from S.T where A = 1;\nexec sql delete from T;"), lines("2 DELETES table:S.T EXACT\n2 REFERENCES column:S.T.A EXACT\n3 DELETES table:S.T AMBIGUOUS\n3 DELETES table:T AMBIGUOUS\n3 AMBIGUOUS_REFERENCE")},

		// One diagnostic for each column, however often the statement uses it.
		{"one problem", a("exec sql select X, X into :x, :y from A join B on X = 1 where X = 2 order by X;"),
			lines("2 READS column:A.X AMBIGUOUS\n2 READS column:B.X AMBIGUOUS\n2 READS table:A EXACT\n2 READS table:B EXACT\n2 REFERENCES column:A.X AMBIGUOUS\n2 REFERENCES column:B.X AMBIGUOUS\n2 AMBIGUOUS_REFERENCE")},
		{"two problems", a("exec sql select X, Y into :x, :y from A join B on 1 = 1;"),
			lines("2 READS column:A.X AMBIGUOUS\n2 READS column:B.X AMBIGUOUS\n2 READS column:A.Y AMBIGUOUS\n2 READS column:B.Y AMBIGUOUS\n2 READS table:A EXACT\n2 READS table:B EXACT\n2 AMBIGUOUS_REFERENCE\n2 AMBIGUOUS_REFERENCE")},
		{"the same column of two tables", a("exec sql select 1 into :x from T join U on T.X = U.X;" + others + "\nexec sql delete from S.U;"),
			lines("2 READS table:S.T AMBIGUOUS\n2 READS table:T AMBIGUOUS\n2 READS table:S.U AMBIGUOUS\n2 READS table:U AMBIGUOUS\n2 REFERENCES column:S.T.X AMBIGUOUS\n2 REFERENCES column:T.X AMBIGUOUS\n2 REFERENCES column:S.U.X AMBIGUOUS\n2 REFERENCES column:U.X AMBIGUOUS\n3 DELETES table:S.T EXACT\n4 DELETES table:S.U EXACT" + strings.Repeat("\n2 AMBIGUOUS_REFERENCE", 4))},
		{"exact and ambiguous", a("exec sql select A.X, X into :x, :y from A join B on 1 = 1;\nexec sql select X, A.X into :x, :y from A join B on 1 = 1;"),
			lines("2 READS column:A.X EXACT\n2 READS column:B.X AMBIGUOUS\n2 READS table:A EXACT\n2 READS table:B EXACT\n3 READS column:A.X EXACT\n3 READS column:B.X AMBIGUOUS\n3 READS table:A EXACT\n3 READS table:B EXACT\n2 AMBIGUOUS_REFERENCE\n3 AMBIGUOUS_REFERENCE")},
	})
}

func TestMessagesOfColumns(t *testing.T) {
	from := func(tables string) string {
		return "exec sql select \"x\" into :x from " + strings.ReplaceAll(tables, " ", " cross join ") + ";"
	}
	for text, want := range map[string]string{
		from("A S.B"):         `Column "x" can belong to 2 tables: A and S.B. All of them are taken as used.`,
		from("C B A"):         `Column "x" can belong to 3 tables: A, B and C. All of them are taken as used.`,
		from("D C B A"):       `Column "x" can belong to 4 tables: A, B, C and 1 other. All of them are taken as used.`,
		from("D \"e\" C B A"): `Column "x" can belong to 5 tables: A, B, C and 2 others. All of them are taken as used.`,
	} {
		var got []string
		for _, d := range database(t, a(text)...).Diagnostics {
			got = append(got, d.Message)
		}
		if !slices.Equal(got, []string{want}) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// Lists of candidates can be parts of the same array.
func TestSharedCandidates(t *testing.T) {
	f := newFile("A.rpgle")
	tables := []model.NameExpression{literal("", "T"), literal("", "U"), literal("S", "U"), literal("", "V")}
	for _, r := range []struct {
		name     string
		from, to int
	}{{"A", 0, 3}, {"B", 0, 1}, {"C", 0, 3}, {"D", 1, 2}, {"A", 0, 2}} {
		f.refer(model.Reference{Type: model.DependencyReads, TargetKind: model.TargetColumn, Name: literal("", r.name), CandidateTables: tables[r.from:r.to]})
	}
	got := describeDatabase(database(t, f.Source))
	want := lines(`1 READS column:S.U.A AMBIGUOUS
1 READS column:T.A AMBIGUOUS
1 READS column:U.A AMBIGUOUS
2 READS column:T.B EXACT
3 READS column:S.U.C AMBIGUOUS
3 READS column:T.C AMBIGUOUS
3 READS column:U.C AMBIGUOUS
4 READS column:S.U.D AMBIGUOUS
4 READS column:U.D AMBIGUOUS
5 READS column:S.U.A AMBIGUOUS
5 READS column:T.A AMBIGUOUS
5 READS column:U.A AMBIGUOUS
1 AMBIGUOUS_REFERENCE
3 AMBIGUOUS_REFERENCE
4 AMBIGUOUS_REFERENCE
5 AMBIGUOUS_REFERENCE`)
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
