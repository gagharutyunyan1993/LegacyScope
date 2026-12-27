**FREE
dcl-ds row qualified dim(5);
  id int(10);
end-ds;
xml-into row %xml(document(1) : 'case=any');
clear row(position());
reset row(position() + 1);
*inlr = *on;

dcl-proc document;
  dcl-pi *n varchar(1000);
    id int(10) const;
  end-pi;
  return '<row/>';
end-proc;

dcl-proc position;
  dcl-pi *n int(10) end-pi;
  return 1;
end-proc;
