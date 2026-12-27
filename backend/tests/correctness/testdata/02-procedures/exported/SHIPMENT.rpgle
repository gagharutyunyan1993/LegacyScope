**FREE
dcl-pr customerName varchar(50) extproc('GETCUSTOMERNAME');
  id int(10) const;
end-pr;
dcl-s name varchar(50);
name = customerName(2);
*inlr = *on;
