**FREE
dcl-pr readNext extpgm('READNEXT') end-pr;
dcl-pr logError extpgm('LOGERROR') end-pr;
dcl-pr retry extpgm('RETRY') end-pr;
dcl-pr notify extpgm('NOTIFY') end-pr;
dcl-pr finish extpgm('FINISH') end-pr;
dcl-s i int(10);
dcl-s state char(1);

monitor;
  readNext();
on-error 1211 : 1218;
  retry();
on-error *all;
  logError();
endmon;

dow hasMore();
  for i = 1 to pageSize();
    select;
      when state = 'A';
        notify();
      when isFinal(state);
        finish();
      other;
        logError();
    endsl;
  endfor;
enddo;

if state = 'X' and not hasMore();
  retry();
elseif isFinal(state);
  finish();
else;
  dou not hasMore();
    readNext();
  enddo;
endif;
*inlr = *on;

dcl-proc hasMore;
  dcl-pi *n ind end-pi;
  return *off;
end-proc;

dcl-proc isFinal;
  dcl-pi *n ind;
    state char(1) const;
  end-pi;
  return state = 'F';
end-proc;

dcl-proc pageSize;
  dcl-pi *n int(10) end-pi;
  return 20;
end-proc;
