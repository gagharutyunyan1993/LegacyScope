**FREE
exec sql update NOTES set TEXT = 'a -- b; /* c', CODE = X'00FF', TITLE = 'It''s; from OTHERS' where ID = 1.5E3;
exec sql insert into NOTES (TEXT) values('delete from ORDERS;');
exec sql delete from NOTES where TEXT = '' or TITLE = '"ORDERS"';
*inlr = *on;
