package sql

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"legacyscope/internal/measure"
	"legacyscope/internal/model"
)

const smallQuery = `exec sql
  select NAME into :customerName
    from CUSTOMERS
    where CUSTOMER_ID = :customerId;`

func benchmarkParse(b *testing.B, code model.DiagnosticCode, texts ...string) {
	b.ReportAllocs()
	size, found := 0, 0
	for _, text := range texts {
		size += len(text)
	}
	b.SetBytes(int64(size))
	for b.Loop() {
		found = 0
		for _, text := range texts {
			references, diagnostic := Parse(text, testLocation, nil)
			found += len(references)
			if (diagnostic == nil) != (code == "") || diagnostic != nil && diagnostic.Code != code {
				b.Fatalf("got %+v", diagnostic)
			}
		}
	}
	b.ReportMetric(float64(found), "references")
}

// statements returns 1 MB of statements.
func statements(text string) []string {
	texts := make([]string, 1<<20/len(text))
	for i := range texts {
		texts[i] = text
	}
	return texts
}

func BenchmarkSQLSmall(b *testing.B) {
	benchmarkParse(b, "", smallQuery)
}

func BenchmarkSQLLarge(b *testing.B) {
	benchmarkParse(b, "", statements(`exec sql
  declare orderCursor cursor for
    select O.ORDER_ID, C.NAME, O.TOTAL * (1 + O.TAX_RATE) as TOTAL -- with tax
      from SALES.ORDERS O
      join SALES.CLIENTS C on C.CLIENT_ID = O.CLIENT_ID
      where O.REGION = :regionCode and O.STATUS in ('A', 'B')
      order by O.ORDER_DATE;`)...)
}

// manyJoins returns a query with the given number of joins. Every table can
// own the columns without a qualifier.
func manyJoins(count int) string {
	var text strings.Builder
	text.WriteString("select A, B, C from T")
	for i := range count {
		fmt.Fprintf(&text, " join T%d X%d on X%d.ID = T.ID and D = 1", i, i, i)
	}
	return text.String()
}

func BenchmarkSQLManyJoins(b *testing.B) {
	benchmarkParse(b, "", manyJoins(10000))
}

func BenchmarkSQLManyColumns(b *testing.B) {
	benchmarkParse(b, "", "select "+strings.Repeat("CUSTOMER_NAME, ", 1<<20/15)+"A from T, U")
}

// BenchmarkSQLNestedExpressions has parentheses, functions and CASE inside
// each other.
func BenchmarkSQLNestedExpressions(b *testing.B) {
	const start, end = "f((case when A = ", " then 1 end))"
	depth := 1 << 20 / len(start+end)
	benchmarkParse(b, "", "select "+strings.Repeat(start, depth)+"1"+strings.Repeat(end, depth)+" from T")
}

// quotedTokens are short tokens in quotes that can fill one long line.
var quotedTokens = []struct{ name, text string }{{"Literals", "'x',"}, {"Names", `"X",`}}

// BenchmarkSQLManyQuotedTokens reads only the tokens, without references. The
// speed must not depend on the size.
func BenchmarkSQLManyQuotedTokens(b *testing.B) {
	for _, quoted := range quotedTokens {
		for size := 64; size <= 1024; size *= 2 {
			text := "select " + strings.Repeat(quoted.text, size<<10/len(quoted.text)) + " Z from T"
			b.Run(fmt.Sprintf("%s/%dKB", quoted.name, size), func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(text)))
				for b.Loop() {
					tokenize(text)
				}
			})
		}
	}
}

func BenchmarkSQLDamaged(b *testing.B) {
	texts := statements(strings.TrimSuffix(smallQuery, ";") + " and (CUSTOMER_ID > 5;")
	benchmarkParse(b, model.DiagnosticSyntaxError, texts...)
}

// TestTimeOfRepetitions finds inputs whose time grows faster than their size.
func TestTimeOfRepetitions(t *testing.T) {
	const factor = 8
	small, large := repetitions(50<<10), repetitions(factor*50<<10)
	for name, text := range large {
		// Other work of the computer can make a run longer, so only the shortest
		// one counts.
		before, after := time.Hour, time.Hour
		grows := true
		for run := 0; run < 5 && grows; run++ {
			before = min(before, timeOfParse(small[name]))
			after = min(after, timeOfParse(text))
			// Quadratic growth means 64 times as long. Short times are not exact.
			grows = after > 100*time.Millisecond && after > 3*factor*before
		}
		t.Logf("%-25s %8d bytes %s", name, len(text), after)
		if grows {
			t.Errorf("%s: %s for %d bytes, but %s for %d bytes", name, before, len(small[name]), after, len(text))
		}
	}
}

func timeOfParse(text string) time.Duration {
	start := time.Now()
	Parse(text, testLocation, nil)
	return time.Since(start)
}

// repetitions returns texts of about the given size in which something is
// repeated.
func repetitions(size int) map[string]string {
	fill := func(part string) string { return strings.Repeat(part, size/len(part)) }
	nested := func(start, end string) string {
		count := size / len(start+end)
		return strings.Repeat(start, count) + "1" + strings.Repeat(end, count)
	}
	return map[string]string{
		"name": "select " + fill("A") + " from T", "delimited name": `select "` + fill(`A""`) + `" from T`, "literal": "select '" + fill("''") + "' from T", "continued literal": "select '" + fill("a+\n//\n") + "' from T",
		"comments": "select A " + fill("/**/") + " from T", "nested comments": "select " + fill("/*") + fill("*/") + " A from T", "open comment": "select " + fill("/*"), "open comments": "select A " + fill("/**/ /* "), "line comments": "select A " + fill("--\n") + " from T",
		"qualifiers": "select " + fill("A.") + "B from T", "columns": "select " + fill("A,") + "B from T", "qualified columns": "select " + fill("T.A,") + "B from T", "stars": "select " + fill("*,") + "B from " + fill("T,") + "T", "columns and tables": "select " + fill("A,") + "B from " + fill("T,") + "T", "tables": "select A from " + fill("T,") + "T",
		"different tables": "select ORDERS.A from " + manyTables(size/20), "joins": manyJoins(size / 40), "open joins": "select A from T " + fill("join T ") + fill("on A=1 "), "parentheses": "select " + fill("(") + "A" + fill(")") + " from T", "open parentheses": "select " + fill("("), "open table parentheses": "select A from " + fill("("), "case": "select " + fill("case when "), "functions": "select " + fill("f(") + "A" + fill(")") + " from T",
		"signs": "select " + fill("-") + " A from T", "names of results": "select " + fill("A B,") + "C from T order by " + fill("B,") + "C", "sort keys": "select A as B from T order by " + fill("A,B,") + "C", "values": "insert into T values " + fill("(1,2),") + "(1,2)", "assignments": "update T set " + fill("A=B,") + "C=D", "variables": "select A into " + fill(":a.b:c,") + ":d from T",
		"window": "select sum(A) over(order by A rows " + fill("1 ") + ") from T", "types": "select cast(A as " + fill("(") + fill(")") + ") from T", "ignored": "set " + fill("A,"), "words": fill("A "), "clauses": "select A from T " + fill("for read only "), "host variable": "select A into :" + fill("a.") + "b from T",
		"short literals": "select " + fill("'x',") + "Z from T", "short delimited names": "select " + fill(`"X",`) + "Z from T", "literals and names": "select " + fill(`'x' "X",`) + "Z from T", "literals of two lines": "select " + fill("'a+\nb',") + "Z from T", "lines with literals": "select " + fill("'x',\n") + "Z from T",
		"sequences before a length": "select substring(A from " + fill("nextval for S + ") + "1 for 2) from T", "sequences without a length": "select substring(A from " + fill("nextval for S + ") + "1) from T", "nested sequences": "select " + nested("substring(A from nextval for S + ", " for 2)") + " from T", "nested sequences without a length": "select " + nested("substring(A from 1 + nextval for S + ", ")") + " from T",
		"units as names": "select " + fill("A year,") + "Z from T order by " + fill("year,") + "Z", "nested durations": "select " + nested("A + (", ") days") + " from T",
		"comments between literals": "select " + fill("/**/'x',") + "Z from T", "numbers": "select " + fill("1.5e3,") + "Z from T", "units": "select " + fill("char_length(A, octets),") + "Z from T", "arguments": "select f(" + fill("A, ") + "A) from T", "sequences": "select " + fill("nextval for S,") + "Z from T", "registers": "select " + fill("client userid,") + "Z from T",
	}
}

func manyTables(count int) string {
	var tables []string
	for i := range count {
		tables = append(tables, fmt.Sprintf("S%d.ORDERS", i))
	}
	return strings.Join(tables, ", ")
}

func TestMemoryOfRepetitions(t *testing.T) {
	const factor = 8
	small, large := repetitions(4<<10), repetitions(factor*4<<10)
	for name, text := range large {
		measure.MemoryGrowth(t, name, factor, func() { Parse(small[name], testLocation, nil) }, func() { Parse(text, testLocation, nil) })
	}
}
