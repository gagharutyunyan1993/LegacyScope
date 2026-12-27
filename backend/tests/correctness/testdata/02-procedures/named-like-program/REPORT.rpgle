**FREE
dcl-pr invoiceProgram extpgm('INVOICE') end-pr;
report();
invoice();
invoiceProgram();
*inlr = *on;

dcl-proc report;
  return;
end-proc;

dcl-proc invoice;
  report();
end-proc;
