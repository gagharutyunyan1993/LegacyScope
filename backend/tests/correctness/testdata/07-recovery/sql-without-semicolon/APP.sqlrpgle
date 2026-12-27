**FREE
dcl-pr first extpgm('FIRST') end-pr;
dcl-pr second extpgm('SECOND') end-pr;
exec sql commit
first();
second();
exec sql delete from REQUESTS where STATE = 'X'
first();
second();
*inlr = *on;
