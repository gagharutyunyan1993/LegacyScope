**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Records a payment and posts it to the ledger.

// LEDGER is in this project, but it is a COBOL program and is not analyzed.
dcl-pr postLedger extpgm('LEDGER');
  orderId int(10) const;
  amount packed(11:2) const;
end-pr;

dcl-pi *n;
  orderId int(10) const;
  amount packed(11:2) const;
end-pi;

if amount > 0;
  recordPayment(orderId : amount);
endif;

*inlr = *on;
return;

dcl-proc recordPayment;
  dcl-pi *n;
    orderId int(10) const;
    amount packed(11:2) const;
  end-pi;

  postLedger(orderId : amount);
end-proc;
