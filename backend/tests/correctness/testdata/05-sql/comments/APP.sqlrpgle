**FREE
dcl-s name varchar(50);
exec sql
  select NAME -- , SECRET; it's not read
    into :name
    /* from OLD_CUSTOMERS;
       where X = 1 */
    from CUSTOMERS
   where ID = 1;
*inlr = *on;
