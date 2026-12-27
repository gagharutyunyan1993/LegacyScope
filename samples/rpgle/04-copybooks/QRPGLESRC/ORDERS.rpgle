**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Prices an order. All prototypes come from copybooks.

// Member form, fully free-form copybook.
/copy QRPGLEREF,CUSTPR
// Path form. This copybook includes another one.
/include copybooks/pricing.rpgleinc
// Member form, column-limited copybook that includes another one.
/copy QRPGLEREF,TAXPR
// Intentionally missing.
/copy QRPGLEREF,SHIPPR
// This file exists, but its language is not supported.
/copy legacy/rates.rpg

dcl-pi *n;
  customerId int(10) const;
  orderAmount packed(11:2) const;
end-pi;

dcl-s taxAmount packed(11:2);

getCustomer(customerId);
getPrice(customerId : orderAmount);
calcTax(orderAmount : taxAmount);
roundTotal(taxAmount);

*inlr = *on;
return;
