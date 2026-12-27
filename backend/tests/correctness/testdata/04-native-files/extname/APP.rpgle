**FREE
dcl-ds customer extname('CUSTOMERS') qualified;
end-ds;
dcl-ds orderRow extname('SALES/ORDERS' : ORDREC : *all) qualified;
  extra char(1);
end-ds;
dcl-ds itemKey extname('*LIBL/ITEMS' : *key) qualified end-ds;
dcl-ds *n extname('REGIONS');
end-ds;
*inlr = *on;
