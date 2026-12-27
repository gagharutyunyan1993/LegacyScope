**FREE
dcl-s level char(1);
exec sql
  select case when REVENUE > 1000 and BLOCKED = 'N' then 'A'
              when REVENUE > LIMIT_B then 'B'
              else DEFAULT_LEVEL end
    into :level
    from CUSTOMERS
   where case COUNTRY when 'DE' then 1 else 0 end = 1;
exec sql update CUSTOMERS set LEVEL = case STATE when 'X' then null else LEVEL end;
*inlr = *on;
