**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Card payments. Another program with the same name is in LIBB.

dcl-pi *n;
  invoiceId int(10) const;
end-pi;

chargeCard(invoiceId);

*inlr = *on;
return;

dcl-proc chargeCard;
  dcl-pi *n;
    invoiceId int(10) const;
  end-pi;

  dsply 'Card charged';
end-proc;
