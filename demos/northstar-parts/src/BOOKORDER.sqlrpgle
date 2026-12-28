**FREE
// BOOKORDER - registers an order and decides what happens to it.
//
// One order is one transaction: either the order, its stock and its hold are
// stored together, or nothing is. ORDENTRY and EDI850 use this program.
ctl-opt dftactgrp(*no) actgrp(*caller) option(*srcstmt);

/copy orders.rpgleinc
/copy credit.rpgleinc

dcl-pi *n;
  orderId int(10) const;
  customerId int(10) const;
  sku char(15) const;
  quantity int(10) const;
  amount packed(9:2) const;
  result char(10);
end-pi;

dcl-c DUPLICATE_KEY -803;

dcl-s status char(10);
dcl-s isReserved ind;
dcl-s isBooked ind;

exec sql set option commit = *chg, closqlcsr = *endactgrp;

*inlr = *on;

if quantity <= 0 or amount <= 0;
  result = ORDER_REJECTED;
  return;
endif;

// The credit decision below replaces this status before the commit.
status = ORDER_ON_HOLD;
exec sql
  insert into ORDERS
      (ID, CUSTOMER_ID, SKU, QUANTITY, AMOUNT, STATUS)
    values (:orderId, :customerId, :sku, :quantity, :amount, :status);
if sqlcode = DUPLICATE_KEY;
  result = ORDER_DUPLICATE;
  return;
elseif sqlcode < 0;
  result = ORDER_ERROR;
  return;
endif;

// An order on hold keeps its stock, so RECHECK can release it at any time.
reserveStock(sku : quantity : isReserved);
if not isReserved;
  exec sql rollback hold;
  result = ORDER_NO_STOCK;
  return;
endif;

checkCredit(customerId : amount : status);

isBooked = *off;
if status = ORDER_APPROVED;
  isBooked = *on;
elseif status = ORDER_ON_HOLD;
  holdOrder(orderId : customerId : HOLD_CREDIT : isBooked);
endif;

if isBooked;
  isBooked = saveStatus(status);
endif;
if isBooked;
  exec sql commit;
  isBooked = (sqlcode = 0);
endif;

if not isBooked;
  exec sql rollback hold;
  if status = ORDER_APPROVED or status = ORDER_ON_HOLD;
    status = ORDER_ERROR;
  endif;
endif;

result = status;
return;

dcl-proc saveStatus;
  dcl-pi *n ind;
    newStatus char(10) const;
  end-pi;

  exec sql
    update ORDERS
      set STATUS = :newStatus
      where ID = :orderId;
  return (sqlcode = 0);
end-proc;
