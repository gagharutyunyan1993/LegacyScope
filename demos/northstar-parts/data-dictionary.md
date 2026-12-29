# Data dictionary

This dictionary describes the tables expected by the demo programs. LegacyScope derives tables and columns from source code, and the demo omits table definitions.

All columns are `NOT NULL`. The programs use commitment control, so the tables must be journaled. The job's library list determines their library.

## CUSTOMERS

One row for every customer.

| Column | Type | Meaning |
|---|---|---|
| `ID` | `INTEGER` | Customer number. Primary key |
| `NAME` | `CHAR(40)` | Company name |
| `CREDIT_LIMIT` | `DECIMAL(9,2)` | Maximum outstanding balance. See the [planned change](business-scenario.md#the-change) |
| `CURRENT_BALANCE` | `DECIMAL(9,2)` | Outstanding balance maintained by the receivables system |

Read by `CREDITCHK` and `LIMITRPT`.

## ORDERS

One row for every registered order.

| Column | Type | Meaning |
|---|---|---|
| `ID` | `INTEGER` | Unique order number. Primary key |
| `CUSTOMER_ID` | `INTEGER` | The customer, `CUSTOMERS.ID` |
| `SKU` | `CHAR(15)` | The ordered part, `STOCK.SKU` |
| `QUANTITY` | `INTEGER` | Number of pieces |
| `AMOUNT` | `DECIMAL(9,2)` | Value of the order |
| `STATUS` | `CHAR(10)` | `APPROVED` or `ON_HOLD` |

Written by `BOOKORDER`, which also sets the status. `RECHECK` reads the amount and sets the status.

`ORDERS` has no foreign key to `CUSTOMERS`. `BOOKORDER` inserts the order first and rolls it back if the customer does not exist.

## ORDER_HOLDS

One row for every order on hold.

| Column | Type | Meaning |
|---|---|---|
| `ORDER_ID` | `INTEGER` | The order, `ORDERS.ID`. Primary key |
| `CUSTOMER_ID` | `INTEGER` | The customer, `CUSTOMERS.ID` |
| `REASON` | `CHAR(10)` | `CREDIT`: the credit limit is exceeded |
| `HELD_AT` | `TIMESTAMP` | Time the order was put on hold |

Written by `HOLDORDER`. `RECHECK` reads it and deletes the holds of released orders.

## STOCK

One row for every part.

| Column | Type | Meaning |
|---|---|---|
| `SKU` | `CHAR(15)` | Part number. Primary key |
| `AVAILABLE` | `INTEGER` | Unreserved stock quantity |

Changed by `RESERVE`.

## EDI_STAGE

One row for every EDI 850 message awaiting booking or [operator review](business-scenario.md#edi-messages-that-need-a-check). The EDI translator parses incoming messages into these columns.

| Column | Type | Meaning |
|---|---|---|
| `MESSAGE_ID` | `CHAR(20)` | Number of the message. Primary key |
| `ORDER_ID` | `INTEGER` | Order number assigned by the translator. It may already exist in `ORDERS` |
| `CUSTOMER_ID` | `INTEGER` | The customer, `CUSTOMERS.ID` |
| `SKU` | `CHAR(15)` | The ordered part |
| `QUANTITY` | `INTEGER` | Number of pieces |
| `AMOUNT` | `DECIMAL(9,2)` | Value of the order |

`EDI850` reads the messages and deletes those whose orders it has booked successfully. It leaves duplicate order numbers in the staging table for review.
