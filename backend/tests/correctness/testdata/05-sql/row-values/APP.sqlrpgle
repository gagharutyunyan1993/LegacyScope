**FREE
dcl-s n int(10);
exec sql
  select ID into :n from PRICES
   where (ITEM_CODE, VALID_FROM) = ('A', '2025-01-01') and STATE = 'A';
*inlr = *on;
