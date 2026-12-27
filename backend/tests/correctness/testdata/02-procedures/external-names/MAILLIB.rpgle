**FREE
ctl-opt nomain;
dcl-proc sendMail export;
  dcl-pi *n extproc(*dclcase);
    text varchar(100) const;
  end-pi;
  return;
end-proc;

dcl-proc receive export;
  dcl-pi *n extproc('receiveMail');
  end-pi;
  return;
end-proc;
