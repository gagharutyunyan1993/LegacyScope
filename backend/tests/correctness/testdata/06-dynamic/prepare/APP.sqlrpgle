**FREE
dcl-s text varchar(500);
dcl-s id int(10);
text = 'select ID from ORDERS where STATUS = ?';
exec sql prepare s1 from :text;
exec sql declare c1 cursor for s1;
exec sql open c1 using :id;
exec sql fetch c1 into :id;
exec sql close c1;
exec sql prepare s2 from 'delete from ORDERS where ID = ?';
exec sql execute s2 using :id;
exec sql delete from WORKTABLE;
*inlr = *on;
