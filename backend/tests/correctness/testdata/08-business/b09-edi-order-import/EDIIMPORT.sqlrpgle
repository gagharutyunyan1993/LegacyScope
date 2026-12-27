**FREE
/copy copybooks/edi.rpgleinc
dcl-ds header likeds(ediHeader_t);
dcl-s reason varchar(100);

exec sql
  declare incoming cursor with hold for
    select MESSAGE_ID, PARTNER, ORDER_NUMBER
      from EDI_HEADERS
     where STATE = 'NEW'
     order by RECEIVED_AT
     for update of STATE;
exec sql open incoming;
dou sqlcode = 100;
  exec sql fetch incoming into :header;
  if sqlcode = 0;
    if validate(header : reason);
      importOrder(header);
      exec sql update EDI_HEADERS set STATE = 'DONE' where current of incoming;
    else;
      exec sql update EDI_HEADERS set (STATE, REASON) = ('ERROR', :reason) where current of incoming;
    endif;
    exec sql commit;
  endif;
enddo;
exec sql close incoming;
*inlr = *on;

dcl-proc importOrder;
  dcl-pi *n;
    header likeds(ediHeader_t) const;
  end-pi;
  exec sql
    insert into ORDERS (EXTERNAL_NUMBER, PARTNER, STATUS)
    values(:header.orderNumber, :header.partner, 'IMPORTED');
  exec sql
    insert into ORDERLINES (EXTERNAL_NUMBER, ITEM_CODE, QUANTITY)
      select :header.orderNumber, p.ITEM_CODE, l.QUANTITY
        from EDI_LINES l
        join PARTNER_ITEMS p on p.PARTNER_CODE = l.ITEM and p.PARTNER = :header.partner
       where l.MESSAGE_ID = :header.messageId;
end-proc;
