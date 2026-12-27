**FREE
ctl-opt main(run) dftactgrp(*no);
dcl-pr archive extpgm('ARCHIVE') end-pr;

dcl-proc run;
  dcl-pi *n extpgm('NIGHTRUN');
    mode char(1) const;
  end-pi;
  if mode = 'A';
    archive();
  endif;
  cleanUp();
end-proc;

dcl-proc cleanUp;
  return;
end-proc;
