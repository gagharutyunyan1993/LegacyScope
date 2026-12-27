**FREE
ctl-opt nomain;

// Exports the same procedure name as DATELIB.

dcl-proc formatDate export;
  dcl-pi *n char(10);
    dateValue date(*iso) const;
  end-pi;

  return %char(dateValue : *eur);
end-proc;
