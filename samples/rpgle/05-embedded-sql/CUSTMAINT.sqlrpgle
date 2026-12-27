**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Maintains customer records with simple SQL statements.

dcl-ds customerRow extname('CUSTOMERS') qualified;
end-ds;

dcl-pi *n;
  customerId int(10) const;
end-pi;

dcl-s customerName varchar(50);
dcl-s creditLimit packed(11:2);

// All columns.
exec sql
  select * into :customerRow
    from CUSTOMERS
    where CUSTOMER_ID = :customerId;

// Named columns.
exec sql
  select NAME, CREDIT_LIMIT into :customerName, :creditLimit
    from CUSTOMERS
    where CUSTOMER_ID = :customerId;

// CREDIT_LIMIT is both updated and read. BONUS_LIMIT is only read.
exec sql
  update CUSTOMERS
    set CREDIT_LIMIT = CREDIT_LIMIT + BONUS_LIMIT,
        STATUS = 'A'
    where CUSTOMER_ID = :customerId;

// Insert with a column list.
exec sql
  insert into CUSTOMER_LOG (CUSTOMER_ID, ACTION)
    values (:customerId, 'LIMIT');

// Insert without a column list.
exec sql
  insert into CUSTOMER_ARCHIVE
    select * from CUSTOMERS
      where STATUS = 'C';

exec sql
  delete from CUSTOMERS
    where STATUS = 'C';

exec sql commit;

*inlr = *on;
return;
