**FREE
/copy copybooks/orders.rpgleinc
dcl-pi *n;
  customerId int(10) const;
  channel char(3) const;
end-pi;
dcl-s orderId int(10);
dcl-s isValid ind;

checkCustomer(customerId : isValid);
if not isValid;
  return;
endif;

orderId = nextOrderId();
exec sql
  insert into ORDERS (ID, CUSTOMER_ID, STATUS, CREATED_AT)
  values(:orderId, :customerId, 'NEW', current timestamp);
priceOrder(orderId);
*inlr = *on;

dcl-proc nextOrderId;
  dcl-pi *n int(10) end-pi;
  dcl-s id int(10);
  exec sql select max(ID) + 1 into :id from ORDERS;
  return id;
end-proc;
