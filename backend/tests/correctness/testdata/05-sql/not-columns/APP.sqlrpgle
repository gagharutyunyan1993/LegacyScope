**FREE
dcl-s n int(10);
exec sql insert into LOG (ID, TENANT) values(1, CURRENT_TENANT);
exec sql select RRN(o) into :n from ORDERS o where o.TENANT = 1;
*inlr = *on;
