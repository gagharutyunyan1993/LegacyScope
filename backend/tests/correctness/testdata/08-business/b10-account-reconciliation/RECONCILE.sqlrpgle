**FREE
/copy copybooks/reconcile.rpgleinc
dcl-s difference packed(13:2);
dcl-s account char(20);
exec sql
  declare differences cursor for
    select l.ACCOUNT, l.AMOUNT - b.AMOUNT
      from LEDGER.TRANSACTIONS l
      full outer join BANK.TRANSACTIONS b
        on b.ACCOUNT = l.ACCOUNT and b.REFERENCE = l.REFERENCE
     where l.AMOUNT <> b.AMOUNT;
exec sql open differences;
exec sql fetch differences into :account, :difference;
dow sqlcode = 0;
  report(account : difference);
  exec sql fetch differences into :account, :difference;
enddo;
*inlr = *on;
