**FREE
dcl-ds customer qualified;
  id int(10);
  name varchar(50);
  email varchar(80);
end-ds;
dcl-s nulls int(5) dim(3);
dcl-s emailNull int(5);
dcl-s STATUS char(1);
exec sql
  select NAME, EMAIL into :customer.name, :customer.email:emailNull
    from CUSTOMERS
   where ID = :customer.id and STATE = :STATUS;
exec sql
  update CUSTOMERS set EMAIL = :customer.email indicator :emailNull
   where ID = :CUSTOMER.ID;
*inlr = *on;
