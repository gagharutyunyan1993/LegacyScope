**FREE
dcl-c MAX_ROWS 10;
dcl-pr search int(10) extproc('search') opdesc rtnparm;
  *n char(50) const options(*varsize : *trim);
  dcl-parm select int(10) value;
  rows likeds(row_t) dim(MAX_ROWS) options(*nopass : *omit);
  handler pointer(*proc) value options(*nopass);
end-pr;
dcl-ds row_t qualified template;
  id int(10) inz(%size(row_t));
end-ds;
dcl-s found int(10);
found = search('x' : 1 : *omit);
*inlr = *on;
