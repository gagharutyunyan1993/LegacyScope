**FREE
dcl-s total packed(9:2);
total = rate(1);
total = local(1);
total = other(1);
*inlr = *on;

dcl-proc rate;
  dcl-pi *n packed(9:2);
    id int(10) const;
  end-pi;
  return id;
end-proc;

dcl-proc local;
  dcl-pi *n packed(9:2);
    id int(10) const;
  end-pi;
  dcl-s rate packed(9:2) dim(5);
  rate(1) = 3;
  return rate(id);
end-proc;

dcl-proc other;
  dcl-pi *n packed(9:2);
    id int(10) const;
  end-pi;
  return rate(id);
end-proc;
