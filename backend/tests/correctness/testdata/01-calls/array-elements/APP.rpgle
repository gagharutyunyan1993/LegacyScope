**FREE
dcl-s prices packed(9:2) dim(100);
dcl-s names varchar(50) dim(100);
dcl-ds items qualified dim(20);
  code char(10);
  stock int(10) dim(12);
end-ds;
dcl-ds totals;
  monthly packed(11:2) dim(12);
end-ds;
dcl-s i int(10);

prices(1) = 10;
names(i) = %trim(names(i + 1));
items(i).code = 'A';
items(i).stock(2) = items(i).stock(1) + 5;
monthly(3) = prices(i) * 2;
prices(nextIndex()) = prices(1);
*inlr = *on;

dcl-proc nextIndex;
  dcl-pi *n int(10) end-pi;
  i += 1;
  return i;
end-proc;
