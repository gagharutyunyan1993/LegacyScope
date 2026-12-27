**FREE
dcl-s name varchar(128);
exec sql call :name;
exec sql update JOBS set STATE = 'D' where NAME = :name;
*inlr = *on;
