# Demo walkthrough

A guided demonstration of LegacyScope in about three minutes. It uses [Northstar Parts](../demos/northstar-parts/README.md), the order processing of an invented distributor of industrial components, and answers one question: **what breaks if we change a customer's credit limit?**

| Scenario | Shows | Time |
|---|---|---:|
| [A. Understand the system](#a-understand-the-system) | Programs, tables, and the code behind an arrow | 45 s |
| [B. Trace a change](#b-trace-a-change) | Which programs a change may affect, and why | 60 s |
| [C. Compare changes](#c-compare-changes) | Different changes, and an empty result | 40 s |
| [D. Understand incomplete analysis](#d-understand-incomplete-analysis) | What LegacyScope says when it cannot see everything | 35 s |

## Before you start

You need [Node.js](https://nodejs.org/) 22.12 or later:

```bash
cd frontend
npm ci
npm run dev
```

Open the address that the command prints. The explorer starts with Northstar Parts, and the results for scenarios A to C are stored with it.

Scenario D needs another report. Create it with the [command line](../README.md#analyze-your-own-project), in the directory `backend/`:

```bash
./legacyscope impact ../samples/rpgle/06-native-files --name "Native files" --target table:CURRATES --output native-files.json
```

In Windows PowerShell, the command begins with `.\legacyscope.exe`. Without Go, use the stored report [`06-native-files-impact.json`](../frontend/tests/fixtures/06-native-files-impact.json) instead. It has the same warnings, but its target is a column of `CURRATES`, so it shows the table between the target and the program.

## A. Understand the system

![The overview of Northstar Parts: ten programs and five tables, connected by arrows. Numbers on the arrows say how many dependencies they stand for.](images/dependency-overview.png)

1. The page opens with the **Overview**. Ten programs and five tables are visible. An arrow leads from a program to what it calls or uses. The number on an arrow says how many dependencies it stands for.

   > Orders come in on the left, by hand through `ORDENTRY` or as electronic messages through `EDIIMPORT`. Both ways lead to `BOOKORDER`. The tables are on the right.

2. Select **CREDITCHK** in the list on the left. Its neighbors stay bright. The inspector says that `BOOKORDER` and `RECHECK` call this program, and that it uses the table `CUSTOMERS`.

3. Select the arrow from `CREDITCHK` to `CUSTOMERS`, or its number **4**. The inspector shows the evidence:

| Dependency | Evidence | Identifier |
|---|---|---|
| Reads `CUSTOMERS.CREDIT_LIMIT` | `CREDITCHK.sqlrpgle`, lines 45–49 | `dep:4` |
| Reads `CUSTOMERS.CURRENT_BALANCE` | `CREDITCHK.sqlrpgle`, lines 45–49 | `dep:5` |
| Reads `CUSTOMERS` | `CREDITCHK.sqlrpgle`, lines 45–49 | `dep:6` |
| References `CUSTOMERS.ID` | `CREDITCHK.sqlrpgle`, lines 45–49 | `dep:7` |

![The arrow from CREDITCHK to CUSTOMERS is selected. The inspector lists its four dependencies with their file and lines.](images/dependency-evidence.png)

All four come from [one SQL statement](../demos/northstar-parts/src/CREDITCHK.sqlrpgle#L45-L49). Open the file to check it: LegacyScope never asks you to believe a dependency.

## B. Trace a change

The company has a new customer with a credit limit of 15 million, and the column [has no room for it](../demos/northstar-parts/business-scenario.md#the-change).

1. Type `CREDIT_LIMIT` in the search and press `Enter`. The explorer switches to the detailed view, because columns are not visible in the overview. The inspector says that the column is used by `LIMITRPT` and `LOADLIMIT`.

2. Press **Analyze impact**.

![The impact of a change of CUSTOMERS.CREDIT_LIMIT: nine affected entities in four levels below the changed column.](images/impact-credit-limit.png)

| Affected entities | Programs | Procedures | Direct | Indirect | Maximum depth |
|---:|---:|---:|---:|---:|---:|
| 9 | 8 | 1 | 3 | 6 | 4 |

- **Direct** impact means a distance of one dependency step. It also includes the owner of a directly affected procedure. `LOADLIMIT` and `LIMITRPT` read the column, and the program `CREDITCHK` owns `LOADLIMIT`.
- **Indirect** impact means two or more steps. These entities do not name the column, so a text search does not find them.

3. Select **EDIIMPORT** at the end of the list. This program starts the import of electronic orders. Nobody would expect it to depend on a credit limit. The panel on the right explains why it does:

![The path from CUSTOMERS.CREDIT_LIMIT to EDIIMPORT is highlighted in the graph, and the panel on the right lists its steps.](images/impact-ediimport-path.png)

| Step | Connection | Evidence | Identifier |
|---:|---|---|---|
| 1 | `LOADLIMIT` reads `CREDIT_LIMIT` | [CREDITCHK.sqlrpgle:45–49](../demos/northstar-parts/src/CREDITCHK.sqlrpgle#L45-L49) | `dep:4` |
| – | `CREDITCHK` owns `LOADLIMIT` | Ownership | |
| 2 | `BOOKORDER` calls `CREDITCHK` | [BOOKORDER.sqlrpgle:57](../demos/northstar-parts/src/BOOKORDER.sqlrpgle#L57) | `dep:16` |
| 3 | `EDI850` calls `BOOKORDER` | [EDI850.sqlrpgle:51–52](../demos/northstar-parts/src/EDI850.sqlrpgle#L51-L52) | `dep:31` |
| 4 | `EDIIMPORT` calls `EDI850` | [EDIIMPORT.rpgle:17](../demos/northstar-parts/src/EDIIMPORT.rpgle#L17) | `dep:41` |

4. Press **Selected path**. Only this path stays in the graph.

**Why the ownership has no number.** `LOADLIMIT` is a part of `CREDITCHK`. If the procedure is affected, its program is affected as well, by the same statement. No other code lies between them, so this is not another step, and both have the distance 1. The distance counts dependencies, and each of them is a statement in the code.

> The change concerns the import of electronic orders. So the regression test must include it, although nobody has to change a line in `EDIIMPORT`.

## C. Compare changes

Press **All paths**, keep `EDIIMPORT` selected, and choose other targets in the list **Change of**:

| Target | Affected | Maximum depth |
|---|---:|---:|
| `CUSTOMERS.CREDIT_LIMIT` | 9 | 4 |
| `STOCK.AVAILABLE` | 5 | 4 |
| `EDIIMPORT` | 0 | 0 |

1. **STOCK.AVAILABLE.** `EDIIMPORT` is affected here, too, and stays selected. Its path is another one: it now leads through `RESERVE`, which takes the stock of an order. The nightly batch is not in the list.

2. **EDIIMPORT.** Nothing is affected.

![The impact of a change of EDIIMPORT is empty. The page says that no dependencies on this program were found in the analyzed project.](images/empty-impact.png)

An empty result is an answer and not an error. No program in the analyzed sources calls `EDIIMPORT`, because a job scheduler starts it. The sources do not contain this job, so LegacyScope cannot know it. **An empty result means "no dependencies were found", and not "this change is safe".**

## D. Understand incomplete analysis

Real systems contain code that no static analysis can follow completely. LegacyScope says so.

1. Press **Open report** and choose `native-files.json`. This is a [small sample](../samples/rpgle/README.md) whose programs open files directly, some of them with names that are known only at run time. The target is `CURRATES`, a table with exchange rates.

2. The page says **Incomplete** and warns: *Impact analysis may be incomplete. Some dependencies could not be resolved.*

3. Press **Show issues**. Ten warnings may hide dependencies:

| Diagnostic | Number | Meaning |
|---|---:|---|
| `UNSUPPORTED_NATIVE_IO` | 8 | Operations such as `READ` on this file are not analyzed. The table is known, but not how it is used |
| `DYNAMIC_FILE` | 2 | The name of the file is in a variable. The table that is used at run time is not known |

4. Close the issues and select **LOADRATES**. The results that exist still have their evidence: the procedure declares a file for `CURRATES`, and [the line that proves it](../samples/rpgle/06-native-files/REGIONLD.rpgle#L29) is there. The page marks it with **All columns**, because the declaration does not say which columns are used.

![The result for CURRATES is incomplete. The page shows a warning, two affected entities, and a list of diagnostics that may hide dependencies.](images/incomplete-analysis.png)

An incomplete result shows a part of the truth: what is in the list may be affected, but something can be missing. The diagnostics name the places that a person has to read.

### What "Complete" means

`complete: true` means that the analysis detected nothing that could hide a dependency. It is no guarantee, because some things cannot be detected:

- values that pass from a column through variables into other code
- logical files, views and tables with several names, which count as separate tables
- everything outside of the analyzed sources: CL programs, job schedulers and other systems

[Known limitations](mvp-scope.md#known-limitations) has the complete list.

## Next steps

- [Analyze your own project](../README.md#analyze-your-own-project)
- [Expected impact](../demos/northstar-parts/expected-impact.md): six changes of Northstar Parts, worked out by hand
- [Visual impact analysis](visual-impact-analysis.md): all rules of the impact view
