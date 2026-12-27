**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Called by BATCHRUN through a named constant.

dsply 'Nightly report finished';

*inlr = *on;
return;
