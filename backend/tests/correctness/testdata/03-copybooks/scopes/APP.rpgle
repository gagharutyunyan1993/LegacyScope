**FREE
/copy copybooks/default.rpgleinc
print();
german();
french();
*inlr = *on;

dcl-proc german;
  /copy copybooks/german.rpgleinc
  print();
end-proc;

dcl-proc french;
  /copy copybooks/french.rpgleinc
  print();
end-proc;
