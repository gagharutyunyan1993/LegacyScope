**FREE
dcl-s programName char(10) inz('RPTDAILY');
dcl-pr runReport extpgm(programName) end-pr;
dcl-pr archive extpgm('ARCHIVE') end-pr;
runReport();
programName = 'RPTMONTH';
runReport();
archive();
*inlr = *on;
