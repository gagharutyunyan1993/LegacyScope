**FREE
dcl-s a int(10);
exec sql
  declare c1 cursor for
    select distinct COUNTRY from CUSTOMERS
     where AGE between :a and LIMIT_AGE
       and STATE in ('A', :a, OLD_STATE)
       and NAME not like '%!_%' escape '!'
       and DELETED is null
       and not (SCORE <> 5 or RANK_NO != 6 or LEVEL_NO >= 1)
       and FAX is not distinct from PHONE;
*inlr = *on;
