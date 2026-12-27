**FREE
dcl-f ORDERDSP workstn handler('WEBDSP') usropn;
dcl-f ORDERS handler('ORDERIO') usage(*input);
open ORDERDSP;
*inlr = *on;
