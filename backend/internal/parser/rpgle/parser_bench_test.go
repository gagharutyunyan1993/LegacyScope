package rpgle

import (
	"strings"
	"testing"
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

func benchmarkParse(b *testing.B, text string) {
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for b.Loop() {
		Parse(sourceFile("a.rpgle"), text)
	}
}
