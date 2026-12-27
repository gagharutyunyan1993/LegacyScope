**FREE
dcl-f CUSTOMERS usage(*input) keyed;
dcl-f ORDERS disk usage(*update : *delete : *output) keyed;
dcl-s id int(10);

chain id CUSTOMERS;
if %found(CUSTOMERS);
  setll id ORDERS;
  reade id ORDERS;
  dow not %eof(ORDERS);
    update ORDREC;
    delete ORDREC;
    write ORDREC;
    reade id ORDERS;
  enddo;
endif;
read CUSTOMERS;
*inlr = *on;
