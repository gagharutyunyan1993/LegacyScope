**FREE
dcl-pr sendOrder extpgm('SENDORD');
  customer varchar(50) const;
  total packed(11:2) const;
end-pr;
dcl-s id int(10);

sendOrder(%trim(customerName(id)) : roundUp(net(id) + tax(net(id))));
*inlr = *on;

dcl-proc customerName;
  dcl-pi *n varchar(50);
    id int(10) const;
  end-pi;
  return 'Customer ' + %char(id);
end-proc;

dcl-proc roundUp;
  dcl-pi *n packed(11:2);
    value packed(15:5) const;
  end-pi;
  return %dech(value : 11 : 2);
end-proc;

dcl-proc net;
  dcl-pi *n packed(11:2);
    id int(10) const;
  end-pi;
  return id * 10;
end-proc;

dcl-proc tax;
  dcl-pi *n packed(11:2);
    value packed(11:2) const;
  end-pi;
  return roundUp(value * 0.2);
end-proc;
