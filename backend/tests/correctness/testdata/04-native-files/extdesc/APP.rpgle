**FREE
dcl-f CUST extdesc('CUSTOMERS') usage(*input);
dcl-f ORD extdesc('SALES/ORDERS') extfile(*extdesc) usage(*input);
dcl-f ITM extdesc('ITEMS') extfile('ITEMHIST') usage(*input);
read CUST;
*inlr = *on;
