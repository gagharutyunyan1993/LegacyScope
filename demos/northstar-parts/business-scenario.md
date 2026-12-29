# Business scenario

## The company

Northstar Parts sells bearings, seals and drive belts to factories. About 4,000 customers buy on credit: they receive the goods first and pay later. Its order processing system has evolved over many years on IBM i. Most of the original developers have left.

## How an order is processed

1. **An order arrives.** A clerk enters it in `ORDENTRY`, or it arrives as an EDI 850 message. A third-party EDI translator writes messages to `EDI_STAGE`. Every 15 minutes, `EDIIMPORT` starts `EDI850` to process the pending messages in sequence.
2. **The order is registered.** Both entry points call `BOOKORDER`, which stores the order and reserves stock through `RESERVE`. Orders with insufficient stock are rejected.
3. **The credit is checked.** `CREDITCHK` compares the order amount with the customer's available credit.
4. **The order is approved or put on hold.** `HOLDORDER` records the reason for the hold. Held orders retain their stock reservation until release.
5. **Held orders are checked again.** Every night, after the day's payments have been posted, `NIGHTRUN` starts `RECHECK`. It releases orders that now fit within the credit limit, starting with the oldest hold.

Once a week, the credit department runs `LIMITRPT` to print a list of customers who have used at least 80% of their credit limit.

Each order is processed in a single transaction. If a step fails, the order, stock reservation and hold record are rolled back.

## EDI messages that need a check

After an order is booked, its EDI message is deleted in a separate transaction. Messages that cannot be processed or deleted remain in `EDI_STAGE`.

| Result of `BOOKORDER` | Message | Counted as |
|---|---|---|
| `APPROVED`, `ON_HOLD` | Deleted | Booked |
| `APPROVED`, `ON_HOLD`, but the deletion fails | Stays | To check |
| `DUPLICATE`, `REJECTED`, `NO_STOCK`, `NO_ACCOUNT`, `ERROR` | Stays | To check |

`EDIIMPORT` reports both counts after every run. The next run retries any remaining messages. A new stock delivery may resolve a shortage, for example. A `DUPLICATE` requires an operator to compare the customer, part, quantity and amount in the message with the existing `ORDERS` row. The program cannot determine why the order number appears twice.

**The same order was delivered twice.** All values match. The partner may have resent the message, or an earlier import may have stopped after booking the order but before deleting the message. The operator deletes the duplicate message to prevent a second booking.

**Two different orders have the same number.** At least one value is different:

| | Registered order | New message |
|---|---|---|
| Order | 1001 | 1001 |
| Customer | 500 | 900 |
| Part | `BEARING-01` | `BELT-02` |
| Amount | 250 | 8,500 |

Deleting the message would lose customer 900's order. The operator investigates the conflicting order number and assigns an unused number to the new message. The next import books it.

After an interrupted import, the next run can book the remaining new orders. Messages for orders that have already been booked require an operator's review.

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

The rule is implemented in [`CREDITCHK`](src/CREDITCHK.sqlrpgle#L29-L34).

## The change

`CUSTOMERS.CREDIT_LIMIT` is a `DECIMAL(9,2)` with a maximum value of 9,999,999.99. Northstar Parts has signed a wind turbine manufacturer as a customer and agreed to a credit limit of 15 million. The column must change to `DECIMAL(13,2)`. `CURRENT_BALANCE` needs the same change to accommodate the customer's potential debt. The same statements use both columns, so the following analysis focuses on the credit limit.

Before changing the column, the developer needs to answer these questions.

- Which programs use the column, and in which lines?
- Which programs depend on it indirectly?
- Could the change affect EDI orders? A failure there could disrupt orders from the largest customers.
- What must be tested?

A text search for `CREDIT_LIMIT` finds `CREDITCHK` and `LIMITRPT`. The other affected programs are reached through dependencies. See [Expected impact](expected-impact.md).

### What a developer would do with the answer

Reading the source files identified by LegacyScope gives the following change and test plan.

| Program | Work |
|---|---|
| `CREDITCHK` | Widen the `packed(9:2)` fields and `LoadLimit` parameters. Increase the size of `availableCredit`, currently `packed(11:2)`, to accommodate the new values |
| `LIMITRPT` | Widen the `packed(9:2)` field in the `customer` data structure and the printed column |
| `BOOKORDER`, `RECHECK`, `EDI850`, `EDIIMPORT`, `NIGHTRUN`, `ORDENTRY` | Test their handling of the credit decision |
| `HOLDORDER`, `RESERVE` | No credit limit changes required |

## Simplifications

- The external accounts receivable system maintains `CURRENT_BALANCE`. Multiple orders for the same customer are therefore checked against the same balance until that system posts them. A production system would also need to reserve the credit.
- An order has one part and one currency.
- `EDIIMPORT` reports the number of messages requiring review. The operator works directly with the tables.
- `ORDENTRY` takes its input as parameters. A production system would provide a display for clerks.
