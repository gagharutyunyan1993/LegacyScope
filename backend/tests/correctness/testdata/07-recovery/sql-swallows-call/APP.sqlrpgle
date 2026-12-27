**FREE
dcl-pr first extpgm('FIRST') end-pr;
dcl-pr second extpgm('SECOND') end-pr;
exec sql delete from REQUESTS
first();
second();
*inlr = *on;
