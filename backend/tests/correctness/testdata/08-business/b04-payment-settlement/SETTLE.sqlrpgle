**FREE
/copy copybooks/payment.rpgleinc
dcl-pi *n;
  paymentId int(10) const;
end-pi;
dcl-s amount packed(11:2);
dcl-s account char(20);

exec sql select AMOUNT, ACCOUNT_ID into :amount, :account from PAYMENTS where ID = :paymentId;
exec sql update ACCOUNTS set BALANCE = BALANCE - :amount where ID = :account and BLOCKED = 'N';
if sqlcode <> 0;
  exec sql rollback;
  logError('SETTLE' : 'No account ' + account);
  return;
endif;
sendToBank(paymentId);
exec sql update PAYMENTS set STATE = 'DONE', SETTLED_AT = current timestamp where ID = :paymentId;
exec sql commit;
return;
