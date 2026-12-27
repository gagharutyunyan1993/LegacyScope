**FREE
dcl-pr calculateOutstanding...
       BalanceOfCustomer packed(11:2);
  id int(10) const;
end-pr;
dcl-s balance packed(11:2);

balance = calculateOutstandingBalanceOfCustomer(1);
balance = calculate...
OutstandingBalanceOfCustomer(2);
*inlr = *on;
