**FREE
dcl-pr nextKey int(10) extproc('nextKey') end-pr;
dcl-f CUSTOMERS keyed usage(*input);
dcl-s id int(10);
dcl-s text char(10);

if (id > 0);
  chain (id) CUSTOMERS;
  setll (id) CUSTOMERS;
endif;
dow (id < 10);
  eval(h) id = (id + 1) * 2;
enddo;
test(de) *iso text;
chain (nextKey()) CUSTOMERS;
if not (id = 1) and (id <> 2) or (id = 3);
  dsply (%char(id));
endif;
return (id);
