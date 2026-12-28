**FREE
// ORDENTRY - manual order entry.
//
// Receives an order that a clerk has typed in, books it and shows the result.
ctl-opt dftactgrp(*no) actgrp(*new) option(*srcstmt);

/copy orders.rpgleinc

dcl-pi *n;
  orderId int(10) const;
  customerId int(10) const;
  sku char(15) const;
  quantity int(10) const;
  amount packed(9:2) const;
end-pi;

dcl-s result char(10);
dcl-s message char(52);

*inlr = *on;

bookOrder(orderId : customerId : sku : quantity : amount : result);

message = 'Order ' + %char(orderId) + ': ' + describe(result);
dsply message;
return;

// Translates a result for the clerk.
dcl-proc describe;
  dcl-pi *n varchar(30);
    code char(10) const;
  end-pi;

  select;
    when code = ORDER_APPROVED;
      return 'approved';
    when code = ORDER_ON_HOLD;
      return 'on hold, credit limit exceeded';
    when code = ORDER_DUPLICATE;
      return 'order number already exists';
    when code = ORDER_REJECTED;
      return 'check quantity and amount';
    when code = ORDER_NO_STOCK;
      return 'not enough stock';
    when code = ORDER_NO_ACCOUNT;
      return 'customer not found';
    other;
      return 'not booked, call support';
  endsl;
end-proc;
