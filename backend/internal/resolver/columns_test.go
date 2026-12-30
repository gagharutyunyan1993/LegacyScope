package resolver

import (
	"maps"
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

// ISSUE-044: a statement only adds what those before it in the same line do not
// have. The order must be that of the first occurrence.
func TestStatementsInOneLine(t *testing.T) {
	const others = "\nexec sql delete from S.T;"
	checkDatabase(t, []databaseCase{
		{"common name", a("exec sql select A into :a from T, U; exec sql select A into :a from T, V;" + others),
			lines("2 READS column:S.T.A AMBIGUOUS\n2 READS column:T.A AMBIGUOUS\n2 READS column:U.A AMBIGUOUS\n2 READS table:S.T AMBIGUOUS\n2 READS table:T AMBIGUOUS\n2 READS table:U EXACT\n" +
				"2 READS column:V.A AMBIGUOUS\n2 READS table:V EXACT\n3 DELETES table:S.T EXACT\n2 AMBIGUOUS_REFERENCE\n2 AMBIGUOUS_REFERENCE\n2 AMBIGUOUS_REFERENCE")},
		{"new table comes first", a("exec sql select A into :a from T, U; exec sql select A into :a from B, T;" + others),
			lines("2 READS column:S.T.A AMBIGUOUS\n2 READS column:T.A AMBIGUOUS\n2 READS column:U.A AMBIGUOUS\n2 READS table:S.T AMBIGUOUS\n2 READS table:T AMBIGUOUS\n2 READS table:U EXACT\n" +
				"2 READS column:B.A AMBIGUOUS\n2 READS table:B EXACT\n3 DELETES table:S.T EXACT\n2 AMBIGUOUS_REFERENCE\n2 AMBIGUOUS_REFERENCE\n2 AMBIGUOUS_REFERENCE")},
		{"exact before", a("exec sql select A into :a from S.T; exec sql select A into :a from T, U;"),
			lines("2 READS column:S.T.A EXACT\n2 READS table:S.T EXACT\n2 READS column:T.A AMBIGUOUS\n2 READS column:U.A AMBIGUOUS\n2 READS table:T AMBIGUOUS\n2 READS table:U EXACT\n2 AMBIGUOUS_REFERENCE\n2 AMBIGUOUS_REFERENCE")},
		{"exact after", a("exec sql select A into :a from T, U; exec sql select A into :a from S.T;"),
			lines("2 READS column:S.T.A EXACT\n2 READS column:T.A AMBIGUOUS\n2 READS column:U.A AMBIGUOUS\n2 READS table:S.T EXACT\n2 READS table:T AMBIGUOUS\n2 READS table:U EXACT\n2 AMBIGUOUS_REFERENCE\n2 AMBIGUOUS_REFERENCE")},
		{"other column and use", a("exec sql select A into :a from T, U; exec sql select B into :b from T, U where A = 1;"),
			lines("2 READS column:T.A AMBIGUOUS\n2 READS column:U.A AMBIGUOUS\n2 READS table:T EXACT\n2 READS table:U EXACT\n2 READS column:T.B AMBIGUOUS\n2 READS column:U.B AMBIGUOUS\n" +
				"2 REFERENCES column:T.A AMBIGUOUS\n2 REFERENCES column:U.A AMBIGUOUS\n2 AMBIGUOUS_REFERENCE\n2 AMBIGUOUS_REFERENCE")},
		{"all columns", a("exec sql select A into :a from T, U; exec sql select * into :r from T, U;" + others),
			lines("2 READS column:S.T.A AMBIGUOUS\n2 READS column:T.A AMBIGUOUS\n2 READS column:U.A AMBIGUOUS\n2 READS table:S.T AMBIGUOUS *\n2 READS table:T AMBIGUOUS *\n2 READS table:U EXACT *\n3 DELETES table:S.T EXACT\n2 AMBIGUOUS_REFERENCE\n2 AMBIGUOUS_REFERENCE")},
		{"procedures", a("dcl-proc p; exec sql select A into :a from T, U; end-proc; dcl-proc q; exec sql select A into :a from T, V; end-proc;" + others),
			strings.Join([]string{"A.rpgle:2 procedure:A.P READS column:S.T.A AMBIGUOUS", "A.rpgle:2 procedure:A.P READS column:T.A AMBIGUOUS", "A.rpgle:2 procedure:A.P READS column:U.A AMBIGUOUS",
				"A.rpgle:2 procedure:A.P READS table:S.T AMBIGUOUS", "A.rpgle:2 procedure:A.P READS table:T AMBIGUOUS", "A.rpgle:2 procedure:A.P READS table:U EXACT",
				"A.rpgle:2 procedure:A.Q READS column:S.T.A AMBIGUOUS", "A.rpgle:2 procedure:A.Q READS column:T.A AMBIGUOUS", "A.rpgle:2 procedure:A.Q READS column:V.A AMBIGUOUS",
				"A.rpgle:2 procedure:A.Q READS table:S.T AMBIGUOUS", "A.rpgle:2 procedure:A.Q READS table:T AMBIGUOUS", "A.rpgle:2 procedure:A.Q READS table:V EXACT",
				"A.rpgle:3 program:A DELETES table:S.T EXACT", "A.rpgle:2 AMBIGUOUS_REFERENCE", "A.rpgle:2 AMBIGUOUS_REFERENCE", "A.rpgle:2 AMBIGUOUS_REFERENCE"}, "\n")},
	})
}

// Lists with the same tables share one result, but only if nothing else differs.
func TestAliases(t *testing.T) {
	checkDatabase(t, []databaseCase{
		{"one table", a("exec sql select A.X, B.X, C.X into :r from T A, T B, T C;"), lines("2 READS column:T.X EXACT\n2 READS table:T EXACT")},
		{"names of columns", a("exec sql select A.X, B.\"x\", C.Y into :r from T A, T B, T C;"), lines("2 READS column:T.X EXACT\n2 READS column:T.x EXACT\n2 READS column:T.Y EXACT\n2 READS table:T EXACT")},
		{"case and schema", a("exec sql select A.X, B.X, C.X into :r from S.T A, \"s\".T B, S.\"t\" C;"),
			lines("2 READS column:S.T.X EXACT\n2 READS column:s.T.X EXACT\n2 READS column:S.t.X EXACT\n2 READS table:S.T EXACT\n2 READS table:s.T EXACT\n2 READS table:S.t EXACT")},
		{"names with dots", a("exec sql select A.X, B.X into :r from \"A.B\".C A, A.\"B.C\" B;"), lines("2 READS column:A%2EB.C.X EXACT\n2 READS column:A.B%2EC.X EXACT\n2 READS table:A%2EB.C EXACT\n2 READS table:A.B%2EC EXACT")},
		{"with and without a schema", a("exec sql select A.X, B.X into :r from S.T A, T B;"),
			lines("2 READS column:S.T.X EXACT\n2 READS column:T.X AMBIGUOUS\n2 READS table:S.T EXACT\n2 READS table:T AMBIGUOUS\n2 AMBIGUOUS_REFERENCE\n2 AMBIGUOUS_REFERENCE")},
		{"places and types", a("exec sql select A.X into :r from T A, T B where B.X = 1;\nexec sql select B.X into :r from T A, T B;"),
			lines("2 READS column:T.X EXACT\n2 READS table:T EXACT\n2 REFERENCES column:T.X EXACT\n3 READS column:T.X EXACT\n3 READS table:T EXACT")},
		{"other order of tables", a("exec sql select X into :r from T, U;\nexec sql select X into :r from U, T, U;"),
			lines("2 READS column:T.X AMBIGUOUS\n2 READS column:U.X AMBIGUOUS\n2 READS table:T EXACT\n2 READS table:U EXACT\n3 READS column:T.X AMBIGUOUS\n3 READS column:U.X AMBIGUOUS\n3 READS table:U EXACT\n3 READS table:T EXACT\n2 AMBIGUOUS_REFERENCE\n3 AMBIGUOUS_REFERENCE")},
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

// The first tables come from several names, and one of them counts only once.
func TestMessageOfManySchemas(t *testing.T) {
	for tables, want := range map[string]string{
		"T, U":           `Column "X" can belong to 6 tables: A.T, B.T, C.T and 3 others. All of them are taken as used.`,
		"T, C.T":         `Column "X" can belong to 5 tables: A.T, B.T, C.T and 2 others. All of them are taken as used.`,
		"T, A.U":         `Column "X" can belong to 6 tables: A.T, A.U, B.T and 3 others. All of them are taken as used.`,
		"A.T, D.T, Z.Z":  `Column "X" can belong to 3 tables: A.T, D.T and Z.Z. All of them are taken as used.`,
		"T, B.T, A.T, C": `Column "X" can belong to 6 tables: A.T, B.T, C and 3 others. All of them are taken as used.`,
	} {
		var got []string
		for _, d := range database(t, a("exec sql select X into :x from "+tables+";\nexec sql delete from D.T;\nexec sql delete from B.T;\nexec sql delete from A.T;\nexec sql delete from C.T;")...).Diagnostics {
			if strings.HasPrefix(d.Message, "Column") {
				got = append(got, d.Message)
			}
		}
		if !slices.Equal(got, []string{want}) {
			t.Errorf("%s: got %q, want %q", tables, got, want)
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

// Different lists of the same tables have one value, and no others do.
func TestOwners(t *testing.T) {
	index, columns := newTableIndex(), newColumnIndex()
	ownersOf := func(names ...model.NameExpression) *owners {
		var named []*table
		for i := range names {
			named = append(named, index.add(&names[i]))
		}
		return columns.ownersOf(named)
	}
	T, U, V := literal("", "T"), literal("", "U"), literal("", "V")
	different := []*owners{
		ownersOf(T), ownersOf(U), ownersOf(T, U), ownersOf(T, V), ownersOf(U, V), ownersOf(T, U, V),
		ownersOf(literal("", "t")), ownersOf(literal("S", "T")), ownersOf(literal("s", "T")), ownersOf(literal("", "S.T")),
		ownersOf(literal("A.B", "C")), ownersOf(literal("A", "B.C")), ownersOf(literal("", "T,U")), ownersOf(T, literal("S", "T")),
	}
	for i, o := range different {
		if slices.Index(different, o) != i {
			t.Errorf("%d and %d are the same", slices.Index(different, o), i)
		}
	}
	for i, o := range []*owners{ownersOf(T, T), ownersOf(U), ownersOf(U, T), ownersOf(V, T), ownersOf(V, U, V), ownersOf(U, V, T, U)} {
		if o != different[i] {
			t.Errorf("%d: the same tables have another value", i)
		}
	}
}

func TestManyAliases(t *testing.T) {
	for _, n := range []int{1, 2, 30, 1000} {
		files, entities := builtEntities(t, manyAliases(n))
		result := ResolveDatabase(files, entities)
		got := map[string]int{"tables": len(result.Tables), "columns": len(result.Columns), "dependencies": len(result.Dependencies)}
		for _, d := range result.Dependencies {
			got[string(d.Type)+" "+string(d.Resolution)]++
		}
		for _, d := range result.Diagnostics {
			got[string(d.Code)]++
		}
		want := map[string]int{"tables": n + 1, "columns": n + 1, "dependencies": 3*n + 2, "READS AMBIGUOUS": 2 * (n + 1), "DELETES EXACT": n, "AMBIGUOUS_REFERENCE": 2}
		if !maps.Equal(got, want) {
			t.Errorf("%d aliases: got %v, want %v", n, got, want)
		}
	}
}
