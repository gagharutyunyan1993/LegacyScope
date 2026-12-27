**FREE
dcl-pr first extpgm('FIRST') end-pr;
if %date() > d'2025-01-01';
  first();
  dow *on;
    first();
enddo;
work();
*inlr = *on;

dcl-proc work;
  first();
end-proc;
