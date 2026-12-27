**FREE
dcl-f ORDERS disk(*ext)
  usage(*input : *update)
  keyed
  rename(ORDREC : ORDER)
  prefix(O_)
  ignore(OLDREC)
  infds(fileInfo)
  infsr(*pssr)
  commit
  usropn;
dcl-ds fileInfo qualified;
  status *status;
end-ds;
dcl-ds inputRow likerec(ORDER : *input);

open ORDERS;
read ORDER inputRow;
close ORDERS;
*inlr = *on;
