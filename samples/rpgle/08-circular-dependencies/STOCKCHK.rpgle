**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Checks the stock of an item and reorders it if necessary.

dcl-pr reorderItem extpgm('REORDER');
  itemCode char(10) const;
  quantity int(10) const;
end-pr;

dcl-pi *n;
  itemCode char(10) const;
end-pi;

reorderItem(itemCode : 100);

*inlr = *on;
return;
