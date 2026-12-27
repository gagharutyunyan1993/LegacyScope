**FREE
dcl-pr first extpgm('FIRST');
  n int(10) const;
end-pr;
dcl-pr second extpgm('SECOND') end-pr;
dcl-s total packed(11:2;
dcl-s n int(10);
first((n + 1);
first(n));
second();
first(n);
*inlr = *on;
