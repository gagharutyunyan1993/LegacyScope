**FREE
/copy QCPYSRC,CUSTPR
dcl-f CUSTDSP workstn usropn;
dcl-s id int(10);
dow not *in03;
  exfmt CUSTFMT;
  if not isValidCustomer(id);
    *in50 = *on;
  endif;
enddo;
*inlr = *on;
