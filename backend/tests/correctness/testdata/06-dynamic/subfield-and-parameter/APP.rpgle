**FREE
dcl-ds config qualified;
  exitProgram char(10);
end-ds;
dcl-pr callExit extpgm(config.exitProgram) end-pr;
callExit();
start('MENU');
*inlr = *on;

dcl-proc start;
  dcl-pi *n;
    name char(10) const;
  end-pi;
  dcl-pr run extpgm(name) end-pr;
  run();
end-proc;
