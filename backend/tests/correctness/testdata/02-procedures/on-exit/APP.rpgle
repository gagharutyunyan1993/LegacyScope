**FREE
dcl-pr releaseLock extpgm('UNLOCK') end-pr;
dcl-pr lock extpgm('LOCK') end-pr;
work();
*inlr = *on;

dcl-proc work;
  dcl-s failed ind;
  lock();
  return;

on-exit failed;
  if failed;
    releaseLock();
  endif;
end-proc;
