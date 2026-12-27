**FREE
ctl-opt main(runEndOfDay);
/copy copybooks/steps.rpgleinc

dcl-proc runEndOfDay;
  dcl-pi *n extpgm('EODRUN');
    day date const;
  end-pi;
  if not isWorkday(day);
    return;
  endif;
  closeOrders(day);
  archiveOrders(day);
  bookInterest();
  printStatistics();

on-exit;
  exec sql insert into BATCHLOG (STEP, FINISHED) values('EOD', current timestamp);
end-proc;

dcl-proc isWorkday;
  dcl-pi *n ind;
    day date const;
  end-pi;
  dcl-s count int(10);
  exec sql select count(*) into :count from HOLIDAYS where HOLIDAY = :day;
  return count = 0;
end-proc;
