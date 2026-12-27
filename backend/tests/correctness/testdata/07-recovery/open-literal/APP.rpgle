**FREE
dcl-pr first extpgm('FIRST') end-pr;
dcl-pr second extpgm('SECOND') end-pr;
dcl-s text varchar(50);
text = 'It is broken;
first();
text = 'It's broken, too';
second();
*inlr = *on;
