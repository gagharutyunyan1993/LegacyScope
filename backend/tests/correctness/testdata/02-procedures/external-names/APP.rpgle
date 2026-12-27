**FREE
dcl-pr sendMail extproc(*dclcase);
  text varchar(100) const;
end-pr;
dcl-pr getMail extproc(*cl : 'receiveMail') end-pr;
dcl-pr oldMail extproc('SENDMAIL') end-pr;

sendMail('x');
getMail();
oldMail();
*inlr = *on;
