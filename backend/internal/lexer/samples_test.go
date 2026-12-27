package lexer

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

const samplesDir = "../../../samples/rpgle"

// readSamples returns the text of all RPGLE samples that are valid UTF-8.
func readSamples(t testing.TB) map[string]string {
	t.Helper()
	samples := map[string]string{}
	err := fs.WalkDir(os.DirFS(samplesDir), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".rpgle", ".sqlrpgle", ".rpgleinc":
		default:
			return nil
		}
		content, err := fs.ReadFile(os.DirFS(samplesDir), path)
		if err == nil && utf8.Valid(content) {
			samples[path] = string(content)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return samples
}

func TestSamples(t *testing.T) {
	comment := regexp.MustCompile(`(?m)^ *//.*$`)
	blanks := regexp.MustCompile(`\s+`)
	formats := map[Format]int{}
	for path, source := range readSamples(t) {
		result := Tokenize(source)
		formats[result.Format]++
		checkInvariants(t, source, result)
		if len(result.Errors) != 0 {
			t.Errorf("%s: %s", path, describeErrors(result.Errors))
		}
		if result.Format != FormatFree {
			continue
		}
		// The free-form samples contain only full-line comments, so everything
		// else must be found in the tokens.
		var text strings.Builder
		for _, token := range result.Tokens {
			text.WriteString(token.Lexeme)
		}
		got := blanks.ReplaceAllString(text.String(), "")
		if want := blanks.ReplaceAllString(comment.ReplaceAllString(source, ""), ""); got != want {
			t.Errorf("%s: the tokens do not contain the whole code\ngot  %s\nwant %s", path, got, want)
		}
	}
	if formats[FormatFree] != 38 || formats[FormatColumnLimited] != 6 {
		t.Errorf("got %v, want 38 fully free and 6 column-limited files", formats)
	}
}

func TestSampleLines(t *testing.T) {
	samples := readSamples(t)
	tests := []struct {
		path       string
		start, end int
		want       string
	}{
		{"01-basic/INVENTORY.rpgle", 9, 9, "KEYWORD=dcl-c IDENTIFIER=FIELD_SEPARATOR STRING=';' SEMICOLON=;"},
		{"01-basic/INVENTORY.rpgle", 10, 10, "KEYWORD=dcl-c IDENTIFIER=HELP_URL STRING='https://example.com/help' SEMICOLON=;"},
		{"01-basic/INVENTORY.rpgle", 21, 22, "KEYWORD=dcl-s IDENTIFIER=reportLine IDENTIFIER=varchar LPAREN=( NUMBER=120 RPAREN=) SEMICOLON=;"},
		{"01-basic/INVENTORY.rpgle", 47, 47, "IDENTIFIER=totalValue EQUAL== IDENTIFIER=itemCount MULTIPLY=* IDENTIFIER=stockItem DOT=. IDENTIFIER=unitPrice MULTIPLY=* LPAREN=( NUMBER=1 PLUS=+ IDENTIFIER=TAX_RATE RPAREN=) SEMICOLON=;"},
		{"04-copybooks/QRPGLEREF/TAXPR.rpgle", 1, 4, "DIRECTIVE=/COPY QRPGLEREF,ROUNDPR KEYWORD=dcl-c IDENTIFIER=STANDARD_RATE NUMBER=0.2 SEMICOLON=;"},
		{"04-copybooks/QRPGLEREF/TAXPR.rpgle", 11, 13, "FIXED_LINE=DformatRate       PR                  EXTPGM('FMTRATE') FIXED_LINE=D  rate                          5P 3 CONST"},
		{"04-copybooks/QRPGLESRC/PAYROLL.rpgle", 1, 9, "FIXED_LINE=HDFTACTGRP(*NO) FIXED_LINE=FEMPLOYEE  IF   E           K DISK DIRECTIVE=/COPY QRPGLESRC,PAYUTIL DIRECTIVE=/COPY QRPGLESRC,BONUS " +
			"FIXED_LINE=C                   READ      EMPLOYEE FIXED_LINE=C                   SETON                                        LR"},
		{"05-embedded-sql/SALESRPT.sqlrpgle", 16, 23, "SQL_BLOCK=exec sql\n  declare orderCursor cursor for\n    select O.ORDER_ID, C.NAME, O.TOTAL\n      from SALES.ORDERS O\n      join SALES.CLIENTS C\n" +
			"        on C.CLIENT_ID = O.CLIENT_ID\n      where O.REGION = :regionCode\n      order by O.ORDER_DATE;"},
		{"05-embedded-sql/SALESRPT.sqlrpgle", 43, 46, "SQL_BLOCK=exec sql\n    select \"NET.TOTAL\" into :legacyTotal\n      from \"SALES.ORDERS\"\n      where REGION = :regionCode;"},
		{"06-native-files/PRICEUPD.rpgle", 13, 13, "KEYWORD=dcl-f IDENTIFIER=STOCK IDENTIFIER=usage LPAREN=( SPECIAL_VALUE=*input RPAREN=) IDENTIFIER=extdesc LPAREN=( STRING='STOCKMST' RPAREN=) IDENTIFIER=extfile LPAREN=( SPECIAL_VALUE=*extdesc RPAREN=) SEMICOLON=;"},
		{"11-order-demo/ORDER.sqlrpgle", 4, 4, "DIRECTIVE=/copy copybooks/invoice.rpgleinc"},
		{"11-order-demo/ORDER.sqlrpgle", 15, 18, "SQL_BLOCK=exec sql\n  select NAME into :customerName\n    from CUSTOMERS\n    where CUSTOMER_ID = :customerId;"},
		{"11-order-demo/ORDER.sqlrpgle", 28, 28, "IDENTIFIER=printInvoice LPAREN=( IDENTIFIER=name RPAREN=) SEMICOLON=;"},
	}
	for _, tt := range tests {
		var tokens []Token
		for _, token := range Tokenize(samples[tt.path]).Tokens {
			if token.Kind != TokenEOF && token.Start.Line >= tt.start && token.End.Line <= tt.end {
				tokens = append(tokens, token)
			}
		}
		if got := describe(t, append(tokens, Token{Kind: TokenEOF})); got != tt.want {
			t.Errorf("%s:%d-%d\ngot  %s\nwant %s", tt.path, tt.start, tt.end, got, tt.want)
		}
	}
}

func BenchmarkLexerSmall(b *testing.B) {
	benchmark(b, readSamples(b)["11-order-demo/ORDER.sqlrpgle"], 1)
}

func BenchmarkLexerLarge(b *testing.B) {
	const procedure = `
// Prices one order line.
dcl-proc priceLine export;
  dcl-pi *n packed(11:2);
    itemCode char(10) const;
    quantity int(10) const;
  end-pi;

  dcl-s unitPrice packed(9:2) inz(0);
  dcl-s message varchar(50) inz('Customer''s order; no price');

  unitPrice = getPrice(itemCode : %date());
  if unitPrice <= 0 or not %found(PRICES);
    dsply message; // Nothing to calculate.
    return 0;
  endif;
  return %dech(unitPrice * quantity * (1 + TAX_RATE) : 11 : 2);
end-proc;
`
	benchmark(b, freeLine+procedure, 1<<20)
}

func BenchmarkLexerEmbeddedSQL(b *testing.B) {
	const statement = `
exec sql
  select C.NAME, 'A;B', "NET.TOTAL" -- the name
    into :customerName, :code, :total
    from SALES.CUSTOMERS C /* active; only */
    where C.CUSTOMER_ID = :customerId and STATUS = 'A';
`
	benchmark(b, freeLine+statement, 1<<20)
}

// BenchmarkLexerLongName has a long name before many words that could end a
// declaration. The time must not grow with the product of both.
func BenchmarkLexerLongName(b *testing.B) {
	benchmark(b, freeLine+strings.Repeat("a", 1<<17)+strings.Repeat(" end-ds", 1<<17/7)+";", 1)
}

// BenchmarkLexerDamagedSQL shows that the time grows in proportion to the size
// of the text, however many comments have no end.
func BenchmarkLexerDamagedSQL(b *testing.B) {
	for _, damage := range []struct{ name, text string }{
		{"open", "exec sql /*;\n"},
		{"shifted", "exec sql '/*' */* ;\n"},
	} {
		for _, kilobytes := range []int{256, 512, 1024, 2048} {
			source := freeLine + strings.Repeat(damage.text, kilobytes<<10/len(damage.text))
			b.Run(fmt.Sprintf("%s/%dKB", damage.name, kilobytes), func(b *testing.B) {
				b.SetBytes(int64(len(source)))
				b.ReportAllocs()
				for b.Loop() {
					Tokenize(source)
				}
			})
		}
	}
}

// benchmark repeats everything after the first line of source until the text
// has the given size.
func benchmark(b *testing.B, source string, size int) {
	first, rest, _ := strings.Cut(source, "\n")
	source = first + "\n" + strings.Repeat(rest, max(1, (size+len(rest)-1)/len(rest)))
	if errs := Tokenize(source).Errors; len(errs) != 0 {
		b.Fatal(describeErrors(errs))
	}
	b.SetBytes(int64(len(source)))
	b.ReportAllocs()
	for b.Loop() {
		Tokenize(source)
	}
}
