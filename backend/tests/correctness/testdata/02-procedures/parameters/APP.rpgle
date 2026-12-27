**FREE
dcl-pi *n;
  codes char(3) dim(10) const;
end-pi;
dcl-s i int(10);
dcl-s sum packed(11:2);
dcl-s amounts packed(11:2) dim(10);

if codes(1) = 'EUR';
  sum = total(amounts : 10);
endif;
*inlr = *on;

dcl-proc total;
  dcl-pi *n packed(11:2);
    values packed(11:2) dim(10) const;
    dcl-parm select int(10) const;
  end-pi;
  dcl-s result packed(11:2);
  for i = 1 to select;
    result += values(i) + weight(i);
  endfor;
  return result;
end-proc;

dcl-proc weight;
  dcl-pi *n packed(11:2);
    index int(10) const;
  end-pi;
  return 1;
end-proc;
