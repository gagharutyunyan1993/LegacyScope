**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// An independent program. Only the skipped program PAYROLL includes it,
// so it must stay a program source.

dcl-s bonusAmount packed(9:2) inz(100);

bonusAmount += 50;

*inlr = *on;
return;
