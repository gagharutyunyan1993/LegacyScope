**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Bills a customer. Several names in this program fit more than one target.

// Two libraries contain this copybook.
/copy QRPGLEREF,COMMON

// Two libraries contain a program with this name.
dcl-pr takePayment extpgm('PAYMENT');
  invoiceId int(10) const;
end-pr;

// Two modules export this procedure.
dcl-pr formatDate char(10);
  dateValue date(*iso) const;
end-pr;

dcl-pi *n;
  invoiceId int(10) const;
end-pi;

dcl-s customerName varchar(50);
dcl-s status char(1);
dcl-s billDate char(10);

// The code does not show which of the two tables owns the column STATUS.
exec sql
  select C.NAME, STATUS into :customerName, :status
    from CUSTOMERS C
    join INVOICES I
      on I.CUSTOMER_ID = C.CUSTOMER_ID
    where I.INVOICE_ID = :invoiceId;

billDate = formatDate(%date());
takePayment(invoiceId);

*inlr = *on;
return;
