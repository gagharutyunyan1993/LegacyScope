**FREE
dcl-pi *n;
  orderId int(10) const;
end-pi;
dcl-ds address extname('ADDRESSES') qualified end-ds;
exec sql
  select a.* into :address
    from ADDRESSES a join ORDERS o on o.SHIP_TO = a.ID
   where o.ID = :orderId;
return;
