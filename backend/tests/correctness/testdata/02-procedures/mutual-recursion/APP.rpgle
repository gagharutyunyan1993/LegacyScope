**FREE
dcl-s even ind;
even = isEven(8);
*inlr = *on;

dcl-proc isEven;
  dcl-pi *n ind;
    n int(10) const;
  end-pi;
  if n = 0;
    return *on;
  endif;
  return isOdd(n - 1);
end-proc;

dcl-proc isOdd;
  dcl-pi *n ind;
    n int(10) const;
  end-pi;
  if n = 0;
    return *off;
  endif;
  return isEven(n - 1);
end-proc;
