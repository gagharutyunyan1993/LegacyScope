**FREE
dcl-s id int(10);
exec sql insert into ORDERS (ID, STATUS, CREATED)
  values(:id, 'NEW', current timestamp);
exec sql insert into STATES (CODE, TEXT) values('A', 'Active'), ('X', default);
*inlr = *on;
