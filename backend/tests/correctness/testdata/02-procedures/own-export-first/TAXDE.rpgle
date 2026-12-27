**FREE
dcl-pr calcTax packed(9:2) end-pr;
dcl-s tax packed(9:2);
tax = calcTax();
*inlr = *on;

dcl-proc calcTax export;
  dcl-pi *n packed(9:2) end-pi;
  return 19;
end-proc;
