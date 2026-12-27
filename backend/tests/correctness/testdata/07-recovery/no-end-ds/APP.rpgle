**FREE
dcl-ds row;
  id int(10);
  name char(50);
dcl-pr first extpgm('FIRST');
  id int(10) const;
first(1);
name = 'x';
first(2);
*inlr = *on;
