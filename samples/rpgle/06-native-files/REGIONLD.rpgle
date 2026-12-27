**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Loads regional data. Some file names are known only at run time.

// Compile time: REGIONS. The run-time name is dynamic.
dcl-f REGIONS usage(*input) extfile(regionFile) usropn;

// Program-described files have no compile-time file.
dcl-f IMPORT disk(120) usage(*input);
dcl-f EXPORT disk(80) usage(*output) extfile(exportFile) usropn;

dcl-pi *n;
  regionFile char(21) const;
  exportFile char(21) const;
end-pi;

open REGIONS;
read REGIONS;
close REGIONS;

loadRates();

*inlr = *on;
return;

// A file declared in a procedure belongs to that procedure.
dcl-proc loadRates;
  dcl-f RATES usage(*input) extfile('*LIBL/CURRATES');
  dcl-ds rateRow extname('RATES') qualified;
  end-ds;

  read RATES rateRow;
end-proc;
