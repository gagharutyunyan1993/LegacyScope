**FREE
dcl-pr writeLog extpgm('WRITELOG') end-pr;
dcl-s total packed(11:2);

total = orderTotal(1);
*inlr = *on;

dcl-proc orderTotal;
  dcl-pi *n packed(11:2);
    id int(10) const;
  end-pi;
  dcl-s total packed(11:2);
  total = lineTotal(id : 1) + lineTotal(id : 2);
  writeLog();
  return total;
end-proc;

dcl-proc lineTotal;
  dcl-pi *n packed(11:2);
    id int(10) const;
    line int(10) const;
  end-pi;
  return id * line;
end-proc;
