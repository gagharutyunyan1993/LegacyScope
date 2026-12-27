**FREE
dcl-pr #print extpgm('$PRINT#1') end-pr;
dcl-pr post_all extpgm('POST_ALL') end-pr;
dcl-s total packed(9:2);

#print();
post_all();
total = @round(total) + $rate(1);
*inlr = *on;

dcl-proc @round;
  dcl-pi *n packed(9:2);
    value packed(9:2) const;
  end-pi;
  return value;
end-proc;

dcl-proc $rate;
  dcl-pi *n packed(9:2);
    #id int(10) const;
  end-pi;
  return 1;
end-proc;
