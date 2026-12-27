**FREE
dcl-pr newText object(*java : 'java.lang.String')
       extproc(*java : 'java.lang.String' : *constructor);
  value varchar(100) const;
end-pr;
dcl-pr writeLog extpgm('WRITELOG') end-pr;
dcl-s text object(*java : 'java.lang.String');
text = newText('x');
writeLog();
*inlr = *on;
