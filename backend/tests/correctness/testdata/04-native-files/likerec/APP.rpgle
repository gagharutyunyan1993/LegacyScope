**FREE
dcl-f ITEMS usage(*update) keyed;
dcl-ds item likerec(ITEMREC : *all);
dcl-ds saved likeds(item) dim(10);
dcl-ds *n;
  code char(10);
end-ds;
dcl-ds area dtaara('QGPL/NEXTNO') len(10) end-ds;

chain code ITEMS item;
saved(1) = item;
saved(2).ITEM_ID = item.ITEM_ID;
*inlr = *on;
