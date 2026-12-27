**FREE
dcl-pr PRICING extpgm('PRICING');
  item char(10) const;
  price packed(9:2);
end-pr;
dcl-pi PRICING;
  item char(10) const;
  price packed(9:2);
end-pi;

price = 5;
return;
