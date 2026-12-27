**FREE
dcl-s now timestamp;
dcl-s text varchar(100);
exec sql set option commit = *none, naming = *sys, datfmt = *iso;
exec sql whenever sqlerror continue;
exec sql set :now = current timestamp;
exec sql values(current user) into :text;
exec sql set transaction isolation level read committed;
exec sql savepoint before on rollback retain cursors;
exec sql delete from WORKTABLE;
exec sql get diagnostics condition 1 :text = MESSAGE_TEXT;
exec sql rollback to savepoint before;
exec sql commit hold;
*inlr = *on;
