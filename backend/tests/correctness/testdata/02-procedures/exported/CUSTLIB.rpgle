**FREE
ctl-opt nomain;

dcl-proc getCustomerName export;
  dcl-pi *n varchar(50);
    id int(10) const;
  end-pi;
  return format(id);
end-proc;

dcl-proc format;
  dcl-pi *n varchar(50);
    id int(10) const;
  end-pi;
  return %char(id);
end-proc;
