**FREE
dcl-s text varchar(50);
dcl-s names varchar(50) dim(*auto : 100);
%subst(text : 1 : 2) = code(1);
%len(text) = size(text);
%elem(names) = size(text) + 1;
names(*next) = code(2);
names(*) = code(3);
*in50 = isGood(text);
*in(size(text)) = *off;
*inlr = isGood(text) or *on;

dcl-proc code;
  dcl-pi *n varchar(50);
    id int(10) const;
  end-pi;
  return %char(id);
end-proc;

dcl-proc size;
  dcl-pi *n int(10);
    text varchar(50) const;
  end-pi;
  return 1;
end-proc;

dcl-proc isGood;
  dcl-pi *n ind;
    text varchar(50) const;
  end-pi;
  return *on;
end-proc;
