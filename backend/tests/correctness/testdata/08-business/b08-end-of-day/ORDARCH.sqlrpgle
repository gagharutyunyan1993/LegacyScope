**FREE
dcl-pi *n;
  day date const;
end-pi;
exec sql insert into ORDERS_ARCHIVE select * from ORDERS where CLOSED_ON < :day;
exec sql delete from ORDERS where CLOSED_ON < :day;
*inlr = *on;
