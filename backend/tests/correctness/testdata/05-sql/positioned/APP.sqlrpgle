**FREE
dcl-s id int(10);
exec sql
  declare c1 cursor for
    select ID from ORDERS where STATUS = 'O' for update of STATUS, CHANGED;
exec sql open c1;
exec sql fetch c1 into :id;
exec sql update ORDERS set STATUS = 'P' where current of c1;
exec sql delete from ORDERS where current of c1;
exec sql close c1;
*inlr = *on;
