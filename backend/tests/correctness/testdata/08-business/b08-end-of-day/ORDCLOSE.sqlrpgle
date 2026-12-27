**FREE
dcl-pi *n;
  day date const;
end-pi;
exec sql update ORDERS set STATUS = 'CLOSED' where DELIVERED_ON <= :day and STATUS = 'DELIVERED';
*inlr = *on;
