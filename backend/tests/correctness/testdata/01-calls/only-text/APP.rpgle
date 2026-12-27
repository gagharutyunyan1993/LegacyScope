**FREE
dcl-pr postOrder extpgm('POSTORD') end-pr;
dcl-s text varchar(200);
dcl-s lines char(40) dim(2) ctdata;

// postOrder();
text = 'postOrder(); exec sql delete from ORDERS;';
text = 'It''s postOrder() +
        and postOrder()';
postOrder(); // postOrder();
*inlr = *on;
**CTDATA lines
postOrder();
exec sql delete from ORDERS;
