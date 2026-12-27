package rpgle

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"legacyscope/internal/lexer"
)

const samplesDir = "../../../../samples/rpgle"

// readSamples returns the text of all RPGLE samples that are valid UTF-8.
func readSamples(t testing.TB) map[string]string {
	t.Helper()
	samples := map[string]string{}
	root := os.DirFS(samplesDir)
	err := fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch strings.ToLower(path.Ext(name)) {
		case ".rpgle", ".sqlrpgle", ".rpgleinc":
		default:
			return nil
		}
		content, err := fs.ReadFile(root, name)
		if err == nil && utf8.Valid(content) {
			samples[name] = string(content)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return samples
}

func TestSamples(t *testing.T) {
	want := map[string]string{
		"04-copybooks/QRPGLEREF/TAXPR.rpgle":                   "UNSUPPORTED_SYNTAX@12-13",
		"04-copybooks/QRPGLESRC/PAYROLL.rpgle":                 "UNSUPPORTED_SYNTAX@4-5 UNSUPPORTED_SYNTAX@8-9",
		"04-copybooks/QRPGLESRC/PAYUTIL.rpgle":                 "UNSUPPORTED_SYNTAX@3-5",
		"08-circular-dependencies/copybooks/address.rpgleinc":  "CONDITIONAL_COMPILATION@2-2",
		"08-circular-dependencies/copybooks/customer.rpgleinc": "CONDITIONAL_COMPILATION@2-2",
		"09-unsupported-syntax/INVCHECK.sqlrpgle":              "SYNTAX_ERROR@16-16 SYNTAX_ERROR@21-21",
		"09-unsupported-syntax/PAYROLL.rpgle":                  "UNSUPPORTED_SYNTAX@2-4",
	}
	comment := regexp.MustCompile(`(?m)^ *//.*$`)
	literal := regexp.MustCompile(`'[^']*'`)
	directive := regexp.MustCompile(`(?m)^(\*\*|/)`)
	samples := readSamples(t)
	if len(samples) != 44 {
		t.Errorf("got %d samples, want 44", len(samples))
	}
	for name, text := range samples {
		source := lexer.Tokenize(text)
		statements, diagnostics := split("a.rpgle", source)
		checkInvariants(t, text, source, statements, diagnostics)
		var got []string
		for _, d := range diagnostics {
			got = append(got, fmt.Sprintf("%s@%d-%d", d.Code, d.Location.StartLine, d.Location.EndLine))
		}
		if got := strings.Join(got, " "); got != want[name] {
			t.Errorf("%s: got %q, want %q", name, got, want[name])
		}
		// The samples have no missing semicolons, so without comments and
		// literals every semicolon ends a statement.
		if source.Format == lexer.FormatFree {
			code := literal.ReplaceAllString(comment.ReplaceAllString(text, ""), "")
			if want := strings.Count(code, ";") + len(directive.FindAllString(code, -1)); len(statements) != want {
				t.Errorf("%s: got %d statements, want %d", name, len(statements), want)
			}
		}
	}
}

func TestSampleStatements(t *testing.T) {
	samples := readSamples(t)
	tests := []struct {
		name       string
		start, end int
		want       []string
	}{
		{"01-basic/INVENTORY.rpgle", 1, 2, []string{"DIRECTIVE@1-1 **FREE", "RPG@2-2 ctl-opt dftactgrp ( *no ) actgrp ( *new ) ;"}},
		{"01-basic/INVENTORY.rpgle", 9, 10, []string{"RPG@9-9 dcl-c FIELD_SEPARATOR ';' ;", "RPG@10-10 dcl-c HELP_URL 'https://example.com/help' ;"}},
		{"01-basic/INVENTORY.rpgle", 21, 22, []string{"RPG@21-22 dcl-s reportLine varchar ( 120 ) ;"}},
		{"04-copybooks/QRPGLEREF/TAXPR.rpgle", 1, 4, []string{"DIRECTIVE@2-2 /COPY QRPGLEREF,ROUNDPR", "RPG@4-4 dcl-c STANDARD_RATE 0.2 ;"}},
		{"04-copybooks/QRPGLEREF/TAXPR.rpgle", 9, 13, []string{"RPG@9-9 end-pr ;",
			"FIXED@12-13 DformatRate       PR                  EXTPGM('FMTRATE') D  rate                          5P 3 CONST"}},
		{"05-embedded-sql/SALESRPT.sqlrpgle", 14, 24, []string{"SQL@16-23 exec sql\n  declare orderCursor cursor for\n    select O.ORDER_ID, C.NAME, O.TOTAL\n      from SALES.ORDERS O\n" +
			"      join SALES.CLIENTS C\n        on C.CLIENT_ID = O.CLIENT_ID\n      where O.REGION = :regionCode\n      order by O.ORDER_DATE;"}},
		{"08-circular-dependencies/copybooks/address.rpgleinc", 1, 6, []string{"DIRECTIVE@1-1 **FREE", "DIRECTIVE@2-2 /if defined(ADDRESS_TYPES)", "DIRECTIVE@3-3 /eof",
			"DIRECTIVE@4-4 /endif", "DIRECTIVE@5-5 /define ADDRESS_TYPES", "DIRECTIVE@6-6 /copy copybooks/customer.rpgleinc"}},
		{"09-unsupported-syntax/INVCHECK.sqlrpgle", 13, 21, []string{"RPG@13-13 dcl-s invoiceId int ( 10 ) inz ( 1 ) ;", "INVALID@16-16 dcl-s invoiceTotal packed ( 9 : 2 ;",
			"RPG@18-18 dcl-s isPaid ind inz ( *off ) ;", "INVALID@21-21 invoiceId = ( invoiceId + 1 ;"}},
		{"09-unsupported-syntax/INVCHECK.sqlrpgle", 35, 45, []string{"SQL@37-40 exec sql\n  update INVOICES\n    set STATUS = 'C'\n    where INVOICE_ID = :invoiceId;",
			"RPG@42-42 printInvoice ( invoiceId ) ;", "RPG@44-44 *inlr = *on ;", "RPG@45-45 return ;"}},
		{"11-order-demo/ORDER.sqlrpgle", 4, 4, []string{"DIRECTIVE@4-4 /copy copybooks/invoice.rpgleinc"}},
		{"11-order-demo/ORDER.sqlrpgle", 14, 19, []string{"SQL@15-18 exec sql\n  select NAME into :customerName\n    from CUSTOMERS\n    where CUSTOMER_ID = :customerId;"}},
		{"11-order-demo/ORDER.sqlrpgle", 27, 29, []string{"RPG@28-28 printInvoice ( name ) ;", "RPG@29-29 end-proc ;"}},
	}
	for _, tt := range tests {
		statements, _ := split("a.rpgle", lexer.Tokenize(samples[tt.name]))
		var got []string
		for _, s := range statements {
			if s.Location.EndLine >= tt.start && s.Location.StartLine <= tt.end {
				got = append(got, describe(s))
			}
		}
		if want := strings.Join(tt.want, "\n"); strings.Join(got, "\n") != want {
			t.Errorf("%s:%d-%d\ngot\n%s\nwant\n%s", tt.name, tt.start, tt.end, strings.Join(got, "\n"), want)
		}
	}
}

func BenchmarkStatementSplitterSmall(b *testing.B) {
	benchmark(b, readSamples(b)["11-order-demo/ORDER.sqlrpgle"])
}

func BenchmarkStatementSplitterLarge(b *testing.B) {
	const procedure = `
// Prices one order line.
dcl-proc priceLine export;
  dcl-pi *n packed(11:2);
    itemCode char(10) const;
    quantity int(10) const;
  end-pi;

  dcl-s unitPrice packed(9:2) inz(0);
  dcl-s message varchar(50) inz('Customer''s order; no price');

  exec sql
    select PRICE into :unitPrice
      from PRICES
      where ITEM_CODE = :itemCode;
  if unitPrice <= 0 or not isValid(itemCode);
    dsply message; // Nothing to calculate.
    return 0;
  endif;
  return %dech(unitPrice * quantity * (1 + TAX_RATE) : 11 : 2);
end-proc;
`
	benchmark(b, freeLine+strings.Repeat(procedure, 1<<20/len(procedure)))
}

func BenchmarkStatementSplitterDamaged(b *testing.B) {
	const damage = `
dcl-s amount packed(9:2;
dcl-s missing int(10)
dcl-s quote char(1) inz('a);
x = calculate(a));
printLine('broken
  : a
  : b);
y = ?? 1;
exec sql select 'broken from T;
exec sql /* open; commit;
realCall();
`
	benchmark(b, freeLine+strings.Repeat(damage, 1<<20/len(damage)))
}

// benchmark measures splitting alone, with tokens that are ready, and together
// with the lexer.
func benchmark(b *testing.B, text string) {
	source := lexer.Tokenize(text)
	b.Run("split", func(b *testing.B) {
		b.SetBytes(int64(len(text)))
		b.ReportAllocs()
		for b.Loop() {
			split("a.rpgle", source)
		}
	})
	b.Run("with_lexer", func(b *testing.B) {
		b.SetBytes(int64(len(text)))
		b.ReportAllocs()
		for b.Loop() {
			split("a.rpgle", lexer.Tokenize(text))
		}
	})
}
