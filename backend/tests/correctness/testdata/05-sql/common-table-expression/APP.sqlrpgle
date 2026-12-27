**FREE
exec sql
  declare c1 cursor for
    with OPENED as (select ID, TOTAL from ORDERS where STATUS = 'O')
    select ID from OPENED where TOTAL > 100;
exec sql declare c2 cursor for select ID from TA union all select ID from TB;
exec sql declare c3 cursor for select ID from TC except select ID from TD;
exec sql declare c4 cursor for select ID from ITEMS;
*inlr = *on;
