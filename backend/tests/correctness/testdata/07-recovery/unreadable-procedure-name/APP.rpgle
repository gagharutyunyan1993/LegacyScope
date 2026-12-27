**FREE
dcl-pr first extpgm('FIRST') end-pr;
dcl-pr second extpgm('SECOND') end-pr;
good();
*inlr = *on;

dcl-proc;
  first();
end-proc;

dcl-proc good;
  second();
end-proc;
