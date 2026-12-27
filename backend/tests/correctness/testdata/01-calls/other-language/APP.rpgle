**FREE
dcl-pr nightly extpgm('NIGHTLY') end-pr;
dcl-pr payroll extpgm('PAYROLL') end-pr;
nightly();
payroll();
*inlr = *on;
