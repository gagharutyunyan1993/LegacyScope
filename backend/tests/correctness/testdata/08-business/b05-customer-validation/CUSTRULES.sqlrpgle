**FREE
ctl-opt nomain;
dcl-proc isValidCustomer export;
  dcl-pi *n ind;
    customerId int(10) const;
  end-pi;
  return isActive(customerId)
      and not isBlacklisted(customerId);
end-proc;

dcl-proc isActive;
  dcl-pi *n ind;
    customerId int(10) const;
  end-pi;
  dcl-s status char(1);
  exec sql select STATUS into :status from CUSTOMERS where ID = :customerId;
  return status = 'A';
end-proc;

dcl-proc isBlacklisted;
  dcl-pi *n ind;
    customerId int(10) const;
  end-pi;
  dcl-s count int(10);
  exec sql
    select count(*) into :count
      from BLACKLIST b join CUSTOMERS c on b.TAX_NUMBER = c.TAX_NUMBER
     where c.ID = :customerId and b.VALID_TO >= current date;
  return count > 0;
end-proc;
