**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Lists the orders of one region.

dcl-pi *n;
  regionCode char(3) const;
end-pi;

dcl-s orderId int(10);
dcl-s clientName varchar(50);
dcl-s orderTotal packed(11:2);
dcl-s legacyTotal packed(11:2);

// Schema names, table aliases and a join. The cursor's access belongs here.
exec sql
  declare orderCursor cursor for
    select O.ORDER_ID, C.NAME, O.TOTAL
      from SALES.ORDERS O
      join SALES.CLIENTS C
        on C.CLIENT_ID = O.CLIENT_ID
      where O.REGION = :regionCode
      order by O.ORDER_DATE;

exec sql open orderCursor;
exec sql fetch next from orderCursor into :orderId, :clientName, :orderTotal;

dow sqlcode = 0;
  dsply clientName;
  exec sql fetch next from orderCursor into :orderId, :clientName, :orderTotal;
enddo;

exec sql close orderCursor;

readLegacyTotal();

*inlr = *on;
return;

// Delimited names that contain dots. The table "SALES.ORDERS" has no schema
// and is not the same as the table ORDERS in the schema SALES.
dcl-proc readLegacyTotal;
  exec sql
    select "NET.TOTAL" into :legacyTotal
      from "SALES.ORDERS"
      where REGION = :regionCode;
end-proc;
