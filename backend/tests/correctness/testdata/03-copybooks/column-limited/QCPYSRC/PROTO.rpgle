00010 * Prototypes for orders
00020
00030  dcl-c ORDER_PROGRAM 'POSTORD';                                              240115
00040  dcl-pr postOrder extpgm(ORDER_PROGRAM);                                     240115
00050    state char(1) const;
00060  end-pr;
00070 /copy QCPYSRC,TYPES
