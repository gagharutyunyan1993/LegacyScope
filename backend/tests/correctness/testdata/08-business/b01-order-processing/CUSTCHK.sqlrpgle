**FREE
dcl-pi *n;
  customerId int(10) const;
  isValid ind;
end-pi;
dcl-s status char(1);
exec sql select STATUS into :status from CUSTOMERS where ID = :customerId;
isValid = (sqlcode = 0 and status = 'A');
*inlr = *on;
