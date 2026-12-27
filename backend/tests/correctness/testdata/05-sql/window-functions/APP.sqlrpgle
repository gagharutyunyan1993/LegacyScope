**FREE
exec sql
  declare c1 cursor for
    select ID,
           row_number() over(partition by REGION order by AMOUNT desc),
           sum(TAX) over(order by SOLD_AT rows between unbounded preceding and current row)
      from SALES;
exec sql
  declare c2 cursor for
    select DEPARTMENT, listagg(NAME, ', ') within group(order by HIRED)
      from EMPLOYEES group by DEPARTMENT;
*inlr = *on;
