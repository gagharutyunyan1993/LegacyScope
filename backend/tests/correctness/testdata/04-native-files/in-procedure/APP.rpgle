**FREE
load(1);
*inlr = *on;

dcl-proc load;
  dcl-f CUSTOMERS static usage(*input) keyed;
  dcl-pi *n;
    id int(10) const;
  end-pi;
  dcl-ds row likerec(CUSTREC);
  chain id CUSTOMERS row;
end-proc;
