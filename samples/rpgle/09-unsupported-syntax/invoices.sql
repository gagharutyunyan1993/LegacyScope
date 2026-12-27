-- SQL scripts are not supported in v0.1.0, so this file is listed but not read.
create table INVOICES (
  INVOICE_ID integer not null primary key,
  TOTAL decimal(11, 2) not null,
  STATUS char(1) not null
);
