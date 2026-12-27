**FREE
ctl-opt nomain;
dcl-proc calculateTax export;
  dcl-pi *n packed(11:2);
    amount packed(11:2) const;
    country char(2) const;
  end-pi;
  dcl-s rate packed(5:2);
  exec sql select RATE into :rate from TAXRATES where COUNTRY = :country;
  return amount * rate / 100;
end-proc;
