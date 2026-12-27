**FREE
ctl-opt dftactgrp(*no) actgrp(*new);

// Values the stock of one warehouse. Shows declarations only: no calls, no files.

// Constants, including text that looks like a statement end or a comment.
dcl-c MAX_ITEMS 3;
dcl-c TAX_RATE 0.2;
dcl-c FIELD_SEPARATOR ';';
dcl-c HELP_URL 'https://example.com/help';

// Standalone variables of common types.
dcl-s itemCount int(10) inz(0);
dcl-s itemIndex int(10);
dcl-s warehouseName varchar(50) inz('Main warehouse');
dcl-s totalValue packed(11:2) inz(0);
dcl-s countDate date(*iso);
dcl-s lastUpdated timestamp;
dcl-s isClosed ind inz(*off);
dcl-s quantities int(10) dim(MAX_ITEMS);
dcl-s reportLine
  varchar(120);

// A named data structure.
dcl-ds stockItem qualified;
  code char(10);
  unitPrice packed(9:2);
  onHand int(10);
end-ds;

// An unnamed data structure. Its subfields belong to the program.
dcl-ds *n;
  batchCode char(8);
  batchYear char(4) overlay(batchCode);
end-ds;

// Array elements look like calls, but they are not.
quantities(1) = 10;
quantities(2) = 25;
quantities(3) = 5;

for itemIndex = 1 to MAX_ITEMS;
  itemCount += quantities(itemIndex);
endfor;

stockItem.unitPrice = 12.50;
totalValue = itemCount * stockItem.unitPrice * (1 + TAX_RATE);
reportLine = warehouseName + FIELD_SEPARATOR + %char(totalValue);

*inlr = *on;
return;
