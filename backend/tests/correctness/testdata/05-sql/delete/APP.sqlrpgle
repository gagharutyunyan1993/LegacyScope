**FREE
exec sql delete from ORDERS where STATUS = 'X' and CREATED < current date - 1 year;
exec sql delete from ORDERLINES l where l.ORDER_ID = 5;
exec sql delete from WORKTABLE;
*inlr = *on;
