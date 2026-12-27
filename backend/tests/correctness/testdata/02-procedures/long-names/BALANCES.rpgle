**FREE
ctl-opt nomain;
dcl-proc calculateOutstandingBalanceOfCustomer export;
  dcl-pi *n packed(11:2);
    id int(10) const;
  end-pi;
  return 0;
end-proc;
