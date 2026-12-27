**FREE
dcl-ds row qualified;
  id int(10);
end-ds;
dcl-s city varchar(50);
exec sql update CUSTOMERS set (CITY, ZIP) = (:city, OLD_ZIP) where ID = 1;
exec sql update SETTINGS set row = :row where ID = 1;
*inlr = *on;
