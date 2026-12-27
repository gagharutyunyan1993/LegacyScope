**FREE
dcl-s action pointer(*proc);
dcl-pr doAction extproc(action);
  id int(10) const;
end-pr;
doAction(1);
finish();
*inlr = *on;

dcl-proc finish;
  return;
end-proc;
