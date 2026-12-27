**FREE
dcl-pr retrieveUser extpgm('QSYRUSRI');
  receiver char(200) options(*varsize);
  length int(10) const;
end-pr;
dcl-pr shipOrder extpgm('SHIPORD') end-pr;
dcl-s receiver char(200);

retrieveUser(receiver : %size(receiver));
shipOrder();
if receiver = *blanks;
  shipOrder();
endif;
*inlr = *on;
