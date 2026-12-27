**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Announces a printed invoice.

dcl-pi *n;
  orderId int(10) const;
end-pi;

dcl-s message varchar(50);

message = 'Invoice for order ' + %char(orderId);
dsply message;

*inlr = *on;
return;
