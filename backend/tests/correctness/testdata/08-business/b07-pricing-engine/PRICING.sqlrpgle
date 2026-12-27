**FREE
ctl-opt nomain;
dcl-c MAX_DISCOUNT 30;

dcl-proc getPrice export;
  dcl-pi *n packed(11:2) extproc(*dclcase);
    itemCode char(10) const;
    customerId int(10) const;
  end-pi;
  dcl-s price packed(11:2);
  dcl-s groupId int(10);
  exec sql select PRICE, GROUP_ID into :price, :groupId from ITEMS where CODE = :itemCode;
  price = price * (100 - groupDiscount(groupId)) / 100;
  return %dech(price - customerDiscount(customerId : price) : 11 : 2);
end-proc;

dcl-proc groupDiscount;
  dcl-pi *n packed(5:2);
    groupId int(10) const;
  end-pi;
  dcl-s discount packed(5:2);
  dcl-s parent int(10);
  exec sql select DISCOUNT, PARENT_ID into :discount, :parent from ITEMGROUPS where ID = :groupId;
  if discount = 0 and parent <> 0;
    return groupDiscount(parent);
  endif;
  return limit(discount);
end-proc;

dcl-proc customerDiscount;
  dcl-pi *n packed(11:2);
    customerId int(10) const;
    price packed(11:2) const;
  end-pi;
  dcl-s percent packed(5:2);
  exec sql
    select max(PERCENT) into :percent
      from CUSTOMERS c
      join DISCOUNTS d on d.CLASS = c.CLASS
     where c.ID = :customerId;
  return price * limit(percent) / 100;
end-proc;

dcl-proc limit;
  dcl-pi *n packed(5:2);
    value packed(5:2) const;
  end-pi;
  if value > MAX_DISCOUNT;
    return MAX_DISCOUNT;
  endif;
  return value;
end-proc;
