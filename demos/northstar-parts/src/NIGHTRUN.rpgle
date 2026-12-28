**FREE
// NIGHTRUN - nightly batch processing.
//
// The job scheduler runs it after the receivables system has posted the
// payments of the day, so that customers who have paid get their orders.
ctl-opt dftactgrp(*no) actgrp(*new) option(*srcstmt);

/copy orders.rpgleinc

dcl-s releasedOrders int(10);
dcl-s heldOrders int(10);
dcl-s isComplete ind;
dcl-s message char(52);

*inlr = *on;

recheckHolds(releasedOrders : heldOrders : isComplete);

message = 'Credit holds: ' + %char(releasedOrders) + ' released, '
  + %char(heldOrders) + ' kept';
dsply message;

if not isComplete;
  dsply 'Credit recheck stopped early, see the job log';
endif;
return;
