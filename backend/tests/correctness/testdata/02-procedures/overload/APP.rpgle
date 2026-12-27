**FREE
dcl-pr formatDate varchar(20);
  value date(*iso) const;
end-pr;
dcl-pr formatTime varchar(20);
  value time(*iso) const;
end-pr;
dcl-pr format varchar(20) overload(formatDate : formatTime);
dcl-s text varchar(20);

text = format(%date());
text = formatTime(%time());
*inlr = *on;

dcl-proc formatDate export;
  dcl-pi *n varchar(20);
    value date(*iso) const;
  end-pi;
  return %char(value);
end-proc;

dcl-proc formatTime export;
  dcl-pi *n varchar(20);
    value time(*iso) const;
  end-pi;
  return %char(value);
end-proc;
