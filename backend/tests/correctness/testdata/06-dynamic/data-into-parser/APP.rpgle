**FREE
dcl-ds row qualified;
  id int(10);
end-ds;
data-into row %data('orders.json' : 'doc=file') %parser('JSONPARSE');
*inlr = *on;
