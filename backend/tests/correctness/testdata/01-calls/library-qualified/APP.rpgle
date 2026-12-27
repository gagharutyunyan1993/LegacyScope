**FREE
dcl-c TAX_PROGRAM 'FINANCE/TAXCALC';
dcl-pr invoice extpgm('BILLING/INVOICE') end-pr;
dcl-pr payment extpgm('*LIBL/PAYMENT') end-pr;
dcl-pr calculateTax extpgm(TAX_PROGRAM) end-pr;

invoice();
payment();
calculateTax();
return;
