**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Runs jobs whose names are partly known only at run time.

dcl-c NIGHTLY_REPORT 'NIGHTRPT';

dcl-s reportProgram char(10);
dcl-s completionHandler pointer(*proc);
dcl-s commandText varchar(200);
dcl-s sqlText varchar(500);

// The name is a constant, so this call is static.
dcl-pr runNightlyReport extpgm(NIGHTLY_REPORT);
end-pr;

// The name is a variable, so this call is dynamic.
dcl-pr runReport extpgm(reportProgram);
end-pr;

// Call through a procedure pointer.
dcl-pr runHandler extproc(completionHandler);
end-pr;

// A static call, but the command text can start any program.
dcl-pr runCommand extpgm('QCMDEXC');
  command char(200) const;
  commandLength packed(15:5) const;
end-pr;

runNightlyReport();

reportProgram = 'SALESRPT';
runReport();

if completionHandler <> *null;
  runHandler();
endif;

commandText = 'CALL PGM(CLEANUP)';
runCommand(commandText : %len(commandText));

// Dynamic SQL. The table name is not analyzed, even if it is visible here.
sqlText = 'delete from JOB_LOG';
exec sql execute immediate :sqlText;

exec sql prepare cleanupStatement from :sqlText;
exec sql execute cleanupStatement;

*inlr = *on;
return;
