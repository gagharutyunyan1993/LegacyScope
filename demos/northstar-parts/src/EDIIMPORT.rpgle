**FREE
// EDIIMPORT - starts the import of electronic orders.
//
// The job scheduler runs it every 15 minutes, after the EDI translator has
// written the received 850 messages to EDI_STAGE.
ctl-opt dftactgrp(*no) actgrp(*new) option(*srcstmt);

/copy orders.rpgleinc

dcl-s bookedOrders int(10);
dcl-s failedOrders int(10);
dcl-s isComplete ind;
dcl-s message char(52);

*inlr = *on;

importOrders(bookedOrders : failedOrders : isComplete);

message = 'EDI import: ' + %char(bookedOrders) + ' booked, '
  + %char(failedOrders) + ' to check';
dsply message;

if not isComplete;
  dsply 'EDI import stopped early, see the job log';
endif;
return;
