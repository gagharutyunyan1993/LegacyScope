**FREE
dcl-s name varchar(50);
exec sql
  select NAME          // the full name
    into :name
    from CUSTOMERS     // only one row
   where ID = 1;
exec sql delete from WORKTABLE;
*inlr = *on;
