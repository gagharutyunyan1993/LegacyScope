**FREE
exec sql
  insert into ORDERHIST (ID, TOTAL)
    select ORDER_ID, AMOUNT from ORDERS where STATUS = 'D';
exec sql insert into BACKUP select * from ITEMS;
*inlr = *on;
