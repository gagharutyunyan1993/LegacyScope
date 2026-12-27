**FREE
dcl-s name char(10);
snd-msg 'Started';
snd-msg *escape 'File ' + describe(name) + ' not found';
snd-msg *info %msg('ABC1234' : 'MYMSGF' : describe(name)) %target(*self);
finish();
*inlr = *on;

dcl-proc describe;
  dcl-pi *n varchar(50);
    name char(10) const;
  end-pi;
  return %trim(name);
end-proc;

dcl-proc finish;
  return;
end-proc;
