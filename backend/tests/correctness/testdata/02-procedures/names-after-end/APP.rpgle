**FREE
dcl-pr writeLog extpgm('WRITELOG');
  text varchar(100) const;
end-pr writeLog;
dcl-ds row qualified;
  id int(10);
end-ds row;
work(row.id);
*inlr = *on;

dcl-proc work;
  dcl-pi work;
    id int(10) const;
  end-pi work;
  writeLog(%char(id));
end-proc work;

dcl-proc unused;
  writeLog('never');
end-proc unused;
