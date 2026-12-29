# Northstar Parts

Northstar Parts is a fictional industrial parts distributor whose order processing runs on IBM i. The demo includes ten RPGLE programs, two copybooks and five Db2 for i tables.

**What happens if `CUSTOMERS.CREDIT_LIMIT` changes?** Two places in the code read the column. Nine programs and procedures may be affected, including the EDI import, which is four steps away and never references the credit limit directly.

| Document | Contents |
|---|---|
| [Business scenario](business-scenario.md) | The company, how orders are processed, and why the credit limit changes |
| [Data dictionary](data-dictionary.md) | Tables, columns and data types |
| [Expected impact](expected-impact.md) | The results for six changes, with the lines of code that prove them |

## Architecture

Arrows point from callers and data consumers to their dependencies.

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

The `orders.rpgleinc` copybook defines the order result codes and program prototypes. Programs that request a credit decision include `credit.rpgleinc`, which declares the prototype for `CREDITCHK`.

## Try it

Run these commands from `backend/`. In PowerShell, put each command on a single line and omit the `\`.

Analyze the entire project.

```bash
go run ./cmd/legacyscope analyze \
  ../demos/northstar-parts/src \
  --name "Northstar Parts"
```

Find what a credit limit change may affect.

```bash
go run ./cmd/legacyscope impact \
  ../demos/northstar-parts/src \
  --name "Northstar Parts" \
  --target column:CUSTOMERS.CREDIT_LIMIT
```

The `impact.items` list at the end of the report gives each affected entity and its dependency path. Each dependency in the path includes a source file and line range in `evidence`. See [Expected impact](expected-impact.md) for the corresponding results in a table.

## What this project is not

- All names, numbers and rules are invented.
- The demo is designed for static analysis and omits table definitions, displays, CL programs and the EDI translator.
- **The code has never been compiled or run on IBM i.** It follows IBM's documentation.

Tests in `backend/tests/demo` verify the analyzer's output against these documents.
