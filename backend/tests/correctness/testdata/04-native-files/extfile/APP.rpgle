**FREE
dcl-f CUSTOMERS extfile('CUSTHIST') usage(*input);
dcl-f ORDERS extfile('ARCHIVE/ORDHIST') usage(*input);
dcl-f ITEMS extfile('*LIBL/ITEMS') usage(*input);
read CUSTOMERS;
*inlr = *on;
