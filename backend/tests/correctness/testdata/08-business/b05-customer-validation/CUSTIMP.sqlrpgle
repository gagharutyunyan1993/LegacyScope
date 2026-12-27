**FREE
/copy QCPYSRC,CUSTPR
dcl-s id int(10);
exec sql declare incoming cursor for select CUSTOMER_ID from CUSTOMER_IMPORT;
exec sql fetch incoming into :id;
if isValidCustomer(id);
  exec sql delete from CUSTOMER_IMPORT where CUSTOMER_ID = :id;
endif;
*inlr = *on;
