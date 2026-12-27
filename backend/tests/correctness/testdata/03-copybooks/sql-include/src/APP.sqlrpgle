**FREE
exec sql include SQLCA;
exec sql include CUSTROW;
exec sql
  select NAME into :custRow.name from CUSTOMERS where ID = :custRow.id;
*inlr = *on;
