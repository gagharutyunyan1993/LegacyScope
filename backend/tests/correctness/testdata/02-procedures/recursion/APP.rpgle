**FREE
dcl-s result int(20);
result = factorial(5);
*inlr = *on;

dcl-proc factorial;
  dcl-pi *n int(20);
    n int(10) const;
  end-pi;
  if n <= 1;
    return 1;
  endif;
  return n * factorial(n - 1);
end-proc;
