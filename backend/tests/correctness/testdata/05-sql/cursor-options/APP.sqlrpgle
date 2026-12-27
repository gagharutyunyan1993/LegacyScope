**FREE
exec sql declare c1 cursor with return for select A from TA;
exec sql declare c2 dynamic scroll cursor for select A from TB for fetch only;
exec sql declare c3 asensitive no scroll cursor without hold without return for select A from TC;
exec sql declare c4 sensitive static scroll cursor with rowset positioning for select A from TD;
exec sql declare c5 cursor with hold with return to client for select A from TE for update;
*inlr = *on;
