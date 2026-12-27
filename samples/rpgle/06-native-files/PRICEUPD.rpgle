**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Updates prices. Compile-time and run-time file names differ.

// Compile time: ORDERHIST. Run time: ORDHIST25 in the library ARCHIVE.
dcl-f ORDERHIST usage(*input) extfile('ARCHIVE/ORDHIST25');

// Compile time: PRICEMST. Run time: PRICES.
dcl-f PRICES usage(*update) extdesc('PRICEMST');

// Compile time and run time: STOCKMST.
dcl-f STOCK usage(*input) extdesc('STOCKMST') extfile(*extdesc);

read ORDERHIST;
read STOCK;
read PRICES;

if not %eof(PRICES);
  update PRICEREC;
endif;

*inlr = *on;
return;
