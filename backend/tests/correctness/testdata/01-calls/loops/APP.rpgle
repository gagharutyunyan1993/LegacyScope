**FREE
dcl-s i int(10);
for i = first() to last() by step(1);
  if i = last();
    leave;
  endif;
  iter;
endfor;
for i = last() downto first();
endfor;
for i = 1 by step(2) to 10;
endfor;
*inlr = *on;

dcl-proc first;
  dcl-pi *n int(10) end-pi;
  return 1;
end-proc;

dcl-proc last;
  dcl-pi *n int(10) end-pi;
  return 9;
end-proc;

dcl-proc step;
  dcl-pi *n int(10);
    value int(10) const;
  end-pi;
  return value;
end-proc;
