**FREE
exec sql update ITEMS set STOCK = 0 where CODE = 'A';
exec sql
  merge into STOCK s
    using (values('A', 5)) as n (ITEM, QUANTITY)
       on s.ITEM = n.ITEM
    when matched then update set QUANTITY = s.QUANTITY + n.QUANTITY
    when not matched then insert (ITEM, QUANTITY) values(n.ITEM, n.QUANTITY);
exec sql delete from REQUESTS;
*inlr = *on;
