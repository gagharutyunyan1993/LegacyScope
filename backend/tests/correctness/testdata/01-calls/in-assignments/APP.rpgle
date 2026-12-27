**FREE
dcl-ds order_t qualified template;
  id int(10);
  total packed(11:2);
end-ds;
dcl-ds current likeds(order_t);
dcl-s total packed(11:2);
dcl-s text char(20);
dcl-s values packed(11:2) dim(10);

eval total = amount(1);
eval(h) total = amount(2) / 3;
evalr text = %char(amount(3));
eval-corr current = loadOrder(1);
total += amount(4);
sorta %subarr(values : 1 : %int(amount(5)));
dsply (%char(amount(6)));
*inlr = *on;

dcl-proc amount;
  dcl-pi *n packed(11:2);
    id int(10) const;
  end-pi;
  return loadOrder(id).total;
end-proc;

dcl-proc loadOrder;
  dcl-pi *n likeds(order_t);
    id int(10) const;
  end-pi;
  dcl-ds result likeds(order_t) inz;
  return result;
end-proc;
