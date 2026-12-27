**FREE
dcl-pi *n;
  account char(20) const;
  difference packed(13:2) const;
end-pi;
exec sql insert into BANK.DIFFERENCES (ACCOUNT, AMOUNT) values(:account, :difference);
return;
