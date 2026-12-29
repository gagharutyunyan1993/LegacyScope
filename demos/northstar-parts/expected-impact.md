# Expected impact

These are the expected results for six changes to Northstar Parts. The tables were derived by hand from the source code and the [impact analysis rules](../../docs/impact-analysis.md). Tests in `backend/tests/demo` compare each result against the analyzer, including every dependency in each path.

| Target of the change | Affected | Greatest distance |
|---|---:|---:|
| `column:CUSTOMERS.CREDIT_LIMIT` | 9 | 4 |
| `program:CREDITCHK` | 6 | 3 |
| `procedure:CREDITCHK.LOADLIMIT` | 7 | 3 |
| `column:STOCK.AVAILABLE` | 5 | 4 |
| `file:credit.rpgleinc` | 6 | 3 |
| `program:EDIIMPORT` | 0 | 0 |

`impact.complete` is `true` for all six targets. The project produces no diagnostics.

Distance 1 means a direct dependency. Higher distances indicate indirect dependencies. The **Reason** column names the preceding step toward the target, and **Evidence** links to the source statement supporting that step. A program containing an affected procedure is also affected. Ownership adds no dependency step, so the program inherits the procedure's distance and evidence.

## column:CUSTOMERS.CREDIT_LIMIT

The main scenario changes the data type of the [credit limit](business-scenario.md#the-change).

```mermaid
flowchart BT
    LIMIT[(CUSTOMERS.CREDIT_LIMIT)]
    LIMIT -->|"1 · lines 45–49"| CREDITCHK[CREDITCHK<br>procedure LoadLimit]
    LIMIT -->|"1 · lines 29–36"| LIMITRPT[LIMITRPT]
    CREDITCHK -->|"2 · line 57"| BOOKORDER[BOOKORDER]
    CREDITCHK -->|"2 · line 46"| RECHECK[RECHECK]
    BOOKORDER -->|"3 · lines 51–52"| EDI850[EDI850]
    BOOKORDER -->|"3 · line 22"| ORDENTRY[ORDENTRY]
    RECHECK -->|"3 · line 17"| NIGHTRUN[NIGHTRUN]
    EDI850 -->|"4 · line 17"| EDIIMPORT[EDIIMPORT]

    style LIMIT fill:#ef4444,color:#fff
    style CREDITCHK fill:#2563eb,color:#fff
    style BOOKORDER fill:#f59e0b,color:#111
    style EDI850 fill:#f59e0b,color:#111
    style EDIIMPORT fill:#f59e0b,color:#111
```

The arrows follow the spread of the change in the reverse dependency direction. Each label shows the distance and source lines in the affected program. The blue and orange nodes mark the longest path, through four statements in four programs to the EDI import.

| Distance | Affected | Reason | Evidence |
|---:|---|---|---|
| 1 | `procedure:CREDITCHK.LOADLIMIT` | READS `column:CUSTOMERS.CREDIT_LIMIT` | [CREDITCHK.sqlrpgle:45-49](src/CREDITCHK.sqlrpgle#L45-L49) |
| 1 | `program:CREDITCHK` | contains `procedure:CREDITCHK.LOADLIMIT` | [CREDITCHK.sqlrpgle:45-49](src/CREDITCHK.sqlrpgle#L45-L49) |
| 1 | `program:LIMITRPT` | READS `column:CUSTOMERS.CREDIT_LIMIT` | [LIMITRPT.sqlrpgle:29-36](src/LIMITRPT.sqlrpgle#L29-L36) |
| 2 | `program:BOOKORDER` | CALLS `program:CREDITCHK` | [BOOKORDER.sqlrpgle:57](src/BOOKORDER.sqlrpgle#L57) |
| 2 | `program:RECHECK` | CALLS `program:CREDITCHK` | [RECHECK.sqlrpgle:46](src/RECHECK.sqlrpgle#L46) |
| 3 | `program:EDI850` | CALLS `program:BOOKORDER` | [EDI850.sqlrpgle:51-52](src/EDI850.sqlrpgle#L51-L52) |
| 3 | `program:NIGHTRUN` | CALLS `program:RECHECK` | [NIGHTRUN.rpgle:17](src/NIGHTRUN.rpgle#L17) |
| 3 | `program:ORDENTRY` | CALLS `program:BOOKORDER` | [ORDENTRY.rpgle:22](src/ORDENTRY.rpgle#L22) |
| 4 | `program:EDIIMPORT` | CALLS `program:EDI850` | [EDIIMPORT.rpgle:17](src/EDIIMPORT.rpgle#L17) |

`HOLDORDER` and `RESERVE` are outside the affected set because they are dependencies of `BOOKORDER`.

## program:CREDITCHK

Adding a required parameter to the program would require changes to its direct callers and testing of their callers.

| Distance | Affected | Reason | Evidence |
|---:|---|---|---|
| 1 | `program:BOOKORDER` | CALLS `program:CREDITCHK` | [BOOKORDER.sqlrpgle:57](src/BOOKORDER.sqlrpgle#L57) |
| 1 | `program:RECHECK` | CALLS `program:CREDITCHK` | [RECHECK.sqlrpgle:46](src/RECHECK.sqlrpgle#L46) |
| 2 | `program:EDI850` | CALLS `program:BOOKORDER` | [EDI850.sqlrpgle:51-52](src/EDI850.sqlrpgle#L51-L52) |
| 2 | `program:NIGHTRUN` | CALLS `program:RECHECK` | [NIGHTRUN.rpgle:17](src/NIGHTRUN.rpgle#L17) |
| 2 | `program:ORDENTRY` | CALLS `program:BOOKORDER` | [ORDENTRY.rpgle:22](src/ORDENTRY.rpgle#L22) |
| 3 | `program:EDIIMPORT` | CALLS `program:EDI850` | [EDIIMPORT.rpgle:17](src/EDIIMPORT.rpgle#L17) |

`LoadLimit` is part of the changed program itself and is excluded from the affected set.

## procedure:CREDITCHK.LOADLIMIT

Suppose the procedure starts reading the limit from another table. Its owning program is affected at distance 0, the only row without evidence.

| Distance | Affected | Reason | Evidence |
|---:|---|---|---|
| 0 | `program:CREDITCHK` | contains `procedure:CREDITCHK.LOADLIMIT` | |
| 1 | `program:BOOKORDER` | CALLS `program:CREDITCHK` | [BOOKORDER.sqlrpgle:57](src/BOOKORDER.sqlrpgle#L57) |
| 1 | `program:RECHECK` | CALLS `program:CREDITCHK` | [RECHECK.sqlrpgle:46](src/RECHECK.sqlrpgle#L46) |
| 2 | `program:EDI850` | CALLS `program:BOOKORDER` | [EDI850.sqlrpgle:51-52](src/EDI850.sqlrpgle#L51-L52) |
| 2 | `program:NIGHTRUN` | CALLS `program:RECHECK` | [NIGHTRUN.rpgle:17](src/NIGHTRUN.rpgle#L17) |
| 2 | `program:ORDENTRY` | CALLS `program:BOOKORDER` | [ORDENTRY.rpgle:22](src/ORDENTRY.rpgle#L22) |
| 3 | `program:EDIIMPORT` | CALLS `program:EDI850` | [EDIIMPORT.rpgle:17](src/EDIIMPORT.rpgle#L17) |

## column:STOCK.AVAILABLE

For example, the stock is counted in boxes instead of pieces.

| Distance | Affected | Reason | Evidence |
|---:|---|---|---|
| 1 | `program:RESERVE` | READS `column:STOCK.AVAILABLE` | [RESERVE.sqlrpgle:18-22](src/RESERVE.sqlrpgle#L18-L22) |
| 2 | `program:BOOKORDER` | CALLS `program:RESERVE` | [BOOKORDER.sqlrpgle:50](src/BOOKORDER.sqlrpgle#L50) |
| 3 | `program:EDI850` | CALLS `program:BOOKORDER` | [EDI850.sqlrpgle:51-52](src/EDI850.sqlrpgle#L51-L52) |
| 3 | `program:ORDENTRY` | CALLS `program:BOOKORDER` | [ORDENTRY.rpgle:22](src/ORDENTRY.rpgle#L22) |
| 4 | `program:EDIIMPORT` | CALLS `program:EDI850` | [EDIIMPORT.rpgle:17](src/EDIIMPORT.rpgle#L17) |

The statement in `RESERVE` reads, compares and updates the column. The path uses the dependency with the lowest number. Held orders retain their reserved stock, so the nightly batch is unaffected.

## file:credit.rpgleinc

For example, the prototype in the copybook changes.

| Distance | Affected | Reason | Evidence |
|---:|---|---|---|
| 1 | `program:BOOKORDER` | INCLUDES `file:credit.rpgleinc` | [BOOKORDER.sqlrpgle:9](src/BOOKORDER.sqlrpgle#L9) |
| 1 | `program:RECHECK` | INCLUDES `file:credit.rpgleinc` | [RECHECK.sqlrpgle:9](src/RECHECK.sqlrpgle#L9) |
| 2 | `program:EDI850` | CALLS `program:BOOKORDER` | [EDI850.sqlrpgle:51-52](src/EDI850.sqlrpgle#L51-L52) |
| 2 | `program:NIGHTRUN` | CALLS `program:RECHECK` | [NIGHTRUN.rpgle:17](src/NIGHTRUN.rpgle#L17) |
| 2 | `program:ORDENTRY` | CALLS `program:BOOKORDER` | [ORDENTRY.rpgle:22](src/ORDENTRY.rpgle#L22) |
| 3 | `program:EDIIMPORT` | CALLS `program:EDI850` | [EDIIMPORT.rpgle:17](src/EDIIMPORT.rpgle#L17) |

`CREDITCHK` declares its own parameters with `dcl-pi`. A prototype change may require a corresponding update to `CREDITCHK`, which LegacyScope cannot infer because the program does not include the copybook.

## program:EDIIMPORT

The job scheduler starts this program. It has no callers in the project, so the affected set is empty.
