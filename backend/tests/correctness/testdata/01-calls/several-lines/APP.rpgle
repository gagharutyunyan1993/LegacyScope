**FREE
dcl-pr hasStock extpgm('HASSTOCK') end-pr;
dcl-pr reserve extpgm('RESERVE');
  item char(10) const;
  quantity int(10) const;
end-pr;

reserve(
  // the item
  'A-100' :
  quantityOf('A-100')   // the number of pieces
);

if quantityOf('A') > 0
    and quantityOf('B')
        > 0;
  hasStock(
  );
endif;
*inlr = *on;

dcl-proc quantityOf;
  dcl-pi *n int(10);
    item char(10) const;
  end-pi;
  return 1;
end-proc;
