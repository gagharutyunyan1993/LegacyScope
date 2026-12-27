**FREE
dcl-pr onEvent int(10);
  count int(10);
  event int(10) value;
  data pointer value;
  length int(20) value;
  code int(10) value;
end-pr;
dcl-s count int(10);
xml-sax %handler(onEvent : count) %xml('orders.xml' : 'doc=file');
finish();
*inlr = *on;

dcl-proc onEvent;
  dcl-pi *n int(10);
    count int(10);
    event int(10) value;
    data pointer value;
    length int(20) value;
    code int(10) value;
  end-pi;
  return 0;
end-proc;

dcl-proc finish;
  return;
end-proc;
