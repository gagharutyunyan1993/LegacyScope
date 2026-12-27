**FREE
dcl-ds row extname('ORDERS') qualified end-ds;
exec sql select * into :row from ORDERS where ID = 1;
*inlr = *on;
