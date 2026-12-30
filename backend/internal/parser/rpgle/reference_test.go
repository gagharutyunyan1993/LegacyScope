package rpgle

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// describeReference writes a reference as
//
//	SCOPE: TYPE LIBRARY/NAME @line-line
//
// where SCOPE is left out at file level and a symbol is written as
// SYMBOL(NAME). A column from SQL is written as TABLE.NAME with all tables that
// can own it, and " *" after a table of SQL means all columns. The other fields
// follow from the type; see checkReferences.
func describeReference(r model.Reference) string {
	text := string(r.Type) + " "
	if len(r.Scope) > 0 {
		text = strings.Join(r.Scope, "/") + ": " + text
	}
	if r.UnknownOwner {
		text = "?: " + text
	}
	for i, table := range r.CandidateTables {
		if table.Qualifier != nil {
			text += *table.Qualifier + "/"
		}
		text += table.Text + []string{"|", "."}[(i+1)/len(r.CandidateTables)]
	}
	switch {
	case r.Name.Kind == model.NameSymbol:
		text += "SYMBOL(" + r.Name.Text + ")"
	case r.Name.Qualifier != nil:
		text += *r.Name.Qualifier + "/" + r.Name.Text
	default:
		text += r.Name.Text
	}
	if r.AllColumns && r.Type != model.DependencyReferences {
		text += " *"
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
		if r.Owner < 0 || r.Owner > len(unit.Declarations) || !slices.Equal(r.Scope, scopeInside(unit, r.Owner)) {
			t.Fatalf("%q: %s has the owner %d", text, what, r.Owner)
		}
		if r.Declaration != 0 {
			isInStructure := r.Type == model.DependencyIncludes && (r.Place == model.PlaceStructure || r.Place == model.PlaceQualified)
			if !isInStructure && (r.Type != model.DependencyReferences || r.TargetKind != model.TargetTable) || r.Declaration < 0 || r.Declaration > len(unit.Declarations) {
				t.Fatalf("%q: %s has the declaration %d", text, what, r.Declaration)
			}
			owner := r.Declaration
			for owner > 0 && unit.Declarations[owner-1].Kind == model.DeclarationVariable {
				owner = unit.Declarations[owner-1].Owner
			}
			d := unit.Declarations[r.Declaration-1]
			if d.Kind == model.DeclarationFile && !isInStructure && d.Location == r.Location {
				owner = d.Owner
			} else if d.VariableKind == nil || *d.VariableKind != model.VariableKindDataStructure {
				owner = -1
			}
			if owner != r.Owner {
				t.Fatalf("%q: %s belongs to %+v", text, what, d)
			}
		}
		if (r.Place != "") != (r.Type == model.DependencyIncludes) || r.IsDeclaration && r.Type != model.DependencyCalls {
			t.Fatalf("%q: %s has the place %q", text, what, r.Place)
		}
		if r.UnknownOwner && (r.Owner != 0 || r.Type != model.DependencyIncludes) {
			t.Fatalf("%q: %s cannot have an unknown owner", text, what)
		}
		if r.Scope == nil || len(r.Scope) > 1 || len(r.Scope) == 1 && !procedures[r.Scope[0]] {
			t.Fatalf("%q: the owner of %s is not a procedure", text, what)
		}
		if r.CandidateTables == nil || (len(r.CandidateTables) > 0) != (r.TargetKind == model.TargetColumn) || r.PathPatterns == nil {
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
			fits = r.TargetKind == model.TargetTable && r.AllColumns || r.TargetKind == model.TargetColumn && !unit.CopybookOnly
		case model.DependencyReads, model.DependencyWrites, model.DependencyUpdates, model.DependencyDeletes:
			fits = (r.TargetKind == model.TargetTable || r.TargetKind == model.TargetColumn && r.Type != model.DependencyDeletes) && r.Name.Kind == model.NameLiteral && !unit.CopybookOnly
		}
		if !fits || r.AllColumns && r.TargetKind != model.TargetTable || len(r.PathPatterns) > 0 && r.TargetKind != model.TargetFile {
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
		if isSQL := r.TargetKind == model.TargetColumn || r.Type != model.DependencyCalls && names[offset] == ""; isSQL {
			if rest := text[offset:]; !strings.HasPrefix(strings.ToUpper(rest), r.Name.Text) && !strings.HasPrefix(rest, `"`+strings.ReplaceAll(r.Name.Text, `"`, `""`)) {
				t.Fatalf("%q: %s is not at offset %d", text, describeReference(r.Reference), offset)
			}
		} else if name, ok := names[offset]; !ok || r.Type == model.DependencyCalls && name != r.Name.Text {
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
	"01-basic/INVENTORY.rpgle":            {"CALLS QUANTITIES @38-38", "CALLS QUANTITIES @39-39", "CALLS QUANTITIES @40-40", "CALLS QUANTITIES @43-43"},
	"02-procedures/ORDERCALC.rpgle":       {"CALLS LINETOTAL @35-35", "CALLS ROUNDAMOUNT @38-38", "CALLS CALCTAX @38-38", "CALLS SENDINVOICEMAIL @40-40", "CALLS LOGTOTAL @41-41"},
	"02-procedures/TAXLIB.rpgle":          {"CALCTAX: CALLS ROUNDAMOUNT @13-13"},
	"03-program-calls/ORDER.rpgle":        {"CALLS RESERVESTOCK @34-34", "CALLS PAYMENT @38-38", "CALLS PAYMENT @39-39", "CALLS PRINTINVOICE @41-41"},
	"03-program-calls/PAYMENT.rpgle":      {"CALLS RECORDPAYMENT @18-18", "RECORDPAYMENT: CALLS POSTLEDGER @30-30"},
	"04-copybooks/QRPGLESRC/ORDERS.rpgle": {"INCLUDES QRPGLEREF,CUSTPR @7-7", "INCLUDES copybooks/pricing.rpgleinc @9-9", "INCLUDES QRPGLEREF,TAXPR @11-11", "INCLUDES QRPGLEREF,SHIPPR @13-13", "INCLUDES legacy/rates.rpg @15-15", "CALLS GETCUSTOMER @24-24", "CALLS GETPRICE @25-25", "CALLS CALCTAX @26-26", "CALLS ROUNDTOTAL @27-27"},
	"05-embedded-sql/SALESRPT.sqlrpgle": {
		"READS SALES/ORDERS.ORDER_ID @16-23", "READS SALES/CLIENTS.NAME @16-23", "READS SALES/ORDERS.TOTAL @16-23", "READS SALES/ORDERS @16-23", "READS SALES/CLIENTS @16-23",
		"REFERENCES SALES/CLIENTS.CLIENT_ID @16-23", "REFERENCES SALES/ORDERS.CLIENT_ID @16-23", "REFERENCES SALES/ORDERS.REGION @16-23", "REFERENCES SALES/ORDERS.ORDER_DATE @16-23",
		"CALLS READLEGACYTOTAL @35-35",
		"READLEGACYTOTAL: READS SALES.ORDERS.NET.TOTAL @43-46", "READLEGACYTOTAL: READS SALES.ORDERS @43-46", "READLEGACYTOTAL: REFERENCES SALES.ORDERS.REGION @43-46"},
	"06-native-files/REGIONLD.rpgle":          {"REFERENCES REGIONS @7-7", "REFERENCES SYMBOL(REGIONFILE) @7-7", "REFERENCES IMPORT @10-10", "REFERENCES SYMBOL(EXPORTFILE) @11-11", "CALLS LOADRATES @22-22", "LOADRATES: REFERENCES RATES @29-29", "LOADRATES: REFERENCES CURRATES @29-29", "LOADRATES: REFERENCES RATES @30-30"},
	"07-dynamic-references/BATCHRUN.sqlrpgle": {"CALLS RUNNIGHTLYREPORT @31-31", "CALLS RUNREPORT @34-34", "CALLS RUNHANDLER @37-37", "CALLS RUNCOMMAND @41-41"},
	"08-circular-dependencies/ORDALLOC.rpgle": {"INCLUDES copybooks/customer.rpgleinc @7-7", "CALLS CHECKSTOCK @17-17"},
	"08-circular-dependencies/REORDER.rpgle":  {"CALLS ORDERPARTS @15-15", "CALLS ALLOCATEORDER @16-16", "ORDERPARTS: CALLS ORDERPARTS @28-28"},
	"08-circular-dependencies/STOCKCHK.rpgle": {"CALLS REORDERITEM @15-15"},
	"09-unsupported-syntax/INVCHECK.sqlrpgle": {"UPDATES INVOICES @37-40", "UPDATES INVOICES.STATUS @37-40", "REFERENCES INVOICES.INVOICE_ID @37-40", "CALLS PRINTINVOICE @42-42"},
	"09-unsupported-syntax/NOENDPRC.rpgle":    {"CALLS STARTCHECK @5-5", "STARTCHECK: CALLS FINISHCHECK @11-11"},
	"10-ambiguous-references/BILLING.sqlrpgle": {"INCLUDES QRPGLEREF,COMMON @7-7",
		"READS CUSTOMERS.NAME @28-33", "READS CUSTOMERS|INVOICES.STATUS @28-33", "READS CUSTOMERS @28-33", "READS INVOICES @28-33", "REFERENCES INVOICES.CUSTOMER_ID @28-33", "REFERENCES CUSTOMERS.CUSTOMER_ID @28-33", "REFERENCES INVOICES.INVOICE_ID @28-33",
		"CALLS FORMATDATE @35-35", "CALLS TAKEPAYMENT @36-36"},
	"10-ambiguous-references/liba/PAYMENT.rpgle":           {"CALLS CHARGECARD @10-10"},
	"11-order-demo/ORDER.sqlrpgle":                         {"INCLUDES copybooks/invoice.rpgleinc @4-4", "READS CUSTOMERS.NAME @15-18", "READS CUSTOMERS @15-18", "REFERENCES CUSTOMERS.CUSTOMER_ID @15-18", "CALLS NOTIFYCUSTOMER @20-20", "NOTIFYCUSTOMER: CALLS PRINTINVOICE @28-28"},
	"04-copybooks/copybooks/pricing.rpgleinc":              {"INCLUDES currency.rpgleinc @3-3"},
	"04-copybooks/copybooks/returns.rpgleinc":              {"INCLUDES QRPGLEREF,REASONS @4-4"},
	"04-copybooks/QRPGLEREF/TAXPR.rpgle":                   {"INCLUDES QRPGLEREF,ROUNDPR @2-2"},
	"04-copybooks/QRPGLESRC/PAYROLL.rpgle":                 {"INCLUDES QRPGLESRC,PAYUTIL @6-6", "INCLUDES QRPGLESRC,BONUS @7-7"},
	"08-circular-dependencies/copybooks/address.rpgleinc":  {"INCLUDES copybooks/customer.rpgleinc @6-6"},
	"08-circular-dependencies/copybooks/customer.rpgleinc": {"INCLUDES copybooks/address.rpgleinc @6-6"},
	"05-embedded-sql/CUSTMAINT.sqlrpgle": {"REFERENCES CUSTOMERS @6-6",
		"READS CUSTOMERS * @17-20", "REFERENCES CUSTOMERS.CUSTOMER_ID @17-20",
		"READS CUSTOMERS.NAME @23-26", "READS CUSTOMERS.CREDIT_LIMIT @23-26", "READS CUSTOMERS @23-26", "REFERENCES CUSTOMERS.CUSTOMER_ID @23-26",
		"UPDATES CUSTOMERS @29-33", "UPDATES CUSTOMERS.CREDIT_LIMIT @29-33", "READS CUSTOMERS.CREDIT_LIMIT @29-33", "READS CUSTOMERS.BONUS_LIMIT @29-33", "UPDATES CUSTOMERS.STATUS @29-33", "REFERENCES CUSTOMERS.CUSTOMER_ID @29-33",
		"WRITES CUSTOMER_LOG @36-38", "WRITES CUSTOMER_LOG.CUSTOMER_ID @36-38", "WRITES CUSTOMER_LOG.ACTION @36-38",
		"WRITES CUSTOMER_ARCHIVE * @41-44", "READS CUSTOMERS * @41-44", "REFERENCES CUSTOMERS.STATUS @41-44",
		"DELETES CUSTOMERS @46-48", "REFERENCES CUSTOMERS.STATUS @46-48"},
	"10-ambiguous-references/PURGE.sqlrpgle": {"DELETES ARCHIVE/AUDIT_LOG @6-7", "DELETES AUDIT_LOG @10-11"},
	"06-native-files/CUSTINQ.rpgle":          {"REFERENCES CUSTOMERS @7-7"},
	"06-native-files/PRICEUPD.rpgle":         {"REFERENCES ORDERHIST @7-7", "REFERENCES ARCHIVE/ORDHIST25 @7-7", "REFERENCES PRICEMST @10-10", "REFERENCES PRICES @10-10", "REFERENCES STOCKMST @13-13"},
	"07-dynamic-references/FILELOAD.rpgle":   {"REFERENCES INBOUND @6-6", "REFERENCES SYMBOL(INBOUNDFILE) @6-6"},
}

// The number of SQL statements and of the references from them.
func TestSampleSQL(t *testing.T) {
	want := map[string][2]int{
		"05-embedded-sql/CUSTMAINT.sqlrpgle": {7, 20}, "05-embedded-sql/SALESRPT.sqlrpgle": {6, 12}, "07-dynamic-references/BATCHRUN.sqlrpgle": {3, 0}, "09-unsupported-syntax/INVCHECK.sqlrpgle": {3, 3},
		"10-ambiguous-references/BILLING.sqlrpgle": {1, 7}, "10-ambiguous-references/PURGE.sqlrpgle": {2, 2}, "11-order-demo/ORDER.sqlrpgle": {1, 3},
	}
	blocks, found, codes := 0, 0, map[model.DiagnosticCode]int{}
	for name, text := range readSamples(t) {
		var got [2]int
		starts := map[int]bool{}
		for _, token := range lexer.Tokenize(text).Tokens {
			if token.Kind == lexer.TokenSQLBlock {
				got[0]++
				starts[token.Start.Line] = true
			}
		}
		unit := Parse(sourceFile(name), text)
		for _, r := range unit.References {
			if starts[r.Location.StartLine] {
				got[1]++
			}
		}
		for _, d := range unit.Diagnostics {
			if starts[d.Location.StartLine] {
				codes[d.Code]++
			}
		}
		if got != want[name] {
			t.Errorf("%s: got %d statements with %d references, want %d", name, got[0], got[1], want[name])
		}
		blocks, found = blocks+got[0], found+got[1]
	}
	if blocks != 23 || found != 47 || len(codes) != 2 || codes[model.DiagnosticDynamicSQL] != 2 || codes[model.DiagnosticUnsupportedSQL] != 2 {
		t.Errorf("got %d statements, %d references and %v", blocks, found, codes)
	}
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
