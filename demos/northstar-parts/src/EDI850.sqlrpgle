**FREE
// EDI850 - books the purchase orders (EDI 850) that wait in EDI_STAGE.
//
// The EDI translator has already split the messages into columns. A message is
// deleted when its order is registered. All others stay for the next run.
ctl-opt dftactgrp(*no) actgrp(*caller) option(*srcstmt);

/copy orders.rpgleinc

dcl-pi *n;
  bookedOrders int(10);
  failedOrders int(10);
  isComplete ind;
end-pi;

dcl-ds staged qualified;
  messageId char(20);
  orderId int(10);
  customerId int(10);
  sku char(15);
  quantity int(10);
  amount packed(9:2);
end-ds;

dcl-s result char(10);

exec sql set option commit = *chg, closqlcsr = *endactgrp;

// BOOKORDER ends a transaction for every order, so the cursor must survive it.
exec sql
  declare stagedOrders cursor with hold for
    select MESSAGE_ID, ORDER_ID, CUSTOMER_ID, SKU, QUANTITY, AMOUNT
      from EDI_STAGE
      order by MESSAGE_ID
      for read only;

*inlr = *on;
bookedOrders = 0;
failedOrders = 0;

exec sql open stagedOrders;
exec sql fetch next from stagedOrders into :staged;

dow sqlcode = 0;
  bookOrder(staged.orderId : staged.customerId : staged.sku
    : staged.quantity : staged.amount : result);

  // A duplicate was booked by an earlier run that ended before the deletion.
  if result = ORDER_APPROVED or result = ORDER_ON_HOLD
      or result = ORDER_DUPLICATE;
    removeMessage(staged.messageId);
    bookedOrders += 1;
  else;
    failedOrders += 1;
  endif;

  exec sql fetch next from stagedOrders into :staged;
enddo;

isComplete = (sqlcode = 100);
exec sql close stagedOrders;
return;

dcl-proc removeMessage;
  dcl-pi *n;
    id char(20) const;
  end-pi;

  exec sql
    delete from EDI_STAGE
      where MESSAGE_ID = :id;
  exec sql commit;
end-proc;
