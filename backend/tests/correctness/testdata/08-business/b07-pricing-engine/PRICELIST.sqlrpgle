**FREE
/copy copybooks/pricing.rpgleinc
dcl-s itemCode char(10);
exec sql declare items cursor for select CODE from ITEMS;
exec sql fetch items into :itemCode;
exec sql insert into PRICELIST values(:itemCode, 0);
if getPrice(itemCode : 0) > 0;
  exec sql commit;
endif;
*inlr = *on;
