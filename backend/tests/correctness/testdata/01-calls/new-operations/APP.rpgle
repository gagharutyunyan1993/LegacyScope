**FREE
dcl-pr openOrder extpgm('OPENORD') end-pr;
dcl-pr closeOrder extpgm('CLOSEORD') end-pr;
dcl-s state char(1);
dcl-s states char(1) dim(3);

for-each state in %list('A' : defaultState());
  openOrder();
endfor;
for-each state in states;
  closeOrder();
endfor;

select defaultState();
  when-is 'A';
    openOrder();
  when-in %list('B' : lastState());
    closeOrder();
  when-in %range('C' : 'F');
    openOrder();
  other;
    closeOrder();
endsl;

if state in %list(lastState() : 'X');
  openOrder();
endif;
*inlr = *on;

dcl-proc defaultState;
  dcl-pi *n char(1) end-pi;
  return 'A';
end-proc;

dcl-proc lastState;
  dcl-pi *n char(1) end-pi;
  return 'Z';
end-proc;
