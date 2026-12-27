**FREE
dcl-pr postOrder extpgm('POSTORD') end-pr;
dcl-pr sendMail extpgm('SENDMAIL');
  address varchar(80) const;
end-pr;

callp postOrder();
callp(e) sendMail('ops@example.com');
if %error();
  postOrder();
endif;
callp(em) postOrder();
*inlr = *on;
