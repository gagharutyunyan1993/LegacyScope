**FREE
ctl-opt nomain;
dcl-proc findRows export;
  dcl-pi *n int(10) extproc('search') opdesc rtnparm;
    text char(50) const options(*varsize : *trim);
    dcl-parm select int(10) value;
  end-pi;
  if %parms() > %parmnum(select) and %addr(text) <> *null;
    return 0;
  endif;
  return 1;
end-proc;
