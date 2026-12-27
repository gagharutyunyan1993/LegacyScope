**FREE
dcl-s id int(10);
exec sql
  update ACCOUNTS
     set BALANCE = BALANCE - FEE,
         STATUS = 'B',
         CHANGED = current date
   where ID = :id;
exec sql update ITEMS i set i.STOCK = coalesce(i.STOCK, 0) + :id where i.CODE = 'A';
*inlr = *on;
