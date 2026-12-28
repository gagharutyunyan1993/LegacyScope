**FREE
// LIMITRPT - prints the customers who have nearly used up their credit limit.
//
// The credit department runs it before the weekly review of the limits.
ctl-opt dftactgrp(*no) actgrp(*new) option(*srcstmt);

dcl-f QSYSPRT printer(132);

dcl-ds customer qualified;
  id int(10);
  name char(40);
  creditLimit packed(9:2);
  currentBalance packed(9:2);
end-ds;

dcl-ds line len(132) qualified;
  id char(10) pos(1);
  name char(40) pos(12);
  creditLimit char(16) pos(54);
  currentBalance char(16) pos(72);
  usedPercent char(10) pos(90);
end-ds;

dcl-s warningPercent int(10) inz(80);
dcl-s customers int(10);

exec sql set option commit = *none, closqlcsr = *endactgrp;

exec sql
  declare nearLimit cursor for
    select ID, NAME, CREDIT_LIMIT, CURRENT_BALANCE
      from CUSTOMERS
      where CREDIT_LIMIT > 0
        and CURRENT_BALANCE * 100 >= CREDIT_LIMIT * :warningPercent
      order by NAME
      for read only;

*inlr = *on;

line.id = 'Customer';
line.name = 'Name';
line.creditLimit = 'Credit limit';
line.currentBalance = 'Balance';
line.usedPercent = 'Used %';
write QSYSPRT line;

exec sql open nearLimit;
exec sql fetch next from nearLimit into :customer;

dow sqlcode = 0;
  line.id = %char(customer.id);
  line.name = customer.name;
  line.creditLimit = %editc(customer.creditLimit : 'J');
  line.currentBalance = %editc(customer.currentBalance : 'J');
  line.usedPercent = %char(%int(customer.currentBalance * 100
    / customer.creditLimit));
  write QSYSPRT line;
  customers += 1;

  exec sql fetch next from nearLimit into :customer;
enddo;

clear line;
if sqlcode = 100;
  line.name = %char(customers) + ' customers';
else;
  line.name = 'Report incomplete, see the job log';
endif;
write QSYSPRT line;

exec sql close nearLimit;
return;
