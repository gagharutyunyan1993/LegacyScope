# Northstar Parts

Northstar Parts is a demo project for LegacyScope: the order processing of an invented distributor of industrial components that runs its business on IBM i. It consists of ten RPGLE programs, two copybooks and five Db2 for i tables.

The question it answers: **what happens if the column `CUSTOMERS.CREDIT_LIMIT` changes?** The column is read in two places. The change concerns nine programs and procedures, among them the import of electronic orders, which is four steps away and never mentions a credit limit.

| Document | Contents |
|---|---|
| [Business scenario](business-scenario.md) | The company, how orders are processed, and why the credit limit changes |
| [Data dictionary](data-dictionary.md) | Tables, columns and data types |
| [Expected impact](expected-impact.md) | The results for six changes, with the lines of code that prove them |

## Architecture

An arrow leads from the code that uses something to what is used.

```mermaid
flowchart TD
    ORDENTRY[ORDENTRY<br>manual orders] --> BOOKORDER
    EDIIMPORT[EDIIMPORT<br>starts the import] --> EDI850[EDI850<br>electronic orders]
    EDI850 --> BOOKORDER[BOOKORDER<br>registers an order]

    BOOKORDER --> CREDITCHK[CREDITCHK<br>credit decision]
    BOOKORDER --> HOLDORDER[HOLDORDER<br>puts an order on hold]
    BOOKORDER --> RESERVE[RESERVE<br>takes stock]

    NIGHTRUN[NIGHTRUN<br>nightly batch] --> RECHECK[RECHECK<br>checks held orders]
    RECHECK --> CREDITCHK

    CREDITCHK --> LOADLIMIT[Procedure LoadLimit]
    LOADLIMIT --> CUSTOMERS[(CUSTOMERS)]
    LIMITRPT[LIMITRPT<br>credit limit report] --> CUSTOMERS

    BOOKORDER --> ORDERS[(ORDERS)]
    RECHECK --> ORDERS
    HOLDORDER --> ORDER_HOLDS[(ORDER_HOLDS)]
    RECHECK --> ORDER_HOLDS
    RESERVE --> STOCK[(STOCK)]
    EDI850 --> EDI_STAGE[(EDI_STAGE)]

    style CUSTOMERS fill:#ef4444,color:#fff
    style CREDITCHK fill:#2563eb,color:#fff
    style LOADLIMIT fill:#2563eb,color:#fff
```

The copybook `orders.rpgleinc` contains the results of an order and the prototypes of the order programs. `credit.rpgleinc` contains the prototype of `CREDITCHK`; the programs that ask for a credit decision include it.

## Try it

Run the commands in the directory `backend/` of this repository. In PowerShell, write each command on one line, without the `\`.

All programs, tables and dependencies:

```bash
go run ./cmd/legacyscope analyze \
  ../demos/northstar-parts/src \
  --name "Northstar Parts"
```

What a change of the credit limit affects:

```bash
go run ./cmd/legacyscope impact \
  ../demos/northstar-parts/src \
  --name "Northstar Parts" \
  --target column:CUSTOMERS.CREDIT_LIMIT
```

The answer is the list `impact.items` at the end of the report. Its `path` refers to entries of `dependencies`, and each of these names a file and its lines in `evidence`. [Expected impact](expected-impact.md) shows the same in readable form.

## What this project is not

- All names, numbers and rules are invented.
- It is made for static analysis. It is no complete system: there are no table definitions, no displays, no CL and no EDI translator.
- **It has never been compiled or run on IBM i.** The code follows the documentation of IBM, but no compiler has checked it.

The test `backend/tests/demo` compares the analysis with these documents.
