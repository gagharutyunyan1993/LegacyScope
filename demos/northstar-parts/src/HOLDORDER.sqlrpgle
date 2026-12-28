**FREE
// HOLDORDER - puts an order on hold.
//
// The caller has registered the order and ends the transaction.
ctl-opt dftactgrp(*no) actgrp(*caller) option(*srcstmt);

dcl-pi *n;
  orderId int(10) const;
  customerId int(10) const;
  reason char(10) const;
  isHeld ind;
end-pi;

exec sql set option commit = *chg, closqlcsr = *endactgrp;

*inlr = *on;

exec sql
  insert into ORDER_HOLDS
      (ORDER_ID, CUSTOMER_ID, REASON, HELD_AT)
    values (:orderId, :customerId, :reason, current timestamp);

isHeld = (sqlcode = 0);
return;
