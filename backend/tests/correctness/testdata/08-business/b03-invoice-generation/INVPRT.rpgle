**FREE
dcl-f INVOICES usage(*input) keyed;
dcl-f INVFORM printer oflind(*in90);
dcl-pi *n;
  invoiceId int(10) const;
end-pi;
chain invoiceId INVOICES;
write HEADER;
return;
