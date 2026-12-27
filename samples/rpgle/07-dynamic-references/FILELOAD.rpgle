**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Reads a file whose run-time name is a parameter.

dcl-f INBOUND usage(*input) extfile(inboundFile) usropn;

dcl-pi *n;
  inboundFile char(21) const;
end-pi;

open INBOUND;
read INBOUND;
close INBOUND;

*inlr = *on;
return;
