**FREE
dcl-pr runCommand extpgm('QCMDEXC');
  command varchar(500) const options(*varsize);
  length packed(15:5) const;
end-pr;
dcl-s command varchar(500);
command = 'CALL PGM(NIGHTRUN)';
runCommand(command : %len(command));
*inlr = *on;
