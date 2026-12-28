# Business scenario

## The company

Northstar Parts sells bearings, seals and drive belts to factories. About 4,000 customers buy on credit: they receive the goods first and pay later. The order processing runs on IBM i, has grown for many years, and most of the people who wrote it have left.

## How an order is processed

1. **An order arrives.** A clerk types it in (`ORDENTRY`), or it comes as an EDI 850 message. The EDI translator, a product of another company, writes such messages to the table `EDI_STAGE`. Every 15 minutes, `EDIIMPORT` starts `EDI850`, which books them one after the other.
2. **The order is registered.** Both ways lead to `BOOKORDER`. It stores the order and takes the stock (`RESERVE`). Without enough stock, the order is refused.
3. **The credit is checked.** `CREDITCHK` compares the amount with the available credit of the customer.
4. **The order is approved or put on hold.** `HOLDORDER` stores the reason for a hold. The order keeps its stock, so nothing is missing when it is released.
5. **Held orders are checked again.** Every night, after the payments of the day were posted, `NIGHTRUN` starts `RECHECK`. It releases the orders that now fit into the limit, the oldest hold first.

Once a week, the credit department prints `LIMITRPT`: the customers who have used at least 80 % of their limit.

An order is one transaction. If a step fails, the order, its stock and its hold are all undone. An EDI message is deleted only when its order is registered, so an interrupted import can simply run again: orders that are already there are recognized by their number.

## The credit rule

```text
available credit = credit limit - current balance

order amount <= available credit   approved
order amount >  available credit   on hold
```

| Credit limit | Balance | Available credit | Order amount | Decision |
|---:|---:|---:|---:|---|
| 10,000 | 6,000 | 4,000 | 2,500 | `APPROVED` |
| 10,000 | 6,000 | 4,000 | 4,000 | `APPROVED` |
| 10,000 | 6,000 | 4,000 | 4,001 | `ON_HOLD` |
| 10,000 | 10,000 | 0 | 100 | `ON_HOLD` |

The rule is in one place only, in [`CREDITCHK`](src/CREDITCHK.sqlrpgle#L29-L34).

## The change

`CUSTOMERS.CREDIT_LIMIT` is a `DECIMAL(9,2)`, so no limit can be higher than 9,999,999.99. Northstar Parts has won a manufacturer of wind turbines as a customer and has agreed on a limit of 15 million. The column must become a `DECIMAL(13,2)`. The same is true for `CURRENT_BALANCE`, because the customer may then owe more than ten million. Both columns are used by the same statements, so this document only follows the limit.

This looks like a small change of one column. Before anybody touches it, the developer has to know:

- Which programs use the column, and in which lines?
- Which programs depend on it indirectly?
- Does the change concern the import of EDI orders? A mistake there would stop the orders of the largest customers.
- What must be tested?

A text search for `CREDIT_LIMIT` finds `CREDITCHK` and `LIMITRPT`, and nothing about the other programs. The complete answer is in [Expected impact](expected-impact.md).

### What a developer would do with the answer

LegacyScope shows what may be affected. The following conclusions are drawn by reading the code that it points to:

| Program | Work |
|---|---|
| `CREDITCHK` | Change. The limit is kept in fields with the type `packed(9:2)`, also in the parameters of `LoadLimit`. `availableCredit`, a `packed(11:2)`, must have room for the new type, too |
| `LIMITRPT` | Change. The field in the data structure `customer` is `packed(9:2)`, and the printed column must be wide enough |
| `BOOKORDER`, `RECHECK`, `EDI850`, `EDIIMPORT`, `NIGHTRUN`, `ORDENTRY` | Test. They only receive the decision |
| `HOLDORDER`, `RESERVE` | Nothing. `BOOKORDER` calls them, but they do not depend on the limit |

## Simplifications

- `CURRENT_BALANCE` belongs to the receivables system, which is not part of this project. No program here changes it. Several orders of one customer are therefore checked against the same balance until that system posts them. A real system would have to reserve the credit, too.
- An order has one part and one currency.
- Refused EDI orders stay in `EDI_STAGE` and are tried again by the next run. Nobody is informed about them.
- Clerks would use a display. Here, `ORDENTRY` receives the values as parameters.
