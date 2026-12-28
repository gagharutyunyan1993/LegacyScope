**FREE
// CREDITCHK - decides whether a customer may buy on credit.
//
//   available credit = credit limit - current balance
//   amount <= available credit: approved, otherwise on hold
ctl-opt dftactgrp(*no) actgrp(*caller) option(*srcstmt);

/copy orders.rpgleinc

dcl-pi *n;
  customerId int(10) const;
  amount packed(9:2) const;
  decision char(10);
end-pi;

dcl-s creditLimit packed(9:2);
dcl-s currentBalance packed(9:2);
dcl-s availableCredit packed(11:2);

exec sql set option commit = *chg, closqlcsr = *endactgrp;

*inlr = *on;

if not LoadLimit(customerId : creditLimit : currentBalance);
  decision = ORDER_NO_ACCOUNT;
  return;
endif;

availableCredit = creditLimit - currentBalance;
if amount <= availableCredit;
  decision = ORDER_APPROVED;
else;
  decision = ORDER_ON_HOLD;
endif;
return;

// Reads the credit data of a customer. Returns *off if there is none.
dcl-proc LoadLimit;
  dcl-pi *n ind;
    customer int(10) const;
    limitFound packed(9:2);
    balanceFound packed(9:2);
  end-pi;

  exec sql
    select CREDIT_LIMIT, CURRENT_BALANCE
      into :limitFound, :balanceFound
      from CUSTOMERS
      where ID = :customer;
  return (sqlcode = 0);
end-proc;
