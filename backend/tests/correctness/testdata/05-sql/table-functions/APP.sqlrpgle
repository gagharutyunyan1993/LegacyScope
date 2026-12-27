**FREE
dcl-s n int(10);
exec sql select JOB_NAME into :n from table(QSYS2.ACTIVE_JOB_INFO()) as j;
exec sql select X into :n from json_table(:n, '$' columns(X integer path '$.x')) as t;
exec sql select A into :n from (values(1), (2)) as v (A);
exec sql select json_object('id' value ID) into :n from ORDERS;
exec sql values(select count(*) from ORDERS) into :n;
exec sql select A into :n from ITEMS;
*inlr = *on;
