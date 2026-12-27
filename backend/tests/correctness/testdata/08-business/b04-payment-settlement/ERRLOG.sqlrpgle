**FREE
dcl-pi *n;
  program char(10) const;
  text varchar(200) const;
end-pi;
exec sql insert into ERRORS values(current timestamp, :program, :text);
return;
