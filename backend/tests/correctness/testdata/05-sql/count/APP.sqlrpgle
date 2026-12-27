**FREE
dcl-s n int(10);
exec sql select count(*) into :n from ORDERS where STATUS = 'O';
exec sql select count(*), count(EMAIL) into :n, :n from CUSTOMERS;
*inlr = *on;
