**FREE
// RECHECK - checks orders again that are on hold because of the credit limit.
//
// The oldest hold comes first. An order that now fits is released: it gets the
// status APPROVED, and its hold is deleted. Its stock is already reserved.
ctl-opt dftactgrp(*no) actgrp(*caller) option(*srcstmt);

/copy orders.rpgleinc
/copy credit.rpgleinc

dcl-pi *n;
  releasedOrders int(10);
  heldOrders int(10);
  isComplete ind;
end-pi;

dcl-ds held qualified;
  orderId int(10);
  customerId int(10);
  amount packed(9:2);
end-ds;

dcl-s reason char(10) inz(HOLD_CREDIT);
dcl-s decision char(10);

exec sql set option commit = *chg, closqlcsr = *endactgrp;

// Every release is a transaction of its own, so the cursor must survive it.
exec sql
  declare creditHolds cursor with hold for
    select H.ORDER_ID, H.CUSTOMER_ID, O.AMOUNT
      from ORDER_HOLDS H
      join ORDERS O on O.ID = H.ORDER_ID
      where H.REASON = :reason
      order by H.HELD_AT
      for read only;

*inlr = *on;
releasedOrders = 0;
heldOrders = 0;

exec sql open creditHolds;
exec sql fetch next from creditHolds into :held;

dow sqlcode = 0;
  checkCredit(held.customerId : held.amount : decision);

  if decision = ORDER_APPROVED and releaseOrder(held.orderId);
    releasedOrders += 1;
  else;
    heldOrders += 1;
  endif;

  exec sql fetch next from creditHolds into :held;
enddo;

isComplete = (sqlcode = 100);
exec sql close creditHolds;
return;

// Approves an order and deletes its hold, or changes nothing.
dcl-proc releaseOrder;
  dcl-pi *n ind;
    id int(10) const;
  end-pi;

  dcl-s newStatus char(10) inz(ORDER_APPROVED);

  exec sql
    update ORDERS
      set STATUS = :newStatus
      where ID = :id;
  if sqlcode = 0;
    exec sql
      delete from ORDER_HOLDS
        where ORDER_ID = :id;
  endif;
  if sqlcode = 0;
    exec sql commit;
  endif;
  if sqlcode = 0;
    return *on;
  endif;

  exec sql rollback hold;
  return *off;
end-proc;
