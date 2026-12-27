**FREE
dcl-s n int(10);
exec sql
  select DATE, TYPE, o.TEXT, NAME, OCTETS into :n, :n, :n, :n, :n
    from ORDERS o
   where TIME > '10:00' and ISO = 'DE' and STATUS = 'A' and FIRST = 1;
exec sql update ORDERS set DATE = '2025-01-31', TYPE = 'B' where CODE = 1;
*inlr = *on;
