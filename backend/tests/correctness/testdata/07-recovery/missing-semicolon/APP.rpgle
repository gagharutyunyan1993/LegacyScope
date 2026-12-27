**FREE
dcl-pr first extpgm('FIRST') end-pr;
dcl-pr second extpgm('SECOND') end-pr;
dcl-s total int(10)
dcl-s count int(10);

count = 1
first();
second();
*inlr = *on;
