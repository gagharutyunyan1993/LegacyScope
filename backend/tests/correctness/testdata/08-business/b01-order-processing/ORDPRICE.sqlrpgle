**FREE
dcl-pi *n;
  orderId int(10) const;
end-pi;
dcl-s total packed(11:2);
exec sql
  select coalesce(sum(l.QUANTITY * i.PRICE), 0) into :total
    from ORDERLINES l
    join ITEMS i on i.CODE = l.ITEM_CODE
   where l.ORDER_ID = :orderId;
exec sql update ORDERS set TOTAL = :total where ID = :orderId;
*inlr = *on;
