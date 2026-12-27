**FREE
dcl-f BANKFILE disk(200) extfile('BANKIN/STATEMENT') usage(*input);
dcl-ds row len(200) qualified;
  account char(20) pos(1);
  amount zoned(13:2) pos(21);
end-ds;
read BANKFILE row;
dow not %eof(BANKFILE);
  exec sql insert into BANK.TRANSACTIONS (ACCOUNT, AMOUNT) values(:row.account, :row.amount);
  read BANKFILE row;
enddo;
*inlr = *on;
