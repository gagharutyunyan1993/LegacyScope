**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Shows a customer on a display and prints a summary.

// A plain database file. DISK is the default device.
dcl-f CUSTOMERS usage(*input) keyed;

// Displays and printers are not database tables.
dcl-f CUSTDSP workstn;
dcl-f CUSTPRT printer;

dcl-pi *n;
  customerId int(10) const;
end-pi;

// CHAIN is an operation code, not a call.
chain (customerId) CUSTOMERS;

if %found(CUSTOMERS);
  exfmt CUSTSCR;
  write CUSTLINE;
endif;

*inlr = *on;
return;
