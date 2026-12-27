**FREE
dcl-s name varchar(50);
dcl-s city varchar(50);
exec sql
  select NAME, CITY
    into :name, :city
    from CUSTOMERS
   where ID = 1 and STATUS <> 'X';
*inlr = *on;
