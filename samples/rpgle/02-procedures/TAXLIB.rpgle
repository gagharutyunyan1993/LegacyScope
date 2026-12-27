**FREE
ctl-opt nomain;

// Module with exported tax procedures.

dcl-c TAX_RATE 0.2;

dcl-proc calcTax export;
  dcl-pi *n packed(11:2);
    netAmount packed(11:2) const;
  end-pi;

  return roundAmount(netAmount * TAX_RATE);
end-proc;

dcl-proc roundAmount export;
  dcl-pi *n packed(11:2) extproc('roundAmount');
    amount packed(11:2) const;
  end-pi;

  return %dech(amount : 11 : 2);
end-proc;
