# Demo walkthrough

Explore [Northstar Parts](../demos/northstar-parts/README.md), a fictional distributor of industrial components, in about three minutes. Which parts of its order-processing system could be affected by a higher customer credit limit?

| Scenario | Shows | Time |
|---|---|---:|
| [A. Understand the system](#a-understand-the-system) | Programs, tables, and the code behind an arrow | 45 s |
| [B. Trace a change](#b-trace-a-change) | Which programs a change may affect, and why | 60 s |
| [C. Compare changes](#c-compare-changes) | Different changes, and an empty result | 40 s |
| [D. Understand incomplete analysis](#d-understand-incomplete-analysis) | Diagnostics and analysis gaps | 35 s |

## Before you start

From the repository root, use [Node.js](https://nodejs.org/) 22.12 or later.

```bash
cd frontend
npm ci
npm run dev
```

Open the address printed by the development server. Northstar Parts loads with all the results for scenarios A to C.

For scenario D, build the [CLI](../README.md#analyze-your-own-project) and run the following from `backend/`.

```bash
./legacyscope impact ../samples/rpgle/06-native-files --name "Native files" --target table:CURRATES --output native-files.json
```

In Windows PowerShell, the command begins with `.\legacyscope.exe`. Without Go, use the stored report [`06-native-files-impact.json`](../frontend/tests/fixtures/06-native-files-impact.json) instead. The stored result has the same warnings and targets a column of `CURRATES`, with the table shown between the target and program.

## A. Understand the system

![The overview of Northstar Parts: ten programs and five tables, connected by arrows. Numbers on the arrows say how many dependencies they stand for.](images/dependency-overview.png)

1. The **Overview** shows ten programs and five tables. Arrows run from programs to the entities they call or use, with a label for the number of grouped dependencies.

   > Manual orders enter through `ORDENTRY` and electronic orders through `EDIIMPORT`. Both paths reach `BOOKORDER`.

2. Select **CREDITCHK** in the list on the left. Its neighbors remain highlighted, and the inspector lists its callers (`BOOKORDER` and `RECHECK`) and the `CUSTOMERS` table it uses.

3. Select the arrow from `CREDITCHK` to `CUSTOMERS`, or its number **4**. The inspector lists four dependencies.

| Dependency | Evidence | Identifier |
|---|---|---|
| Reads `CUSTOMERS.CREDIT_LIMIT` | `CREDITCHK.sqlrpgle`, lines 45–49 | `dep:4` |
| Reads `CUSTOMERS.CURRENT_BALANCE` | `CREDITCHK.sqlrpgle`, lines 45–49 | `dep:5` |
| Reads `CUSTOMERS` | `CREDITCHK.sqlrpgle`, lines 45–49 | `dep:6` |
| References `CUSTOMERS.ID` | `CREDITCHK.sqlrpgle`, lines 45–49 | `dep:7` |

![The arrow from CREDITCHK to CUSTOMERS is selected. The inspector lists its four dependencies with their file and lines.](images/dependency-evidence.png)

All four dependencies originate in [one SQL statement](../demos/northstar-parts/src/CREDITCHK.sqlrpgle#L45-L49). Open the file to verify them.

## B. Trace a change

A new customer needs a credit limit of 15 million, beyond the range of [the existing column](../demos/northstar-parts/business-scenario.md#the-change).

1. Type `CREDIT_LIMIT` in the search and press `Enter`. The explorer opens Detailed view and selects the column. The inspector identifies `LIMITRPT` and `LOADLIMIT` as users of it.

2. Press **Analyze impact**.

![The impact of a change of CUSTOMERS.CREDIT_LIMIT: nine affected entities in four levels below the changed column.](images/impact-credit-limit.png)

| Affected entities | Programs | Procedures | Direct | Indirect | Maximum depth |
|---:|---:|---:|---:|---:|---:|
| 9 | 8 | 1 | 3 | 6 | 4 |

- **Direct** impact is one dependency step away, including the owner of a directly affected procedure. `LOADLIMIT` and `LIMITRPT` read the column, and the program `CREDITCHK` owns `LOADLIMIT`.
- **Indirect** impact is two or more dependency steps away. These entities are reached through other dependencies.

3. Select **EDIIMPORT** at the end of the list. This program starts electronic order imports. The panel lists its dependency path to the credit limit.

![The path from CUSTOMERS.CREDIT_LIMIT to EDIIMPORT is highlighted in the graph, and the panel on the right lists its steps.](images/impact-ediimport-path.png)

| Step | Connection | Evidence | Identifier |
|---:|---|---|---|
| 1 | `LOADLIMIT` reads `CREDIT_LIMIT` | [CREDITCHK.sqlrpgle:45–49](../demos/northstar-parts/src/CREDITCHK.sqlrpgle#L45-L49) | `dep:4` |
| – | `CREDITCHK` owns `LOADLIMIT` | Ownership | |
| 2 | `BOOKORDER` calls `CREDITCHK` | [BOOKORDER.sqlrpgle:57](../demos/northstar-parts/src/BOOKORDER.sqlrpgle#L57) | `dep:16` |
| 3 | `EDI850` calls `BOOKORDER` | [EDI850.sqlrpgle:51–52](../demos/northstar-parts/src/EDI850.sqlrpgle#L51-L52) | `dep:31` |
| 4 | `EDIIMPORT` calls `EDI850` | [EDIIMPORT.rpgle:17](../demos/northstar-parts/src/EDIIMPORT.rpgle#L17) | `dep:41` |

4. Press **Selected path**. Only this path stays in the graph.

The ownership link from `LOADLIMIT` to `CREDITCHK` adds no dependency step. The same SQL statement affects the procedure and its owning program, so both are at distance 1.

> Include electronic order imports in the regression test plan, even if `EDIIMPORT` itself needs no edits.

## C. Compare changes

Press **All paths**, keep `EDIIMPORT` selected, and choose other targets in the list **Change of**:

| Target | Affected | Maximum depth |
|---|---:|---:|
| `CUSTOMERS.CREDIT_LIMIT` | 9 | 4 |
| `STOCK.AVAILABLE` | 5 | 4 |
| `EDIIMPORT` | 0 | 0 |

1. **STOCK.AVAILABLE.** `EDIIMPORT` is also affected and stays selected. Its path now passes through `RESERVE`, which reserves stock for an order. The nightly batch is not in the list.

2. **EDIIMPORT.** No affected entities were found.

![The impact of a change of EDIIMPORT is empty. The page says that no dependencies on this program were found in the analyzed project.](images/empty-impact.png)

No program in the analyzed sources calls `EDIIMPORT`. A job scheduler starts it outside the project, so the result is empty. Check dependencies outside the analyzed code before assuming a change is safe.

## D. Understand incomplete analysis

Detected analysis gaps produce diagnostics and an incomplete impact result.

1. Press **Open report** and choose `native-files.json`. This [sample project](../samples/rpgle/README.md) uses native files, including some with names known only at run time. The target is `CURRATES`, a table with exchange rates.

2. The page says **Incomplete** and warns: *Impact analysis may be incomplete. Some dependencies could not be resolved.*

3. Press **Show issues**. Review the ten warnings that may hide dependencies.

| Diagnostic | Number | Meaning |
|---|---:|---|
| `UNSUPPORTED_NATIVE_IO` | 8 | Table known. Record operations such as `READ` are unsupported |
| `DYNAMIC_FILE` | 2 | Runtime file name stored in a variable |

4. Close the issues and select **LOADRATES**. The procedure declares a file for `CURRATES`. The inspector links the dependency to [line 29](../samples/rpgle/06-native-files/REGIONLD.rpgle#L29). The page marks it with **All columns**, because the declaration does not say which columns are used.

![The result for CURRATES is incomplete. The page shows a warning, two affected entities, and a list of diagnostics that may hide dependencies.](images/incomplete-analysis.png)

An incomplete result can omit affected entities. Review the flagged source locations alongside the dependency evidence.

### What "Complete" means

`complete: true` means the analyzer detected no issue that could hide a dependency. Review these undetected cases separately.

- data flow through variables
- logical files, views and tables with several names, which count as separate tables
- dependencies outside the analyzed sources, including CL programs, job schedulers and other systems

[Known limitations](mvp-scope.md#known-limitations) has the complete list.

## Next steps

- [Analyze your own project](../README.md#analyze-your-own-project)
- [Expected impact](../demos/northstar-parts/expected-impact.md): manually derived results for six changes in Northstar Parts
- [Visual impact analysis](visual-impact-analysis.md): impact view and its rules
