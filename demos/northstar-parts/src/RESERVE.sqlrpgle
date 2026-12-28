**FREE
// RESERVE - takes stock for an order.
//
// One statement checks and changes the stock, so two orders can never take the
// same parts. The caller ends the transaction.
ctl-opt dftactgrp(*no) actgrp(*caller) option(*srcstmt);

dcl-pi *n;
  sku char(15) const;
  quantity int(10) const;
  isReserved ind;
end-pi;

exec sql set option commit = *chg, closqlcsr = *endactgrp;

*inlr = *on;

exec sql
  update STOCK
    set AVAILABLE = AVAILABLE - :quantity
    where SKU = :sku
      and AVAILABLE >= :quantity;

// SQLCODE is 100 if the part is unknown or there is not enough of it.
isReserved = (sqlcode = 0);
return;
