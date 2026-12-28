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

An order is one transaction. If a step fails, the order, its stock and its hold are all undone.

## EDI messages that need a check

An EDI message is deleted in a transaction of its own, after its order was booked. All other messages stay in `EDI_STAGE`:

| Result of `BOOKORDER` | Message | Counted as |
|---|---|---|
| `APPROVED`, `ON_HOLD` | Deleted | Booked |
| `APPROVED`, `ON_HOLD`, but the deletion fails | Stays | To check |
| `DUPLICATE`, `REJECTED`, `NO_STOCK`, `NO_ACCOUNT`, `ERROR` | Stays | To check |

`EDIIMPORT` shows both numbers after every run. A message that stays is tried again by the next run. This helps if, for example, new stock has arrived. It never helps with a `DUPLICATE`: the number of the order already exists, and the program cannot know why. An operator compares the message with the row in `ORDERS` that has the same number: customer, part, quantity and amount.

**The same order was delivered twice.** All values are equal. Either the partner has sent the message again, or an earlier run was interrupted after it had booked the order and before it could delete the message. The order must not be booked a second time, so the operator deletes the message.

**Two different orders have the same number.** At least one value is different:

| | Registered order | New message |
|---|---|---|
| Order | 1001 | 1001 |
| Customer | 500 | 900 |
| Part | `BEARING-01` | `BELT-02` |
| Amount | 250 | 8,500 |

If the program deleted this message, the order of customer 900 would be lost without a trace. The operator finds out where the number comes from and gives the message a free one. The next run then books it.

After an interrupted import, the next run books the remaining messages, but it does not repair everything by itself: a message whose order is already booked waits for the operator.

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
- `EDIIMPORT` only shows how many messages need a check. There is no list of them and no program for the operator, who works directly with the tables.
- Clerks would use a display. Here, `ORDENTRY` receives the values as parameters.
