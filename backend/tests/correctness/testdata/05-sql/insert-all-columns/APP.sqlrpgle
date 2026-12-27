**FREE
dcl-ds row qualified dim(10);
  id int(10);
end-ds;
dcl-s count int(10) inz(10);
exec sql insert into HISTORY values(:row);
exec sql insert into ARCHIVE :count rows values(:row);
*inlr = *on;
