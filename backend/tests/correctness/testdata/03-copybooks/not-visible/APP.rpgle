**FREE
first();
hidden();
*inlr = *on;

dcl-proc first;
  /copy copybooks/hidden.rpgleinc
  hidden();
end-proc;
