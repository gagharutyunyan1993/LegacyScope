**FREE
dcl-ds rows qualified dim(100);
  id int(10);
end-ds;
dcl-s size int(10) inz(100);
exec sql declare c1 cursor for select ID from ORDERS;
exec sql open c1;
exec sql fetch next from c1 for :size rows into :rows;
exec sql get diagnostics :size = ROW_COUNT;
exec sql insert into WORKORDERS (ID) :size rows values(:rows);
exec sql close c1;
*inlr = *on;
