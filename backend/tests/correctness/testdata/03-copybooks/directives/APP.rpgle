**FREE
/copy copybooks/order.rpgleinc
/include copybooks/customer.rpgleinc      the customer
/COPY 'copybooks/tax rates.rpgleinc'
/Include COPYBOOKS/Item.rpgleinc

postOrder();
loadCustomer();
*inlr = *on;
