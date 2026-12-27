**FREE
ctl-opt nomain;
/copy copybooks/inventory.rpgleinc

dcl-proc availableStock export;
  dcl-pi *n int(10);
    itemCode char(10) const;
  end-pi;
  dcl-s stock int(10);
  dcl-s reserved int(10);
  exec sql select ON_HAND into :stock from STOCK where ITEM_CODE = :itemCode;
  exec sql
    select coalesce(sum(QUANTITY), 0) into :reserved
      from RESERVATIONS
     where ITEM_CODE = :itemCode and RELEASED is null;
  return stock - reserved;
end-proc;

dcl-proc reserveStock export;
  dcl-pi *n ind;
    itemCode char(10) const;
    quantity int(10) const;
  end-pi;
  if availableStock(itemCode) < quantity;
    return *off;
  endif;
  exec sql insert into RESERVATIONS (ITEM_CODE, QUANTITY) values(:itemCode, :quantity);
  return *on;
end-proc;
