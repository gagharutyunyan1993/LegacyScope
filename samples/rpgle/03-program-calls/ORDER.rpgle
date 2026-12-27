**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Processes an order by calling other programs.

// Without a name, EXTPGM uses the upper-case name of the prototype.
dcl-pr payment extpgm;
  orderId int(10) const;
  amount packed(11:2) const;
end-pr;

// The library is ignored when the program is looked up.
dcl-pr printInvoice extpgm('BILLING/INVOICE');
  orderId int(10) const;
end-pr;

// The source of STOCKRSV is not in this project.
dcl-pr reserveStock extpgm('STOCKRSV');
  orderId int(10) const;
end-pr;

// Never called, so it creates no dependency.
dcl-pr notifySales extpgm('NOTIFY');
  orderId int(10) const;
end-pr;

dcl-pi *n;
  orderId int(10) const;
  orderTotal packed(11:2) const;
end-pi;

dcl-s deposit packed(11:2);

reserveStock(orderId);

// Two calls of one program are two dependencies.
deposit = orderTotal / 2;
payment(orderId : deposit);
callp payment(orderId : orderTotal - deposit);

printInvoice(orderId);

*inlr = *on;
return;
