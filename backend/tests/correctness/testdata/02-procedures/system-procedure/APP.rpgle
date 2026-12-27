**FREE
ctl-opt bnddir('QC2LE');
dcl-pr sleep uns(10) extproc('sleep');
  seconds uns(10) value;
end-pr;

waitFor(5);
*inlr = *on;

dcl-proc waitFor;
  dcl-pi *n;
    seconds uns(10) const;
  end-pi;
  sleep(seconds);
end-proc;
