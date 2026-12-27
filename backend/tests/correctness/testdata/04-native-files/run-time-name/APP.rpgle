**FREE
dcl-s fileName char(21);
dcl-f CUSTOMERS extfile(fileName) usropn usage(*input);
dcl-f DATAIN disk(120) extfile(fileName) usropn usage(*input);

fileName = 'ARCHIVE/CUST2024';
open CUSTOMERS;
read CUSTOMERS;
close CUSTOMERS;
*inlr = *on;
