**FREE
dcl-c NOTHING '';
dcl-c NUMBER 5;
dcl-pr first extpgm(NOTHING) end-pr;
dcl-pr second extpgm(NUMBER) end-pr;
dcl-pr third extpgm('THIRD') end-pr;
first();
second();
third();
*inlr = *on;
