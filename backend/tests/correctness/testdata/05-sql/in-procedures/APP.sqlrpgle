**FREE
openAll();
closeOrder(1);
*inlr = *on;

dcl-proc openAll;
  exec sql declare c1 cursor for select ID from ORDERS;
  exec sql open c1;
end-proc;

dcl-proc closeOrder;
  dcl-pi *n;
    id int(10) const;
  end-pi;
  exec sql update ORDERS set STATUS = 'C' where ID = :id;
end-proc;
