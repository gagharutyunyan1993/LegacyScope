**FREE
ctl-opt nomain;
/include copybooks/edi.rpgleinc
dcl-proc validate export;
  dcl-pi *n ind;
    header likeds(ediHeader_t) const;
    reason varchar(100);
  end-pi;
  dcl-s count int(10);
  exec sql select count(*) into :count from PARTNERS where CODE = :header.partner and ACTIVE = 'Y';
  if count = 0;
    reason = 'Unknown partner';
    return *off;
  endif;
  exec sql select count(*) into :count from ORDERS where EXTERNAL_NUMBER = :header.orderNumber;
  return count = 0;
end-proc;
