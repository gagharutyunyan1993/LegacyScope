**FREE
/copy copybooks/payment.rpgleinc
dcl-s paymentId int(10);
exec sql declare openPayments cursor for select ID from PAYMENTS where STATE = 'OPEN' order by DUE_DATE;
exec sql open openPayments;
dou sqlcode <> 0;
  exec sql fetch openPayments into :paymentId;
  if sqlcode = 0;
    monitor;
      settle(paymentId);
    on-error;
      logError('PAYRUN' : %char(paymentId));
    endmon;
  endif;
enddo;
*inlr = *on;
