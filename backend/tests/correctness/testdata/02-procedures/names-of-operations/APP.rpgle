**FREE
dcl-s found ind;
callp open(1);
callp(e) update(2);
found = read(3) and not test(4);
*inlr = *on;

dcl-proc open;
  dcl-pi *n;
    id int(10) const;
  end-pi;
end-proc;

dcl-proc update;
  dcl-pi *n;
    id int(10) const;
  end-pi;
end-proc;

dcl-proc read;
  dcl-pi *n ind;
    id int(10) const;
  end-pi;
  return *on;
end-proc;

dcl-proc test;
  dcl-pi *n ind;
    id int(10) const;
  end-pi;
  return *on;
end-proc;
