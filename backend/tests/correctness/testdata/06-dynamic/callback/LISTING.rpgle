**FREE
dcl-pr sortRows extpgm('SORTROWS');
  compare pointer(*proc) const;
end-pr;
dcl-pr compareRows int(10);
  a pointer value;
  b pointer value;
end-pr;
sortRows(%paddr(compareRows));
*inlr = *on;
