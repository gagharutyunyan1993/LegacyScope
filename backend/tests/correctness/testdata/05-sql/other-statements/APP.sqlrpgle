**FREE
dcl-s id int(10);
exec sql call CLOSE_DAY(:id);
exec sql truncate table WORKTABLE;
exec sql declare global temporary table SESSION.TEMP (ID integer) with replace;
exec sql create table QTEMP.LIST as (select * from ORDERS) with data;
exec sql lock table ORDERS in exclusive mode;
exec sql drop table QTEMP.LIST;
exec sql select ID into :id from REMOTE.SALES.ORDERS;
exec sql select ID into :id from TA join TB using (ID);
exec sql delete from REQUESTS;
*inlr = *on;
