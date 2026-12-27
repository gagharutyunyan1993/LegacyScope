**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

/copy copybooks/invoice.rpgleinc

dcl-pi *n;
  customerId int(10) const;
end-pi;

dcl-s customerName varchar(50);

*inlr = *on;

// Look up the customer.
exec sql
  select NAME into :customerName
    from CUSTOMERS
    where CUSTOMER_ID = :customerId;

notifyCustomer(customerName);
return;

dcl-proc notifyCustomer;
  dcl-pi *n;
    name varchar(50) const;
  end-pi;

  printInvoice(name);
end-proc;
