**FREE
dcl-f IMPORT disk(80) usage(*input);
dcl-f EXPORT disk(80) extfile('QGPL/EXPDATA') usage(*output);
dcl-ds record len(80) end-ds;
read IMPORT record;
write EXPORT record;
*inlr = *on;
