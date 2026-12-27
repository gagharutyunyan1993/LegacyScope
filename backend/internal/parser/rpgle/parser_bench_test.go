package rpgle

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"legacyscope/internal/measure"
)

func BenchmarkDeclarationParserSmall(b *testing.B) {
	benchmarkParse(b, readSamples(b)["11-order-demo/ORDER.sqlrpgle"])
}

func BenchmarkDeclarationParserLarge(b *testing.B) {
	const declarations = `
dcl-s customerName varchar(100) inz('unknown');
dcl-s total packed(11:2);
dcl-c SERVICE_NAME 'sendInvoiceMail';
dcl-ds customer qualified;
  id int(10);
  balance packed(11:2) inz(0);
end-ds;
dcl-pr printInvoice extpgm('BILLING/INVOICE');
  orderId int(10) const;
end-pr;
`
	benchmarkParse(b, freeLine+strings.Repeat(declarations, 1<<20/len(declarations)))
}

func BenchmarkDeclarationParserProcedures(b *testing.B) {
	const procedure = `
dcl-proc priceLine export;
  dcl-pi *n packed(11:2) extproc('priceLine');
    itemCode char(10) const;
    quantity int(10) const;
  end-pi;

  dcl-s unitPrice packed(9:2) inz(0);

  unitPrice = findPrice(itemCode);
  return unitPrice * quantity;
end-proc;
`
	benchmarkParse(b, freeLine+strings.Repeat(procedure, 1000))
}

func BenchmarkDeclarationParserDamaged(b *testing.B) {
	const damage = `
dcl-proc first
  dcl-pi *n;
    id int(10)
    name char(10;
dcl-s total packed(11:2)
realCall();
dcl-ds row qualified;
  dcl-ds part;
    code pakced(5);
dcl-proc;
  dcl-pr send extpgm('A' + 'B');
end-ds;
end-proc
`
	benchmarkParse(b, freeLine+strings.Repeat(damage, 1<<20/len(damage)))
}

// BenchmarkDeclarationLongMember has a long name before many keywords. The
// memory must grow with the size of the source and not with its square.
func BenchmarkDeclarationLongMember(b *testing.B) {
	for _, letter := range []string{"a", "A"} {
		for _, kb := range []int{4, 8, 16, 32, 64} {
			b.Run(fmt.Sprintf("%s/%dKB", letter, kb), func(b *testing.B) {
				benchmarkParse(b, longMember(letter, kb<<10))
			})
		}
	}
}

func longMember(letter string, size int) string {
	return freeLine + "dcl-ds test qualified;\n" + strings.Repeat(letter, size/2) + " " + strings.Repeat(letter+" ", size/4) + ";\nend-ds;\ndcl-s outside ind;\n"
}

// TestMemoryOfLongMembers checks the total size of all allocations.
func TestMemoryOfLongMembers(t *testing.T) {
	for _, letter := range []string{"a", "A"} {
		small, large := longMember(letter, 16<<10), longMember(letter, 128<<10)
		if got, _ := measure.Allocated(func() { Parse(sourceFile("a.rpgle"), small) }); got > 1<<20 {
			t.Errorf("%s: parsing %d bytes allocates %d bytes", letter, len(small), got)
		}
		measure.MemoryGrowth(t, letter, 8, func() { Parse(sourceFile("a.rpgle"), small) }, func() { Parse(sourceFile("a.rpgle"), large) })
	}
}

func BenchmarkReferenceParserSmall(b *testing.B) {
	benchmarkParse(b, readSamples(b)["11-order-demo/ORDER.sqlrpgle"])
}

func BenchmarkReferenceParserLarge(b *testing.B) {
	const calls = `
if isValid(customerId) and not isBlocked(customerId);
  total = roundAmount(calculatePrice(quantity : price) + calculateTax(netAmount));
  callp printInvoice(customerId : %trim(getCustomerName(customerId)));
endif;
`
	benchmarkParse(b, freeLine+strings.Repeat(calls, 1<<20/len(calls)))
}

// BenchmarkReferenceParserNested has one expression with 1 MB of calls inside
// each other.
func BenchmarkReferenceParserNested(b *testing.B) {
	const depth = 1 << 20 / len("calculate(\n)")
	benchmarkParse(b, freeLine+"x = "+strings.Repeat("calculate(\n", depth)+"1"+strings.Repeat(")", depth)+";")
}

func BenchmarkReferenceParserIncludes(b *testing.B) {
	benchmarkParse(b, freeLine+strings.Repeat("/copy QRPGLEREF,CUSTPR\n/include copybooks/pricing.rpgleinc // prices\n", 5000))
}

func BenchmarkReferenceParserNativeFiles(b *testing.B) {
	benchmarkParse(b, freeLine+strings.Repeat("dcl-f ORDERHIST usage(*input) extfile('ARCHIVE/ORDHIST25') usropn;\ndcl-f PRICES disk usage(*update) extdesc('PRICEMST') keyed;\n", 5000))
}

func BenchmarkReferenceParserDamaged(b *testing.B) {
	const damage = `
x = calculateTotal(a : b)
printInvoice(c)
if isValid(d;
y = 'text;
read ORDERS
process();
z = a ? b(1);
`
	benchmarkParse(b, freeLine+strings.Repeat(damage, 1<<20/len(damage)))
}

// TestTimeOfLongNames has a name with many parts, each on its own line, in a
// structure. A quadratic parser would need minutes.
func TestTimeOfLongNames(t *testing.T) {
	start := time.Now()
	unit := Parse(sourceFile("a.rpgle"), freeLine+"dcl-ds z;\n"+strings.Repeat("a.\n", 200_000)+"a;\nend-ds;")
	if took := time.Since(start); took > 10*time.Second || len(unit.Diagnostics) != 1 {
		t.Errorf("%d diagnostics after %v", len(unit.Diagnostics), took)
	}
}

// BenchmarkReferenceParserSplitNames has names on several lines, each one used
// in many comparisons.
func BenchmarkReferenceParserSplitNames(b *testing.B) {
	for _, kb := range []int{64, 256, 1024} {
		b.Run(fmt.Sprintf("many/%dKB", kb), func(b *testing.B) {
			const code = "if check...\n  A(b) an...\n  d (che...\n  // c\n  ckB());\n"
			benchmarkParse(b, freeLine+strings.Repeat(code, kb<<10/len(code)))
		})
		b.Run(fmt.Sprintf("long/%dKB", kb), func(b *testing.B) {
			benchmarkParse(b, freeLine+"fo"+strings.Repeat("...\n// c\n", kb<<10/18)+"r i = 1"+strings.Repeat(" to *a", kb<<10/12)+";")
		})
	}
}

func benchmarkParse(b *testing.B, text string) {
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for b.Loop() {
		Parse(sourceFile("a.rpgle"), text)
	}
}

// longName returns a structure with a name that has many parts, each on its own
// line.
func longName(parts int) string {
	return freeLine + "dcl-ds z;\n" + strings.Repeat("a.\n", parts) + "a;\nend-ds;"
}

func TestMemoryOfLongNames(t *testing.T) {
	small, large := longName(1000), longName(8000)
	measure.MemoryGrowth(t, "long name", 8, func() { Parse(sourceFile("a.rpgle"), small) }, func() { Parse(sourceFile("a.rpgle"), large) })
}
