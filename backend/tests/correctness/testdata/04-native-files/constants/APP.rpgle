**FREE
/copy copybooks/files.rpgleinc
dcl-c HISTORY 'ARCHIVE/ORDHIST';
dcl-f ORDERS extfile(HISTORY) usage(*input);
dcl-ds customer extname(CUSTOMER_FILE) qualified end-ds;
read ORDERS;
*inlr = *on;
