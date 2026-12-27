**FREE
// INTENTIONALLY INVALID: this program cannot be compiled.
// Every problem must be reported, and analysis must continue after it.
ctl-opt dftactgrp(*no) actgrp(*new);

// Unsupported: SPECIAL device.
dcl-f TAPEOUT special(80) usage(*output) pgmname(TAPEWRT);

dcl-pr printInvoice extpgm('INVPRINT');
  invoiceId int(10) const;
end-pr;

dcl-s invoiceId int(10) inz(1);

// Invalid: the closing parenthesis is missing.
dcl-s invoiceTotal packed(9:2;

dcl-s isPaid ind inz(*off);

// Invalid: the closing parenthesis is missing.
invoiceId = (invoiceId + 1;

// Unsupported: MERGE.
exec sql
  merge into INVOICES I
    using INVOICE_IMPORT N
    on I.INVOICE_ID = N.INVOICE_ID
    when matched then update set TOTAL = N.TOTAL;

// Unsupported: subquery.
exec sql
  select INVOICE_ID into :invoiceId
    from INVOICES
    where TOTAL = (select max(TOTAL) from INVOICES);

// Valid: these statements must be found in spite of the problems above.
exec sql
  update INVOICES
    set STATUS = 'C'
    where INVOICE_ID = :invoiceId;

printInvoice(invoiceId);

*inlr = *on;
return;
