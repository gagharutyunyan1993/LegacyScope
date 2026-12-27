**FREE
dcl-s text varchar(200);
exec sql
  select upper(trim(both ' ' from LAST_NAME)) || ', ' concat substr(FIRST_NAME, 1, length(trim(NICKNAME))),
         cast(round(AMOUNT * 1.19, 2) as decimal(11, 2)),
         char(BIRTHDAY, iso),
         extract(year from ENTRY_DATE),
         MYLIB.RISK(SCORE, nullif(LIMIT_A, 0))
    into :text, :text, :text, :text, :text
    from CLIENTS
   where locate('A', translate(CITY)) > 0
     and days(current date) - days(LAST_ORDER) < 30;
*inlr = *on;
