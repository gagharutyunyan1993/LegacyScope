**FREE
dcl-s employee varchar(50);
dcl-s manager varchar(50);
exec sql
  select e.NAME, m.NAME into :employee, :manager
    from EMPLOYEES e
    join EMPLOYEES m on m.ID = e.MANAGER_ID
   where e.ID = 7;
*inlr = *on;
