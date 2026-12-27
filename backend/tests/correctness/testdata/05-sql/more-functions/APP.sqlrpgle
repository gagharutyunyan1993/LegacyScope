**FREE
dcl-s text varchar(50);
exec sql
  select value(NICKNAME, ''), ifnull(PHONE, MOBILE), hex(CODE),
         interpret(RAW_DATA as char(5)),
         substring(CITY from 2 for LEN_CITY), position('A' in STREET),
         timestampdiff(2, char(ENDED - STARTED)), cast(null as integer),
         date(CREATED), -DEBT, dec(RATE, 5, 2)
    into :text, :text, :text, :text, :text, :text, :text, :text, :text, :text, :text
    from CLIENTS;
*inlr = *on;
