**FREE
dcl-pr first extpgm('FIRST') end-pr;
dcl-pr second extpgm('SECOND') end-pr;
work();
*inlr = *on;

dcl-proc work;
  first();
end-proc;

dcl-proc work;
  second();
end-proc;
