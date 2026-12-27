**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Deletes old log entries.

exec sql
  delete from ARCHIVE.AUDIT_LOG;

// Without a schema, this can be the table above or another one.
exec sql
  delete from AUDIT_LOG;

*inlr = *on;
return;
