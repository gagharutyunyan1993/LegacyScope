**FREE
dcl-s n int(10);
dcl-s skip int(10);
exec sql select ID into :n from TA order by CREATED fetch first 1 row only with ur;
exec sql declare c1 cursor for select ID from TB offset :skip rows fetch next 10 rows only for read only;
exec sql declare c2 cursor for select ID from TC limit 10 offset 5;
exec sql declare c3 cursor for select ID from TD optimize for 20 rows with rs use and keep exclusive locks;
exec sql delete from TE where ID = 1 with nc;
*inlr = *on;
