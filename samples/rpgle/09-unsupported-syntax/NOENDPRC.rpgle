**FREE
// INTENTIONALLY INVALID: the first procedure has no END-PROC.
ctl-opt dftactgrp(*no) actgrp(*new);

startCheck();

*inlr = *on;
return;

dcl-proc startCheck;
  finishCheck();

// The previous procedure ends here.
dcl-proc finishCheck;
  dsply 'Check finished';
end-proc;
