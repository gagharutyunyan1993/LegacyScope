**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Called by ORDERS through a prototype in the CUSTPR copybook.

dcl-pi *n;
  customerId int(10) const;
end-pi;

*inlr = *on;
return;
