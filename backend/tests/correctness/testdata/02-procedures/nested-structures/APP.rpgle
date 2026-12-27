**FREE
dcl-ds order qualified;
  id int(10);
  dcl-ds lines dim(10);
    item char(10);
    dcl-ds discounts dim(3);
      percent packed(5:2) dim(2);
    end-ds discounts;
  end-ds lines;
end-ds order;
dcl-s total packed(11:2);

order.lines(1).item = 'A';
order.lines(1).discounts(2).percent(1) = percent(1);
total = order.lines(next()).discounts(1).percent(2);
*inlr = *on;

dcl-proc percent;
  dcl-pi *n packed(5:2);
    id int(10) const;
  end-pi;
  return id;
end-proc;

dcl-proc next;
  dcl-pi *n int(10) end-pi;
  return 1;
end-proc;
