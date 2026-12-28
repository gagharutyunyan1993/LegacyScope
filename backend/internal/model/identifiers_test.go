package model

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestIdentifiers(t *testing.T) {
	var (
		order    = ProgramUnit("ORDER")
		orderAt  = ProgramUnitAt("ORDER", "liba/order.rpgle")
		copybook = CopybookUnit("copybooks/tax.rpgleinc")
	)
	tests := []struct{ got, want string }{
		// Examples from the document and the task.
		{FileID("copybooks/invoice.rpgleinc"), "file:copybooks/invoice.rpgleinc"},
		{FileID("src/ORDER.rpgle"), "file:src/ORDER.rpgle"},
		{ProgramID("ORDER"), "program:ORDER"},
		{ProgramIDAt("ORDER", "liba/order.rpgle"), "program:ORDER@liba/order.rpgle"},
		{order.Procedure("NOTIFYCUSTOMER").ID(), "procedure:ORDER.NOTIFYCUSTOMER"},
		{orderAt.Procedure("CALC").ID(), "procedure:ORDER@liba/order.rpgle:CALC"},
		{copybook.Procedure("CALC").ID(), "procedure:@copybooks/tax.rpgleinc:CALC"},
		{ExternalProcedureID("sendInvoiceMail"), "procedure:sendInvoiceMail"},
		{order.Variable("CUSTOMERID").ID(), "variable:ORDER.CUSTOMERID"},
		{order.Procedure("CALC").Variable("TOTAL").ID(), "variable:ORDER.CALC.TOTAL"},
		{order.Procedure("NOTIFYCUSTOMER").Variable("NAME").ID(), "variable:ORDER.NOTIFYCUSTOMER.NAME"},
		{TableID(nil, "CUSTOMERS"), "table:CUSTOMERS"},
		{TableID(new("SALES"), "ORDERS"), "table:SALES.ORDERS"},
		{ColumnID(nil, "CUSTOMERS", "CUSTOMER_ID"), "column:CUSTOMERS.CUSTOMER_ID"},
		{ColumnID(new("SALES"), "ORDERS", "ORDER_ID"), "column:SALES.ORDERS.ORDER_ID"},
		{DependencyID(1), "dep:1"},
		{DiagnosticID(1), "diag:1"},
		{DependencyID(1234567), "dep:1234567"},

		// Units are the owners of what they contain.
		{order.ID(), "program:ORDER"},
		{orderAt.ID(), "program:ORDER@liba/order.rpgle"},
		{copybook.ID(), "file:copybooks/tax.rpgleinc"},

		// Variables and nested data structures in every kind of owner.
		{copybook.Variable("RATE").ID(), "variable:@copybooks/tax.rpgleinc:RATE"},
		{copybook.Procedure("CALC").Variable("X").ID(), "variable:@copybooks/tax.rpgleinc:CALC.X"},
		{orderAt.Variable("X").ID(), "variable:ORDER@liba/order.rpgle:X"},
		{orderAt.Procedure("CALC").Variable("X").ID(), "variable:ORDER@liba/order.rpgle:CALC.X"},
		{order.Variable("ITEM").Variable("PRICE").Variable("AMOUNT").ID(), "variable:ORDER.ITEM.PRICE.AMOUNT"},
		{order.Procedure("CALC").Variable("ITEM").Variable("PRICE").ID(), "variable:ORDER.CALC.ITEM.PRICE"},

		// The case of names is never changed.
		{ProgramID("Order"), "program:Order"},
		{order.Procedure("calcTax").ID(), "procedure:ORDER.calcTax"},
		{TableID(new("Sales"), "Order Lines"), "table:Sales.Order Lines"},

		// Every part of an identifier is escaped.
		{ProgramID("TEST@HOME"), "program:TEST%40HOME"},
		{ProgramIDAt("A.B", "a@b/c:d.rpgle"), "program:A%2EB@a%40b/c%3Ad.rpgle"},
		{ProgramUnit("A.B").Procedure("C.D").Variable("E.F").ID(), "variable:A%2EB.C%2ED.E%2EF"},
		{CopybookUnit("a:b%.rpgleinc").Variable("X").ID(), "variable:@a%3Ab%25.rpgleinc:X"},
		{ExternalProcedureID("lib.send:mail"), "procedure:lib%2Esend%3Amail"},
		{ColumnID(new("A.B"), "C.D", "E.F"), "column:A%2EB.C%2ED.E%2EF"},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}

func TestIdentifiersInDocument(t *testing.T) {
	got := []string{
		FileID("copybooks/invoice.rpgleinc"),
		ProgramID("ORDER"),
		ProgramIDAt("ORDER", "liba/order.rpgle"),
		ProgramUnit("ORDER").Procedure("NOTIFYCUSTOMER").ID(),
		ExternalProcedureID("sendInvoiceMail"),
		ProgramUnit("ORDER").Procedure("NOTIFYCUSTOMER").Variable("NAME").ID(),
		TableID(nil, "CUSTOMERS"),
		ColumnID(nil, "CUSTOMERS", "CUSTOMER_ID"),
		DependencyID(1),
		DiagnosticID(1),
	}
	rows := docTable(t, "### Identifiers\n")
	if len(rows) != len(got) {
		t.Fatalf("the document has %d examples, want %d", len(rows), len(got))
	}
	for i, row := range rows {
		if want := strings.Trim(row[2], "`"); got[i] != want {
			t.Errorf("%s: got %q, want %q", row[0], got[i], want)
		}
	}
}

func TestEscaping(t *testing.T) {
	tests := []struct{ in, name, path string }{
		{"SALES.ORDERS", "SALES%2EORDERS", "SALES.ORDERS"},
		{"TEST@HOME", "TEST%40HOME", "TEST%40HOME"},
		{"A:B", "A%3AB", "A%3AB"},
		{"100%", "100%25", "100%25"},
		{"A%2EB", "A%252EB", "A%252EB"},
		{"", "", ""},
		{"a b/c\\d#$_-\"'", "a b/c\\d#$_-\"'", "a b/c\\d#$_-\"'"},
		{"\x00\x01\t\n\x1f\x7f", "%00%01%09%0A%1F%7F", "%00%01%09%0A%1F%7F"},
		{" ~", " ~", " ~"}, // the neighbors of the control characters
		{"Größe.Ñ/заказ/注文/😀", "Größe%2EÑ/заказ/注文/😀", "Größe.Ñ/заказ/注文/😀"},
		{"\u0080\u009f\u2028", "\u0080\u009f\u2028", "\u0080\u009f\u2028"}, // only ASCII control characters are escaped
	}
	for _, tt := range tests {
		if got := TableID(nil, tt.in); got != "table:"+tt.name {
			t.Errorf("name %q: got %q, want %q", tt.in, got, "table:"+tt.name)
		}
		if got := FileID(tt.in); got != "file:"+tt.path {
			t.Errorf("path %q: got %q, want %q", tt.in, got, "file:"+tt.path)
		}
	}
}

// The five pairs of the table "Entities that could collide".
func TestCollisionPairs(t *testing.T) {
	pairs := [][2]string{
		{TableID(new("SALES"), "ORDERS"), TableID(nil, "SALES.ORDERS")},
		{ColumnID(new("SALES"), "ORDERS", "ID"), ColumnID(nil, "SALES", "ORDERS.ID")},
		{ProgramUnit("ORDER").Procedure("RPGLE").Variable("X").ID(), CopybookUnit("ORDER.RPGLE").Variable("X").ID()},
		{TableID(nil, "A.B"), TableID(nil, "A%2EB")},
		{ProgramIDAt("ORDER", "liba/order.rpgle"), ProgramIDAt("ORDER", "libb/order.rpgle")},
	}
	var documented []string
	for _, row := range docTable(t, "| Entities that could collide |") {
		if len(row) == 2 && row[1] != "" {
			documented = append(documented, strings.Trim(row[1], "`"))
		}
	}
	if len(documented) != 2*len(pairs) {
		t.Fatalf("the document has %d identifiers, want %d", len(documented), 2*len(pairs))
	}
	for i, pair := range pairs {
		if pair[0] == pair[1] {
			t.Errorf("collision: %q", pair[0])
		}
		if want := [2]string(documented[2*i : 2*i+2]); pair != want {
			t.Errorf("got %q, want %q", pair, want)
		}
	}
}

func TestIdentifiersAreRepeatable(t *testing.T) {
	build := func() string {
		return ProgramUnitAt("ORDER", "liba/order.rpgle").Procedure("CALC").Variable("X.Y").ID()
	}
	first := build()
	for range 100 {
		if got := build(); got != first {
			t.Fatalf("got %q after %q", got, first)
		}
	}
	// Using a unit must not change it.
	unit := ProgramUnit("ORDER")
	unit.Procedure("A").Variable("B")
	if got := unit.Procedure("C").ID(); got != "procedure:ORDER.C" {
		t.Errorf("got %q after the unit was used", got)
	}
}

// FuzzEscaping checks that escaping can be undone and leaves no separators.
func FuzzEscaping(f *testing.F) {
	for _, seed := range []string{"", "ORDER", "A.B", "A%2EB", "a@b:c", "100%", "\x00\x7f", "Größe", "\xff"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, s string) {
		for prefix, tt := range map[string]struct{ id, separators string }{
			"table:": {TableID(nil, s), ".:@"},
			"file:":  {FileID(s), ":@"},
		} {
			key, ok := strings.CutPrefix(tt.id, prefix)
			if !ok {
				t.Fatalf("%q has no prefix %q", tt.id, prefix)
			}
			if strings.ContainsAny(key, tt.separators) {
				t.Errorf("%q contains a separator", key)
			}
			if got, err := url.PathUnescape(key); err != nil || got != s {
				t.Errorf("%q is read back as %q, %v, want %q", key, got, err, s)
			}
		}
	})
}

// FuzzIdentifiersDoNotCollide builds every kind of identifier from the same
// strings and checks that different entities never share one.
func FuzzIdentifiersDoNotCollide(f *testing.F) {
	f.Add("SALES", "ORDERS", "SALES.ORDERS")
	f.Add("ORDER", "RPGLE", "ORDER.RPGLE")
	f.Add("A.B", "A%2EB", "A")
	f.Add("A", "A@B", "B:A")
	f.Add("", ".", ":")
	f.Add("@", "@A:B", "%")
	f.Fuzz(func(t *testing.T, a, b, c string) {
		seen := map[string]string{}
		add := func(id, kind string, parts ...string) {
			entity := fmt.Sprintf("%s %q", kind, parts)
			if other, ok := seen[id]; ok && other != entity {
				t.Errorf("%q identifies both %s and %s", id, other, entity)
			}
			seen[id] = entity
		}
		addUnit := func(u Unit, kind string, parts ...string) {
			for _, x := range []string{a, b, c} {
				add(u.Procedure(x).ID(), kind+" procedure", append(parts[:len(parts):len(parts)], x)...)
				add(u.Variable(x).ID(), kind+" member", append(parts[:len(parts):len(parts)], x)...)
				for _, y := range []string{a, b, c} {
					// A procedure and a data structure of one unit cannot have the
					// same name, so their members are the same entity here.
					inProcedure, inStructure := u.Procedure(x).Variable(y).ID(), u.Variable(x).Variable(y).ID()
					add(inProcedure, kind+" member", append(parts[:len(parts):len(parts)], x, y)...)
					add(inStructure, kind+" member", append(parts[:len(parts):len(parts)], x, y)...)
				}
			}
		}
		for _, x := range []string{a, b, c} {
			add(FileID(x), "file", x)
			add(ProgramID(x), "program", x)
			add(ExternalProcedureID(x), "external procedure", x)
			add(TableID(nil, x), "table", x)
			addUnit(ProgramUnit(x), "program", x)
			addUnit(CopybookUnit(x), "copybook", x)
			for _, y := range []string{a, b, c} {
				add(ProgramIDAt(x, y), "program at", x, y)
				add(TableID(&x, y), "table in schema", x, y)
				add(ColumnID(nil, x, y), "column", x, y)
				if x == "" {
					// Members of a program without a name look like those of a
					// copybook with the same path, so they are the same entity here.
					// The scanner skips files such as ".rpgle", so real programs
					// always have a name.
					addUnit(ProgramUnitAt(x, y), "copybook", y)
				} else {
					addUnit(ProgramUnitAt(x, y), "program at", x, y)
				}
				for _, z := range []string{a, b, c} {
					add(ColumnID(&x, y, z), "column in schema", x, y, z)
				}
			}
		}
	})
}

func TestTableOfColumn(t *testing.T) {
	for id, want := range map[string]string{
		"column:CUSTOMERS.NAME": "table:CUSTOMERS", "column:SALES.CUSTOMERS.NAME": "table:SALES.CUSTOMERS", "column:SALES%2EORDERS.NET%2ETOTAL": "table:SALES%2EORDERS",
		"column:customers.Name": "table:customers", "column:A B.Ж": "table:A B", "column:%25%3A%40.%0A": "table:%25%3A%40", "column:A/B.C+D": "table:A/B",

		"": "", "column:": "", "column:NAME": "", "column:.": "", "column:.NAME": "", "column:CUSTOMERS.": "", "column:A..B": "", "column:.A.B": "", "column:A.B.": "", "column:A.B.C.D": "",
		"table:CUSTOMERS": "", "CUSTOMERS.NAME": "", "COLUMN:CUSTOMERS.NAME": "", " column:A.B": "", "column:column:A.B": "",
		"column:A%2eB.C": "", "column:A%.C": "", "column:A%2.C": "", "column:A%ZZ.C": "", "column:%41.C": "", "column:A.%42": "", "column:A.B:C": "", "column:A@B.C": "", "column:A\n.C": "", "column:A.C\x7f": "",

		// A report cannot contain other text than UTF-8, and U+FFFD is a character like any other.
		"column:\uFFFD.\uFFFD": "table:\uFFFD", "column:A.\xff": "", "column:\xfe.C": "", "column:A.\xc3": "", "column:A.\xed\xa0\x80": "", "column:A.%FF": "", "column:A.\u2028": "table:A",
	} {
		if got, ok := TableOfColumn(id); got != want || ok != (want != "") {
			t.Errorf("%q: got %q, %t, want %q", id, got, ok, want)
		}
	}
}

func TestTableOfColumnWithSingleBytes(t *testing.T) {
	for b := 0x80; b <= 0xFF; b++ {
		if table, ok := TableOfColumn("column:CUSTOMERS." + string([]byte{byte(b)})); ok || table != "" {
			t.Errorf("%#x: got %q", b, table)
		}
	}
}

// TestSharedColumns reads a table that the tests of the frontend read, too, so
// both decide in the same way what the identifier of a column is.
func TestSharedColumns(t *testing.T) {
	text, err := os.ReadFile("testdata/columns.json")
	if err != nil {
		t.Fatal(err)
	}
	var tables map[string]*string
	if err := json.Unmarshal(text, &tables); err != nil || len(tables) < 70 {
		t.Fatalf("got %d columns, %v", len(tables), err)
	}
	for id, want := range tables {
		if got, ok := TableOfColumn(id); ok != (want != nil) || ok && got != *want {
			t.Errorf("%q: got %q, %t", id, got, ok)
		}
	}
}

// FuzzTableOfColumn checks that exactly the results of ColumnID for valid
// UTF-8 are accepted, and that JSON can represent them without a loss.
func FuzzTableOfColumn(f *testing.F) {
	f.Add("S", "T", "C", "column:S.T.C")
	f.Add("a.b", "%2E", ":@\x00", "column:a%2Eb.%252E.%2f")
	f.Add("\xff", "\uFFFD", "\u2028", "column:T.\xc3")
	f.Fuzz(func(t *testing.T, schema, table, name, id string) {
		if schema != "" && table != "" && name != "" {
			for _, s := range []*string{nil, &schema} {
				column, want := ColumnID(s, table, name), ""
				if utf8.ValidString(column) {
					want = TableID(s, table)
				}
				if got, ok := TableOfColumn(column); got != want || ok != (want != "") {
					t.Fatalf("got %q, %t, want %q", got, ok, want)
				}
			}
		}
		if got, ok := TableOfColumn(id); ok && (!strings.HasPrefix(id, "column:"+strings.TrimPrefix(got, "table:")+".") || !strings.HasPrefix(got, "table:")) {
			t.Fatalf("%q: got %q", id, got)
		} else if ok {
			var decoded string
			if err := json.Unmarshal([]byte(toJSON(t, id)), &decoded); err != nil || decoded != id {
				t.Fatalf("%q becomes %q in JSON", id, decoded)
			}
		}
	})
}

func TestCompareDependencyIDs(t *testing.T) {
	sorted := []string{"dep:1", "dep:2", "dep:9", "dep:10", "dep:11", "dep:100", "dep:18446744073709551615", "dep:18446744073709551616", "dep:99999999999999999999999"}
	for i, a := range sorted {
		for j, b := range sorted {
			if got := CompareDependencyIDs(a, b); got != cmp.Compare(i, j) {
				t.Errorf("%s and %s: got %d", a, b, got)
			}
		}
	}
}
