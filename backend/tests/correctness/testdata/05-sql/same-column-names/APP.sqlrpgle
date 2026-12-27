**FREE
dcl-s n int(10);
exec sql
  select o.STATUS, INVOICES.STATUS into :n, :n
    from ORDERS o, INVOICES
   where o.ID = INVOICES.ORDER_ID
     and INVOICES.ID = 5
     and o.AMOUNT > 0;
*inlr = *on;
