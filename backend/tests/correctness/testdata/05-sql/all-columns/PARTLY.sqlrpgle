**FREE
dcl-ds item qualified end-ds;
dcl-s name varchar(50);
exec sql
  select i.*, c.NAME into :item, :name
    from INVOICES i join CLIENTS c on c.ID = i.CLIENT_ID;
*inlr = *on;
