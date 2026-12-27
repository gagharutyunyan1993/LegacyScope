**FREE
dcl-f ORDERDSP workstn indds(indicators) sfile(ORDSFL : rrn);
dcl-f ORDERPRT printer(*ext) oflind(*in90);
dcl-f LISTING printer(132);
dcl-ds indicators len(99) end-ds;
dcl-s rrn int(10);
dcl-pr postOrder extpgm('POSTORD') end-pr;

exfmt ORDFMT;
write HEADER;
postOrder();
*inlr = *on;
