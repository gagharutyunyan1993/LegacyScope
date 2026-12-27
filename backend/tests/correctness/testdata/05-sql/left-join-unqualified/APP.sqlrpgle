**FREE
dcl-s name varchar(50);
exec sql
  select NAME into :name
    from ORDERS o
    left join CUSTOMERS c on o.CUSTOMER_ID = c.ID
   where STATUS = 'A';
*inlr = *on;
