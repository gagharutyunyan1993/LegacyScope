**FREE
dcl-s n int(10);
exec sql
  select "Total", "TOTAL", total, o."Net.Amount" into :n, :n, :n, :n
    from "Orders" o where "ORDER" = 1;
exec sql delete from "sales"."Order.Lines" where "a""b" = 1;
*inlr = *on;
