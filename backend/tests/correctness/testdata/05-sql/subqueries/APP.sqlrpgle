**FREE
dcl-s n int(10);
exec sql select ID into :n from ORDERS where CUSTOMER_ID in (select ID from CUSTOMERS);
exec sql delete from ORDERS o where not exists (select 1 from ORDERLINES l where l.ORDER_ID = o.ID);
exec sql select (select max(ID) from TB) into :n from TA;
exec sql select X into :n from (select ID as X from TC) as T;
exec sql update TD set A = (select B from TE where TE.ID = TD.ID);
exec sql delete from WORKTABLE where STATE = 1;
*inlr = *on;
