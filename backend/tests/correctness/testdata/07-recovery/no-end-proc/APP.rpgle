**FREE
dcl-pr first extpgm('FIRST') end-pr;
dcl-pr second extpgm('SECOND') end-pr;
one();
two();
*inlr = *on;

dcl-proc one;
  first();

dcl-proc two;
  second();
end-proc;
