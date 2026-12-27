**FREE
dcl-s n int(10);
exec sql
  insert into LOG (ID, USER_NAME, CREATED, EXPIRES)
    values(next value for LOGSEQ, user, current_timestamp, current date + 2 months - 1 day);
exec sql
  select ID into :n from LOG
   where CREATED > current timestamp - 5 minutes
     and OWNER = session_user and SERVER = current server;
*inlr = *on;
