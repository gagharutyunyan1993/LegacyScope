**FREE
dcl-pr print extpgm('PRINTA') end-pr;
print();
invoice();
letter();
*inlr = *on;

dcl-proc invoice;
  dcl-pr print extpgm('PRINTB') end-pr;
  print();
end-proc;

dcl-proc letter;
  print();
end-proc;
