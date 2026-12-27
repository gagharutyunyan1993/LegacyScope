**FREE
dcl-c INVOICE_PROGRAM 'INVPRINT';
dcl-c LEDGER_PROGRAM const('LEDGUPD');
dcl-pr printInvoice extpgm(INVOICE_PROGRAM) end-pr;
dcl-pr updateLedger extpgm(LEDGER_PROGRAM) end-pr;
dcl-pr closeday extpgm end-pr;
dcl-pr archive extpgm('ARCHIVE') end-pr;

printInvoice();
updateLedger();
closeDay();
archive();
*inlr = *on;
