# Expected impact

This document shows what LegacyScope must answer for six changes in this project. The tables were worked out from the sources by hand, following the [rules of the impact analysis](../../docs/impact-analysis.md). They were not copied from a report. The test `backend/tests/demo` reads them and compares them with the real results, including every step of every path.

| Target of the change | Affected | Greatest distance |
|---|---:|---:|
| `column:CUSTOMERS.CREDIT_LIMIT` | 9 | 4 |
| `program:CREDITCHK` | 6 | 3 |
| `procedure:CREDITCHK.LOADLIMIT` | 7 | 3 |
| `column:STOCK.AVAILABLE` | 5 | 4 |
| `file:credit.rpgleinc` | 6 | 3 |
| `program:EDIIMPORT` | 0 | 0 |

`impact.complete` is `true` for all of them: nothing in the project gets a diagnostic.

**How to read the tables.** Distance 1 is a direct dependency, everything above is indirect. "Reason" names the previous step, which is either the target or another row of the same table, so the path of every row can be followed back to the target. "Evidence" is the statement that proves the step. A program that *contains* an affected procedure is affected, too. Ownership is no dependency, so the program has the same distance and the same evidence as the procedure.

## column:CUSTOMERS.CREDIT_LIMIT

The main scenario: the data type of the [credit limit changes](business-scenario.md#the-change).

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

Here the arrows show how the change spreads, against the direction of the dependencies. The labels contain the distance and the lines in the program to which the arrow leads. The blue and orange programs are the longest path: a change of the column reaches the EDI import through four statements in four programs.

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

`HOLDORDER` and `RESERVE` are not in the list. `BOOKORDER` calls them, so `BOOKORDER` depends on them, and not the other way round.

## program:CREDITCHK

For example, the program gets another parameter. Every caller must be changed, and their callers must be tested.

| Distance | Affected | Reason | Evidence |
|---:|---|---|---|
| 1 | `program:BOOKORDER` | CALLS `program:CREDITCHK` | [BOOKORDER.sqlrpgle:57](src/BOOKORDER.sqlrpgle#L57) |
| 1 | `program:RECHECK` | CALLS `program:CREDITCHK` | [RECHECK.sqlrpgle:46](src/RECHECK.sqlrpgle#L46) |
| 2 | `program:EDI850` | CALLS `program:BOOKORDER` | [EDI850.sqlrpgle:51-52](src/EDI850.sqlrpgle#L51-L52) |
| 2 | `program:NIGHTRUN` | CALLS `program:RECHECK` | [NIGHTRUN.rpgle:17](src/NIGHTRUN.rpgle#L17) |
| 2 | `program:ORDENTRY` | CALLS `program:BOOKORDER` | [ORDENTRY.rpgle:22](src/ORDENTRY.rpgle#L22) |
| 3 | `program:EDIIMPORT` | CALLS `program:EDI850` | [EDIIMPORT.rpgle:17](src/EDIIMPORT.rpgle#L17) |

`LoadLimit` is a part of the program that changes, so it is not listed.

## procedure:CREDITCHK.LOADLIMIT

For example, the procedure reads the limit from another table. The program that contains it changes with it and has the distance 0. This is the only row without evidence.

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

The statement in `RESERVE` reads, compares and updates the column. A path contains only one of these dependencies, the one with the lowest number. The nightly batch is not affected, because orders on hold keep their stock.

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

`CREDITCHK` does not include the copybook. It describes its parameters itself, with `dcl-pi`. If the prototype changes, `CREDITCHK` must be changed as well, but no line of code connects the two, so LegacyScope cannot show it.

## program:EDIIMPORT

Nothing in the project calls this program: the job scheduler starts it. The list is empty, and that is a result, not an error.
