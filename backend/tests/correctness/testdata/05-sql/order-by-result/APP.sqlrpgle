**FREE
exec sql
  declare c1 cursor for
    select REGION, sum(AMOUNT) as TOTAL, count(*) ORDER_COUNT
      from SALES group by REGION
     order by 1, TOTAL desc, ORDER_COUNT, REGION;
*inlr = *on;
