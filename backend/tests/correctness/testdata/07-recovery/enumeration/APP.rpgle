**FREE
dcl-pr first extpgm('FIRST') end-pr;
dcl-enum states qualified;
  dcl-c open 'O';
  closed 'C';
end-enum;
dcl-s state char(1);
state = states.open;
if state = states.closed;
  first();
endif;
*inlr = *on;
