**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Allocates stock to an order. ORDALLOC, STOCKCHK and REORDER call each other.

// These two copybooks include each other.
/copy copybooks/customer.rpgleinc

dcl-pr checkStock extpgm('STOCKCHK');
  itemCode char(10) const;
end-pr;

dcl-pi *n;
  itemCode char(10) const;
end-pi;

checkStock(itemCode);

*inlr = *on;
return;
