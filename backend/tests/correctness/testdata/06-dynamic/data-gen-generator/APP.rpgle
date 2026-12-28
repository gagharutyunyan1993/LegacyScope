**FREE
dcl-ds row qualified;
  id int(10);
end-ds;

data-gen row
  %data('orders.json' : 'doc=file')
  %gen('JSONGEN');

*inlr = *on;
