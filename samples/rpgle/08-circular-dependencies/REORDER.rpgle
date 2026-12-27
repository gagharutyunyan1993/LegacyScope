**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Reorders an item and its parts, then allocates the item again.

dcl-pr allocateOrder extpgm('ORDALLOC');
  itemCode char(10) const;
end-pr;

dcl-pi *n;
  itemCode char(10) const;
  quantity int(10) const;
end-pi;

orderParts(3);
allocateOrder(itemCode);

*inlr = *on;
return;

// A recursive procedure.
dcl-proc orderParts;
  dcl-pi *n;
    level int(10) const;
  end-pi;

  if level > 0;
    orderParts(level - 1);
  endif;
end-proc;
