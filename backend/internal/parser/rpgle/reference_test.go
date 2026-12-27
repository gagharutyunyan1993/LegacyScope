package rpgle

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// describeReference writes a reference as
//
//	SCOPE: TYPE LIBRARY/NAME @line-line
//
// where SCOPE is left out at file level and a symbol is written as
// SYMBOL(NAME). The other fields follow from the type; see checkReferences.
func describeReference(r model.Reference) string {
	text := string(r.Type) + " "
	if len(r.Scope) > 0 {
		text = strings.Join(r.Scope, "/") + ": " + text
	}
	switch {
	case r.Name.Kind == model.NameSymbol:
		text += "SYMBOL(" + r.Name.Text + ")"
	case r.Name.Qualifier != nil:
		text += *r.Name.Qualifier + "/" + r.Name.Text
	default:
		text += r.Name.Text
	}
	return fmt.Sprintf("%s @%d-%d", text, r.Location.StartLine, r.Location.EndLine)
}

func describeReferences(references []model.Reference) string {
	var lines []string
	for _, r := range references {
		lines = append(lines, describeReference(r))
	}
	return strings.Join(lines, "\n")
}

// checkReferences checks what must be true for the references of any text.
func checkReferences(t testing.TB, text string, unit model.ParsedUnit) {
	t.Helper()
	procedures := map[string]bool{}
	for _, d := range unit.Declarations {
		if d.Kind == model.DeclarationProcedure {
			procedures[d.Name] = true
		}
	}
	for _, r := range unit.References {
		what := describeReference(r)
		if r.Name.Text == "" || r.Name.Qualifier != nil && (r.Name.Kind != model.NameLiteral || *r.Name.Qualifier == "") {
			t.Fatalf("%q: %s has a wrong name", text, what)
		}
		if r.Scope == nil || len(r.Scope) > 1 || len(r.Scope) == 1 && !procedures[r.Scope[0]] {
			t.Fatalf("%q: the owner of %s is not a procedure", text, what)
		}
		if r.CandidateTables == nil || len(r.CandidateTables) > 0 || r.PathPatterns == nil {
			t.Fatalf("%q: the lists of %s are wrong", text, what)
		}
		fits := false
		switch r.Type {
		case model.DependencyCalls:
			fits = r.TargetKind == model.TargetCallable && r.Name.Kind == model.NameLiteral && r.Name.Qualifier == nil &&
				r.Name.Text == strings.ToUpper(r.Name.Text) && !strings.ContainsAny(r.Name.Text, " .%*\n") && !unit.CopybookOnly
		case model.DependencyIncludes:
			fits = r.TargetKind == model.TargetFile && r.Name.Kind == model.NameLiteral && r.Name.Qualifier == nil
			checkPatterns(t, text, r.PathPatterns)
		case model.DependencyReferences:
			fits = r.TargetKind == model.TargetTable
		}
		if !fits || r.AllColumns != (r.TargetKind == model.TargetTable) || len(r.PathPatterns) > 0 && r.TargetKind != model.TargetFile {
			t.Fatalf("%q: the fields of %s do not fit: %+v", text, what, r)
		}
	}
}

// checkOrder checks that references are sorted by the place of their names, and
// that this is really where the names are.
func checkOrder(t testing.TB, text string) {
	t.Helper()
	p := parse("a.rpgle", text)
	p.sortedReferences()
	names := map[int]string{}
	for _, token := range p.source.Tokens {
		names[token.Start.Offset] = strings.ToUpper(p.source.Name(token))
	}
	offset := 0
	for _, r := range p.references {
		if r.offset < offset {
			t.Fatalf("%q: %s is not in the order of the source", text, describeReference(r.Reference))
		}
		offset = r.offset
		if name, ok := names[offset]; !ok || r.Type == model.DependencyCalls && name != r.Name.Text {
			t.Fatalf("%q: %s is not at offset %d", text, describeReference(r.Reference), offset)
		}
	}
}

type referenceCase struct {
	name, source string
	want         []string
	diagnostics  []string
}

// checkReferencesFree parses fully free code. The line **FREE is added, so the
// code starts on line 2.
func checkReferencesFree(t *testing.T, tests []referenceCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := freeLine + tt.source
			unit := Parse(sourceFile("src/orders/ORDER.rpgle"), text)
			checkUnit(t, text, unit)
			checkOrder(t, text)
			if got, want := describeReferences(unit.References), strings.Join(tt.want, "\n"); got != want {
				t.Errorf("source\n%s\ngot\n%s\nwant\n%s", text, got, want)
			}
			if got, want := describeDiagnostics(unit.Diagnostics), strings.Join(tt.diagnostics, "\n"); got != want {
				t.Errorf("source\n%s\ngot diagnostics\n%s\nwant\n%s", text, got, want)
			}
		})
	}
}

// The references of the samples, worked out from the sources by hand.
var sampleReferences = map[string][]string{
	"01-basic/INVENTORY.rpgle":                             {"CALLS QUANTITIES @38-38", "CALLS QUANTITIES @39-39", "CALLS QUANTITIES @40-40", "CALLS QUANTITIES @43-43"},
	"02-procedures/ORDERCALC.rpgle":                        {"CALLS LINETOTAL @35-35", "CALLS ROUNDAMOUNT @38-38", "CALLS CALCTAX @38-38", "CALLS SENDINVOICEMAIL @40-40", "CALLS LOGTOTAL @41-41"},
	"02-procedures/TAXLIB.rpgle":                           {"CALCTAX: CALLS ROUNDAMOUNT @13-13"},
	"03-program-calls/ORDER.rpgle":                         {"CALLS RESERVESTOCK @34-34", "CALLS PAYMENT @38-38", "CALLS PAYMENT @39-39", "CALLS PRINTINVOICE @41-41"},
	"03-program-calls/PAYMENT.rpgle":                       {"CALLS RECORDPAYMENT @18-18", "RECORDPAYMENT: CALLS POSTLEDGER @30-30"},
	"04-copybooks/QRPGLESRC/ORDERS.rpgle":                  {"INCLUDES QRPGLEREF,CUSTPR @7-7", "INCLUDES copybooks/pricing.rpgleinc @9-9", "INCLUDES QRPGLEREF,TAXPR @11-11", "INCLUDES QRPGLEREF,SHIPPR @13-13", "INCLUDES legacy/rates.rpg @15-15", "CALLS GETCUSTOMER @24-24", "CALLS GETPRICE @25-25", "CALLS CALCTAX @26-26", "CALLS ROUNDTOTAL @27-27"},
	"05-embedded-sql/SALESRPT.sqlrpgle":                    {"CALLS READLEGACYTOTAL @35-35"},
	"06-native-files/REGIONLD.rpgle":                       {"REFERENCES REGIONS @7-7", "REFERENCES SYMBOL(REGIONFILE) @7-7", "REFERENCES IMPORT @10-10", "REFERENCES SYMBOL(EXPORTFILE) @11-11", "CALLS LOADRATES @22-22", "LOADRATES: REFERENCES RATES @29-29", "LOADRATES: REFERENCES CURRATES @29-29", "LOADRATES: REFERENCES RATES @30-30"},
	"07-dynamic-references/BATCHRUN.sqlrpgle":              {"CALLS RUNNIGHTLYREPORT @31-31", "CALLS RUNREPORT @34-34", "CALLS RUNHANDLER @37-37", "CALLS RUNCOMMAND @41-41"},
	"08-circular-dependencies/ORDALLOC.rpgle":              {"INCLUDES copybooks/customer.rpgleinc @7-7", "CALLS CHECKSTOCK @17-17"},
	"08-circular-dependencies/REORDER.rpgle":               {"CALLS ORDERPARTS @15-15", "CALLS ALLOCATEORDER @16-16", "ORDERPARTS: CALLS ORDERPARTS @28-28"},
	"08-circular-dependencies/STOCKCHK.rpgle":              {"CALLS REORDERITEM @15-15"},
	"09-unsupported-syntax/INVCHECK.sqlrpgle":              {"CALLS PRINTINVOICE @42-42"},
	"09-unsupported-syntax/NOENDPRC.rpgle":                 {"CALLS STARTCHECK @5-5", "STARTCHECK: CALLS FINISHCHECK @11-11"},
	"10-ambiguous-references/BILLING.sqlrpgle":             {"INCLUDES QRPGLEREF,COMMON @7-7", "CALLS FORMATDATE @35-35", "CALLS TAKEPAYMENT @36-36"},
	"10-ambiguous-references/liba/PAYMENT.rpgle":           {"CALLS CHARGECARD @10-10"},
	"11-order-demo/ORDER.sqlrpgle":                         {"INCLUDES copybooks/invoice.rpgleinc @4-4", "CALLS NOTIFYCUSTOMER @20-20", "NOTIFYCUSTOMER: CALLS PRINTINVOICE @28-28"},
	"04-copybooks/copybooks/pricing.rpgleinc":              {"INCLUDES currency.rpgleinc @3-3"},
	"04-copybooks/copybooks/returns.rpgleinc":              {"INCLUDES QRPGLEREF,REASONS @4-4"},
	"04-copybooks/QRPGLEREF/TAXPR.rpgle":                   {"INCLUDES QRPGLEREF,ROUNDPR @2-2"},
	"04-copybooks/QRPGLESRC/PAYROLL.rpgle":                 {"INCLUDES QRPGLESRC,PAYUTIL @6-6", "INCLUDES QRPGLESRC,BONUS @7-7"},
	"08-circular-dependencies/copybooks/address.rpgleinc":  {"INCLUDES copybooks/customer.rpgleinc @6-6"},
	"08-circular-dependencies/copybooks/customer.rpgleinc": {"INCLUDES copybooks/address.rpgleinc @6-6"},
	"05-embedded-sql/CUSTMAINT.sqlrpgle":                   {"REFERENCES CUSTOMERS @6-6"},
	"06-native-files/CUSTINQ.rpgle":                        {"REFERENCES CUSTOMERS @7-7"},
	"06-native-files/PRICEUPD.rpgle":                       {"REFERENCES ORDERHIST @7-7", "REFERENCES ARCHIVE/ORDHIST25 @7-7", "REFERENCES PRICEMST @10-10", "REFERENCES PRICES @10-10", "REFERENCES STOCKMST @13-13"},
	"07-dynamic-references/FILELOAD.rpgle":                 {"REFERENCES INBOUND @6-6", "REFERENCES SYMBOL(INBOUNDFILE) @6-6"},
}

func TestSampleReferences(t *testing.T) {
	samples := readSamples(t)
	for name, text := range samples {
		unit := Parse(sourceFile(name), text)
		checkUnit(t, text, unit)
		want, known := sampleReferences[name]
		if got := describeReferences(unit.References); known && got != strings.Join(want, "\n") {
			t.Errorf("%s: got\n%s\nwant\n%s", name, got, strings.Join(want, "\n"))
		} else if !known && got != "" {
			t.Errorf("%s: unexpected references\n%s", name, got)
		}
	}
	for name := range sampleReferences {
		if _, ok := samples[name]; !ok {
			t.Errorf("%s does not exist", name)
		}
	}
}

// The order is the one of the names. The locations can overlap, because they
// contain the whole statements.
func TestReferencesAroundDirectives(t *testing.T) {
	checkReferencesFree(t, []referenceCase{
		{"between two calls", "x = first()\n/copy A\n  + second();", []string{"CALLS FIRST @2-4", "INCLUDES A @3-3", "CALLS SECOND @2-4"}, nil},
		{"several", "x = a()\n/copy B\n/include C\n + d(\n/copy E\n f());\n/copy G", []string{"CALLS A @2-7", "INCLUDES B @3-3", "INCLUDES C @4-4", "CALLS D @2-7", "INCLUDES E @6-6", "CALLS F @2-7", "INCLUDES G @8-8"}, nil},
		{"before the first call", "x =\n/copy A\n  first() + second();", []string{"INCLUDES A @3-3", "CALLS FIRST @2-4", "CALLS SECOND @2-4"}, nil},
		{"in a procedure", "dcl-proc p;\n  x = first()\n/copy A\n  + second();\nend-proc;\nthird();", []string{"P: CALLS FIRST @3-5", "P: INCLUDES A @4-4", "P: CALLS SECOND @3-5", "CALLS THIRD @7-7"}, nil},
		{"after a damaged statement", "x = first()\n/copy A\nsecond()\n/copy B\n;", []string{"INCLUDES A @3-3", "CALLS SECOND @4-6", "INCLUDES B @5-5"}, []string{"SYNTAX_ERROR@2-2 " + missingSemicolon}},
		{"file", "dcl-f A\n/copy B\n  extfile('C') extdesc('D');", []string{"REFERENCES D @2-4", "REFERENCES C @2-4", "INCLUDES B @3-3"}, []string{"UNSUPPORTED_NATIVE_IO@2-4 " + nativeFile}},
		{"file with its name on the next line", "dcl-f\n/copy B\n  A;", []string{"INCLUDES B @3-3", "REFERENCES A @2-4"}, []string{"UNSUPPORTED_NATIVE_IO@2-4 " + nativeFile}},
		{"data structure", "dcl-ds a\n/copy B\n  extname('C')\n/copy D\n  end-ds;", []string{"INCLUDES B @3-3", "REFERENCES C @2-6", "INCLUDES D @5-5"}, nil},
		{"data structure with its table on the next line", "dcl-ds a extname(\n/copy B\n  'C') end-ds;", []string{"INCLUDES B @3-3", "REFERENCES C @2-4"}, nil},
		{"same line", "a(a()); a(); dcl-f B extfile('C'); a();", []string{"CALLS A @2-2", "CALLS A @2-2", "CALLS A @2-2", "REFERENCES B @2-2", "REFERENCES C @2-2", "CALLS A @2-2"}, []string{nativeIO}},
	})
}

func TestReferenceOrder(t *testing.T) {
	unit := Parse(sourceFile("a.rpgle"), freeLine+"b(); a(c());\nb();")
	names := []string{}
	for _, r := range unit.References {
		names = append(names, r.Name.Text)
	}
	if want := []string{"B", "A", "C", "B"}; !slices.Equal(names, want) {
		t.Errorf("got %v, want %v", names, want)
	}
	// Nobody can change the scope of a reference through another one.
	unit = Parse(sourceFile("a.rpgle"), freeLine+"dcl-proc p; a(b()); end-proc;")
	unit.References[0].Scope[0] = "changed"
	if got := unit.References[1].Scope[0]; got != "P" {
		t.Errorf("got the scope %s", got)
	}
}
