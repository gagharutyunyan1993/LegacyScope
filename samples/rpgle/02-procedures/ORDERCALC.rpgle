**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Calculates an order total with local, exported and missing procedures.

// Prototype of a local procedure. This is not a duplicate declaration.
dcl-pr lineTotal packed(11:2);
  quantity int(10) const;
  unitPrice packed(9:2) const;
end-pr;

// Exported by the TAXLIB module under its default, upper-case name.
dcl-pr calcTax packed(11:2);
  netAmount packed(11:2) const;
end-pr;

// Exported by the TAXLIB module under a mixed-case name.
dcl-pr roundAmount packed(11:2) extproc('roundAmount');
  amount packed(11:2) const;
end-pr;

// Not defined in this project.
dcl-pr sendInvoiceMail extproc('sendInvoiceMail');
  orderTotal packed(11:2) const;
end-pr;

dcl-pi *n;
  orderQuantity int(10) const;
  itemPrice packed(9:2) const;
end-pi;

dcl-s netTotal packed(11:2);
dcl-s grossTotal packed(11:2);

netTotal = lineTotal(orderQuantity : itemPrice);

// Two calls in one statement.
grossTotal = roundAmount(netTotal + calcTax(netTotal));

callp sendInvoiceMail(grossTotal);
logTotal();

*inlr = *on;
return;

dcl-proc lineTotal;
  dcl-pi *n packed(11:2);
    quantity int(10) const;
    unitPrice packed(9:2) const;
  end-pi;

  return quantity * unitPrice;
end-proc;

dcl-proc logTotal;
  dcl-s message varchar(50);

  message = 'Order total: ' + %char(grossTotal);
  dsply message;
end-proc;
