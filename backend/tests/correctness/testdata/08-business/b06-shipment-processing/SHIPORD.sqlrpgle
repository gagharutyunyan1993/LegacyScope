**FREE
dcl-pi *n;
  orderId int(10) const;
end-pi;
dcl-s carrierProgram char(10);
dcl-s weight packed(9:3);
dcl-pr callCarrier extpgm(carrierProgram);
  orderId int(10) const;
end-pr;
dcl-pr printLabel extpgm('SHPLABEL');
  orderId int(10) const;
end-pr;

weight = totalWeight(orderId);
exec sql
  select c.PROGRAM into :carrierProgram
    from CARRIERS c
   where :weight between c.WEIGHT_FROM and c.WEIGHT_TO
   order by c.PRIORITY
   fetch first row only;
callCarrier(orderId);
printLabel(orderId);
exec sql insert into SHIPMENTS (ORDER_ID, WEIGHT, SHIPPED_AT) values(:orderId, :weight, current timestamp);
*inlr = *on;

dcl-proc totalWeight;
  dcl-pi *n packed(9:3);
    orderId int(10) const;
  end-pi;
  dcl-s result packed(9:3);
  exec sql
    select sum(i.WEIGHT * l.QUANTITY) into :result
      from ORDERLINES l, ITEMS i
     where l.ITEM_CODE = i.CODE and l.ORDER_ID = :orderId;
  return result;
end-proc;
