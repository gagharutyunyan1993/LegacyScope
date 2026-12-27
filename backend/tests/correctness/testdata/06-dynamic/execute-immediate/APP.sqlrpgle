**FREE
dcl-s text varchar(500);
dcl-s table varchar(128);
text = 'delete from ' + table;
exec sql execute immediate :text;
exec sql execute immediate 'truncate table ' || :table;
exec sql select ID into :text from ORDERS;
*inlr = *on;
