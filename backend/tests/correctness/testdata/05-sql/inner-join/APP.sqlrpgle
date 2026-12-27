**FREE
dcl-s total packed(11:2);
dcl-s name varchar(50);
exec sql
  select c.NAME, l.QUANTITY * i.PRICE
    into :name, :total
    from ORDERLINES as l
    inner join ITEMS i on i.CODE = l.ITEM_CODE
    join CUSTOMERS as c on c.ID = l.CUSTOMER_ID
   where l.ORDER_ID = 1;
*inlr = *on;
