**FREE
exec sql
  update RESERVATIONS set RELEASED = current date
   where CREATED < current date - 7 days;
*inlr = *on;
