**FREE
dcl-s n int(10);
exec sql select ORDERS.ID into :n from SALES.ORDERS where SALES.ORDERS.STATE = 'A';
exec sql delete from HISTORY/ORDERS where ID = 1;
*inlr = *on;
