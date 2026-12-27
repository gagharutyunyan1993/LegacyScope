**FREE
dcl-s id int(10);
dcl-s total packed(11:2);
exec sql
  declare openOrders insensitive scroll cursor with hold for
    select ID, TOTAL from ORDERS
     where STATUS = 'O'
     order by CREATED desc
       for read only;
exec sql open openOrders;
exec sql fetch next from openOrders into :id, :total;
dow sqlcode = 0;
  exec sql fetch openOrders into :id, :total;
enddo;
exec sql close openOrders;
*inlr = *on;
