**FREE
dcl-f TAPE seq(80) usage(*input);
dcl-f AUDIT special(132) pgmname('AUDITIO') usage(*output);
dcl-f CUST_T template extdesc('CUSTOMERS');
dcl-f customer likefile(CUST_T);
dcl-f ORDERS usage(*input);
read ORDERS;
*inlr = *on;
