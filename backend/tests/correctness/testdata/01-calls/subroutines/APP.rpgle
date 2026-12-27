**FREE
dcl-pr writeLog extpgm('WRITELOG') end-pr;
exsr logStart;
process();
*inlr = *on;

begsr logStart;
  writeLog();
endsr;

begsr *pssr;
  writeLog();
endsr '*CANCL';

dcl-proc process;
  exsr done;

  begsr done;
    writeLog();
  endsr;
end-proc;
