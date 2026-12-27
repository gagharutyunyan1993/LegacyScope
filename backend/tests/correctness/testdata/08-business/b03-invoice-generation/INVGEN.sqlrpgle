**FREE
/copy copybooks/invoice.rpgleinc
dcl-ds order qualified;
  id int(10);
  customerId int(10);
  amount packed(11:2);
  country char(2);
end-ds;
dcl-s invoiceId int(10);

exec sql
  declare delivered cursor for
    select o.ID, o.CUSTOMER_ID, o.TOTAL, c.COUNTRY
      from ORDERS o
      left outer join CUSTOMERS c on c.ID = o.CUSTOMER_ID
     where o.STATUS = 'DELIVERED'
     order by o.CUSTOMER_ID;
exec sql open delivered;
exec sql fetch delivered into :order;
dow sqlcode = 0;
  createInvoice();
  exec sql fetch delivered into :order;
enddo;
exec sql close delivered;
*inlr = *on;

dcl-proc createInvoice;
  dcl-s tax packed(11:2);
  tax = calculateTax(order.amount : order.country);
  exec sql
    select ID into :invoiceId from final table
      (insert into INVOICES (ORDER_ID, AMOUNT, TAX) values(:order.id, :order.amount, :tax));
  exec sql update ORDERS set STATUS = 'INVOICED' where ID = :order.id;
  printInvoice(invoiceId);
end-proc;
