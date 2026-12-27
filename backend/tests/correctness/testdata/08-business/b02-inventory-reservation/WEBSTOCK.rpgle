**FREE
/copy copybooks/inventory.rpgleinc
dcl-pi *n;
  itemCode char(10) const;
  quantity int(10);
end-pi;
quantity = availableStock(itemCode);
return;
