**FREE
/copy post.rpgleinc

dcl-s amount packed(11:2);

exec sql
  select o.AMOUNT
    into :amount
    from ORDERS o
    join CUSTOMERS c
      on c.ID = o.CUSTOMER_ID
   where c.STATUS = 'A';

if amount > 0;
  callp(e) postOrder();
endif;

*inlr = *on;
