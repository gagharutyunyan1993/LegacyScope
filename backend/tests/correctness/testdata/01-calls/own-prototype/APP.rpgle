**FREE
dcl-pr PRICING extpgm('PRICING');
  item char(10) const;
  price packed(9:2);
end-pr;
dcl-s price packed(9:2);

pricing('A-100' : price);
*inlr = *on;
