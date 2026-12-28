# Data dictionary

LegacyScope does not read table definitions, so the project contains none. This document describes the tables that the programs expect.

All columns are `NOT NULL`. The tables must be journaled, because the programs use commitment control. Their library comes from the library list of the job.

## CUSTOMERS

One row for every customer.

| Column | Type | Meaning |
|---|---|---|
| `ID` | `INTEGER` | Number of the customer. Primary key |
| `NAME` | `CHAR(40)` | Name of the company |
| `CREDIT_LIMIT` | `DECIMAL(9,2)` | Highest amount that the customer may owe. The [planned change](business-scenario.md#the-change) concerns this column |
| `CURRENT_BALANCE` | `DECIMAL(9,2)` | Amount that the customer owes now. The receivables system maintains it |

Read by `CREDITCHK` and `LIMITRPT`.

## ORDERS

One row for every registered order.

| Column | Type | Meaning |
|---|---|---|
| `ID` | `INTEGER` | Number of the order. Primary key, so no number can be used twice |
| `CUSTOMER_ID` | `INTEGER` | The customer, `CUSTOMERS.ID` |
| `SKU` | `CHAR(15)` | The ordered part, `STOCK.SKU` |
| `QUANTITY` | `INTEGER` | Number of pieces |
| `AMOUNT` | `DECIMAL(9,2)` | Value of the order |
| `STATUS` | `CHAR(10)` | `APPROVED` or `ON_HOLD` |

Written by `BOOKORDER`, which also sets the status. `RECHECK` reads the amount and sets the status.

There is no foreign key to `CUSTOMERS`: `BOOKORDER` stores the order first and undoes it if the customer does not exist.

## ORDER_HOLDS

One row for every order on hold.

| Column | Type | Meaning |
|---|---|---|
| `ORDER_ID` | `INTEGER` | The order, `ORDERS.ID`. Primary key |
| `CUSTOMER_ID` | `INTEGER` | The customer, `CUSTOMERS.ID` |
| `REASON` | `CHAR(10)` | `CREDIT`: the credit limit is exceeded |
| `HELD_AT` | `TIMESTAMP` | Start of the hold |

Written by `HOLDORDER`. `RECHECK` reads it and deletes the holds of released orders.

## STOCK

One row for every part.

| Column | Type | Meaning |
|---|---|---|
| `SKU` | `CHAR(15)` | Number of the part. Primary key |
| `AVAILABLE` | `INTEGER` | Pieces that no order has reserved yet |

Changed by `RESERVE`.

## EDI_STAGE

One row for every received EDI 850 message that is not booked yet or [needs a check](business-scenario.md#edi-messages-that-need-a-check). The EDI translator fills it and has already split the messages into columns.

| Column | Type | Meaning |
|---|---|---|
| `MESSAGE_ID` | `CHAR(20)` | Number of the message. Primary key |
| `ORDER_ID` | `INTEGER` | Number for the new order, given by the translator. It can already exist in `ORDERS` |
| `CUSTOMER_ID` | `INTEGER` | The customer, `CUSTOMERS.ID` |
| `SKU` | `CHAR(15)` | The ordered part |
| `QUANTITY` | `INTEGER` | Number of pieces |
| `AMOUNT` | `DECIMAL(9,2)` | Value of the order |

`EDI850` reads the messages and deletes those whose orders it has booked. It never deletes a message with a number that already exists.
