**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Bank transfers. Another program with the same name is in LIBA.

dcl-pi *n;
  invoiceId int(10) const;
end-pi;

dsply 'Transfer created';

*inlr = *on;
return;
