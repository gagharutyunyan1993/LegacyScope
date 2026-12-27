**FREE
exec sql
  declare totals cursor for
    select REGION, sum(AMOUNT), max(ORDER_DATE)
      from SALES
     group by REGION, SALES_YEAR
    having count(distinct CUSTOMER_ID) > 5 and min(AMOUNT) > 0
     order by SALES_YEAR, sum(DISCOUNT);
*inlr = *on;
