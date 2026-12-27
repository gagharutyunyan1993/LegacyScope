**FREE
dcl-ds CUSTINFO ext;
end-ds;
dcl-ds rates ext extname('TAXRATES') end-ds;
dcl-ds defaults ext inz(*extdft) extname('DEFAULTS') qualified end-ds;
*inlr = *on;
