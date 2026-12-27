**FREE
dcl-ds line qualified;
  price packed(9:2) dim(3);
end-ds;
dcl-ds sums;
  monthly packed(9:2) dim(12);
end-ds;
dcl-s total packed(9:2);

line.price(1) = 5;
monthly(1) = 7;
total = price(1);
total = line.price(2) + monthly(2);
*inlr = *on;

dcl-proc price;
  dcl-pi *n packed(9:2);
    id int(10) const;
  end-pi;
  dcl-ds line qualified;
    monthly packed(9:2) dim(2);
  end-ds;
  return line.monthly(1) + monthly(id);
end-proc;
