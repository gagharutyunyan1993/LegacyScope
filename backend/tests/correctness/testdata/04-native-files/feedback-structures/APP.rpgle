**FREE
dcl-ds pgm_stat psds;
  status *status;
  routine *routine;
  library char(10) pos(81);
end-ds;
dcl-f ORDERDSP workstn infds(fileInfo);
dcl-ds fileInfo qualified;
  opcode *opcode;
  msgid char(7) pos(46);
end-ds;
dcl-pr writeLog extpgm('WRITELOG') end-pr;

if status <> 0;
  writeLog();
endif;
*inlr = *on;
