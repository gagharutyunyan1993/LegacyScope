# Correctness Audit

The audit measures dependency and impact accuracy in LegacyScope 0.1.0, including whether diagnostics identify missing dependencies. It uses 182 small projects in `backend/tests/correctness/testdata/`, with independent expected results derived from IBM's documentation and the contracts in this repository.

These figures apply only to the audit scenarios. The project's authors wrote them, and none has been [compiled on IBM i](#limitations).

## Result

| Question | Answer |
|---|---|
| How many existing dependencies are found? | All 947 |
| How many dependencies are invented? | None |
| How many ambiguous references are called `EXACT`? | None |
| When is a dependency lost without a diagnostic? | Never |
| When does `complete: true` promise too much? | Never |
| How correct is the impact of a change? | All 380 affected entities are found and none is added; `complete` is right in all 256 results |

A complete match in these scenarios is no guarantee for real projects. The 100% recall applies to dependencies represented in the scenarios, and the same limitation applies to `complete`. For example, the review identified ISSUE-070, a false `true` result that the original scenarios did not exercise.

All six defects that the audit has found are [fixed](#corrected-defects), and no scenario has a known difference.

| | First audit | After ISSUE-062 and ISSUE-063 | After ISSUE-064, ISSUE-065 and ISSUE-070 | After ISSUE-066 |
|---|---:|---:|---:|---:|
| Scenarios | 181 | 181 | 182 | 182 |
| Scenarios without differences | 173 | 176 | 181 | 182 |
| Dependencies: TP / FP / FN | 946 / 0 / 1 | 947 / 0 / 0 | 947 / 0 / 0 | 947 / 0 / 0 |
| Recall | 99.89 % | 100.00 % | 100.00 % | 100.00 % |
| Silent misses | 1 | 0 | 0 | 0 |
| Missing diagnostics for code that is not supported | 4 | 4 | 0 | 0 |
| Impact items: TP / FP / FN | 379 / 0 / 1 | 380 / 0 / 0 | 380 / 0 / 0 | 380 / 0 / 0 |
| `complete`: right / wrong `true` / wrong `false` / no result | 249 / 3 / 2 / 1 | 251 / 3 / 1 / 0 | 255 / 0 / 1 / 0 | 256 / 0 / 0 / 0 |

## Metrics

The test verifies these tables against the calculated metrics.

<!-- metrics: start -->
| Category | Scenarios | Without differences | TP | FP | FN | Precision | Recall | F1 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `01-calls` | 27 | 27 | 115 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `02-procedures` | 24 | 24 | 58 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `03-copybooks` | 21 | 21 | 75 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `04-native-files` | 18 | 18 | 45 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `05-sql` | 45 | 45 | 326 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `06-dynamic` | 13 | 13 | 15 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `07-recovery` | 21 | 21 | 45 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `08-business` | 13 | 13 | 268 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| **All** | **182** | **182** | 947 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |

| Type | TP | FP | FN | Precision | Recall | F1 |
|---|---:|---:|---:|---:|---:|---:|
| `CALLS` | 285 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `DELETES` | 24 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `INCLUDES` | 73 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `READS` | 245 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `REFERENCES` | 214 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `UPDATES` | 47 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `WRITES` | 59 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |

| Kind of error | Dependencies |
|---|---:|
| Wrong `EXACT` | 0 |
| Wrong `AMBIGUOUS` | 0 |
| Wrong `allColumns` | 0 |
| Repeated at the same place | 0 |
| Wrong owner | 0 |
| Wrong evidence | 0 |
| Silent miss: no warning at the place | 0 |
| Silent miss in a report without any warning | 0 |

| Other results | Right | Additional | Missing or wrong |
|---|---:|---:|---:|
| Diagnostics for supported and damaged code | 85 | 0 | 0 |
| Diagnostics for code that is not supported | 64 | 0 | 0 |
| Items of the impact analysis | 380 | 0 | 0 |

| `complete` of the impact analysis | Results |
|---|---:|
| Right | 256 |
| Wrong `true`: something is missing without a warning | 0 |
| Wrong `false`: nothing is missing | 0 |
| No result for the target | 0 |
<!-- metrics: end -->

| Metric | Meaning |
|---|---|
| TP, FP, FN | Dependencies that are found, invented and missing. Two dependencies are the same if source, type, target and evidence (file, first and last line) are equal. Repetitions at one place are [one dependency](data-model.md#dependency) |
| Precision, Recall, F1 | TP / (TP + FP), TP / (TP + FN) and 2·TP / (2·TP + FP + FN), rounded down. `N/A` if there is nothing to divide by; F1 also without any TP |
| Wrong `EXACT` | Reported as `EXACT`, but expected as `AMBIGUOUS` or not at all |
| Wrong `AMBIGUOUS`, wrong `allColumns` | A dependency that is found, with a wrong property |
| Repeated | Further copies of a dependency, whatever their numbers, resolution and `allColumns` are. A report must not contain any. Copies do not change TP and FP |
| Wrong owner, wrong evidence | A missing dependency that is reported with another source or at another place. It counts as FN and FP, too |
| Silent miss | A missing dependency without a diagnostic with `mayHideDependencies` at its lines or for its whole file. The second row counts those in reports where no diagnostic at all has this property, so that the impact would be `complete: true` |
| No result for the target | The command fails, or the report has no impact or one for another target. All expected items are missing then, and `complete` is neither right nor wrong |

The scenarios for [unsupported constructs](mvp-scope.md#supported-constructs) expect diagnostics. Their results count toward the separate diagnostic metric.

## Scenarios

| Category | Contents |
|---|---|
| `01-calls` | `CALLP`, `EXTPGM` with literals and constants, libraries, programs with the same name, conditions, loops, `MONITOR`, arrays, text that only looks like a call |
| `02-procedures` | Local and exported procedures, `EXTPROC`, recursion, hidden names, parameters, qualified names, prototypes in procedures |
| `03-copybooks` | `/COPY`, `/INCLUDE`, `EXEC SQL INCLUDE`; nested, cyclic, repeated, ambiguous and missing ones; column-limited copybooks, scopes, conditions |
| `04-native-files` | `DCL-F`, `EXTFILE`, `EXTDESC`, `EXTNAME`, names known only at run time, record operations, `WORKSTN` and `PRINTER` |
| `05-sql` | Supported statements, joins, schemas, expressions, cursors; subqueries, `UNION`, common table expressions, `MERGE` and others with their diagnostics |
| `06-dynamic` | Calls, files and SQL that are known only at run time |
| `07-recovery` | Damaged code: what follows must still be found, and the damage must be reported |
| `08-business` | Ten projects with 46 impact targets, see below |

| Project | Contents |
|---|---|
| B01 Order Processing | Orders of checked customers get prices and a total; a menu starts the entry. Also three control projects with fixed numbers |
| B02 Inventory Reservation | A service program knows the available stock. Two programs reserve through it, one of them directly in the table |
| B03 Invoice Generation | Invoices for delivered orders, with the tax of a service program, and printed |
| B04 Payment Settlement | Payments are booked and sent to the bank through a program that is not in the project |
| B05 Customer Validation | Rules in a service program with an old copybook, used by two programs |
| B06 Shipment Processing | The program of the carrier is found in a table, so its name is known only at run time |
| B07 Pricing Engine | Prices by customer, by groups that contain each other, and with discounts |
| B08 End-of-Day Batch | All steps of the evening. One is in COBOL, one is an old RPG program |
| B09 EDI Order Import | Orders from two tables of another system are checked and taken over. The format X12 itself is not read |
| B10 Account Reconciliation | Two tables with the same name in different schemas, and a program that does not name the schema |

The incremental B01 projects all expect a change to `column:CUSTOMERS.STATUS` to affect `program:APP` at distance 1.

| Project | Dependencies | Ambiguous | Diagnostics | `complete` |
|---|---:|---:|---:|---|
| `b01-control-1`: one library | 8 | 0 | 0 | `true` |
| `b01-control-2`: the program exists in two libraries | 9 | 2 | 1 | `true` |
| `b01-control-3`: also a file with a dynamic `PREPARE` | 9 | 2 | 2 | `false` |

### Sources

Each scenario records the basis for its source code.

| Status | Scenarios | Meaning |
|---|---:|---|
| `COMPILER_VERIFIED` | 0 | Compiled on IBM i |
| `DOCUMENTATION_VERIFIED` | 108 | The important construct is described on the linked page of IBM |
| `SYNTHETIC` | 55 | Written for a rule of LegacyScope, or without a page that settles every detail |
| `INTENTIONALLY_INVALID` | 19 | Damaged on purpose |

### Expected results

Expectations reflect the documented semantics of the source code, subject to these explicit boundaries of the analyzer.

- [Unsupported constructs](mvp-scope.md#supported-constructs) require a diagnostic.
- `dcl-f` counts as a reference to all columns because file declarations alone cannot identify the columns used.
- All branches of `/if` count.

Each scenario is a project suitable for `legacyscope analyze` and includes an `expected.txt` file ignored by the scanner.

```text
purpose: What the scenario checks.
sources: DOCUMENTATION_VERIFIED
basis: https://www.ibm.com/docs/... (what the page says)

dependencies:
program:APP | READS | table:ORDERS | APP.sqlrpgle:3-7 | ALL_COLUMNS

diagnostics:
UNKNOWN_PROGRAM | APP.rpgle:9

unsupported:
UNSUPPORTED_SQL | APP.sqlrpgle:12

impact: table:ORDERS | incomplete
1 | program:APP

known: ISSUE-000 | What is wrong
extra diagnostic: ...
```

- `AMBIGUOUS` and `ALL_COLUMNS` follow a dependency where applicable. Source locations use `file:line` or `file:first-last`. Whole-file diagnostics use the filename alone.
- An impact item specifies a distance and an entity. The test follows each path from the requested target through the reported dependencies. The fields outside `impact` must match the `analyze` report.
- `known` lists the exact differences caused by a defect. Unexpected differences fail the test, as does a missing expected difference. Remove the entry when the defect is fixed.

## Known defects

None. All limitations that the audit does not measure are listed [below](#limitations).

## Corrected defects

The audit identified these defects, with ISSUE-070 found during the review. Their scenarios now pass without known discrepancies.

### ISSUE-062: `EXT` without `EXTNAME` is lost

Priority: high. Without `EXTNAME`, RPG [uses the data structure's name to locate the external file](https://www.ibm.com/docs/api/v1/content/ssw_ibm_i_75/rzasd/dkwext.htm). LegacyScope previously omitted both the dependency and diagnostic, leaving the table unavailable as an impact target.

```rpgle
**FREE
dcl-ds CUSTINFO ext;
end-ds;
```

Expected: `program:APP REFERENCES table:CUSTINFO` with `allColumns`. Actual before the correction: nothing. The fix uses the structure name only when `EXTNAME` is absent. Scenario: `04-native-files/ext-without-extname`.

### ISSUE-063: Reserved words instead of data types are a syntax error

Priority: medium. `PSDS` and `INFDS` subfields may use [a reserved word as their data type](https://www.ibm.com/docs/api/v1/content/ssw_ibm_i_75/rzasd/freesubfield.htm). LegacyScope misidentified valid code as damaged, marking the file `PARTIAL` and setting every impact result to `complete: false` while preserving the dependencies.

```rpgle
**FREE
dcl-ds info psds;
  status *status;
end-ds;
```

Expected: no diagnostic. Actual before the correction: `SYNTAX_ERROR` in line 3. Now all 13 combinations that IBM documents for the [program status](https://www.ibm.com/docs/en/i/7.5.0?topic=exceptionerrors-program-status-data-structure) and the [file information data structure](https://www.ibm.com/docs/en/i/7.5.0?topic=structure-file-feedback-information) are [accepted](rpgle-parser.md#declarations). Scenarios: `04-native-files/feedback-structures`, `04-native-files/keywords`.

### ISSUE-064: Procedures that are passed on get no diagnostic

Priority: high. `%paddr` returns a procedure address that enables later calls. `%handler` names a procedure that the system calls. Both fall under a [documented limitation](rpgle-parser.md#limitations) on resolving indirect dependencies and require a [diagnostic](mvp-scope.md#supported-constructs). A missing diagnostic previously allowed `complete: true` even without the caller in the result.

```rpgle
**FREE
dcl-pr sortRows extpgm('SORTROWS');
  compare pointer(*proc) const;
end-pr;
sortRows(%paddr(compareRows));
dcl-proc compareRows;
end-proc;
```

Expected: `UNSUPPORTED_SYNTAX` for `%paddr`, `complete: false`, all other dependencies of the statement, and no assumed `CALLS`. Actual before the correction: no diagnostic for `%paddr`, and `complete: true` if `SORTROWS` is in the project. Now the statement gets [one diagnostic](rpgle-parser.md#indirect-calls), also if it is a declaration. Scenarios: `06-dynamic/callback`, `06-dynamic/xml-handler`.

### ISSUE-065: Programs in `HANDLER` and `%PARSER` get no diagnostic

Priority: high because this could cause a false `complete: true`. `dcl-f` with [`HANDLER`](https://www.ibm.com/docs/api/v1/content/ssw_ibm_i_75/rzasd/fkwhandler.htm) and `DATA-INTO` with [`%PARSER`](https://www.ibm.com/docs/en/i/7.5.0?topic=functions-parser-parser-options) name a program invoked by the operation. The report previously omitted that program without a warning. `DISK` file declarations already receive `UNSUPPORTED_NATIVE_IO`.

```rpgle
**FREE
dcl-f ORDERDSP workstn handler('WEBDSP');
```

Expected: `UNSUPPORTED_SYNTAX`, and `complete: false`. Actual before the correction: nothing. Scenarios: `04-native-files/open-access`, `06-dynamic/data-into-parser`.

### ISSUE-066: Subfields in a copybook are taken for calls

Priority: medium. A copybook may contain only subfields, intended for inclusion between `dcl-ds` and `end-ds`. LegacyScope previously read every file as if it stood alone and reported data types with a length as unknown procedures. All dependencies were correct, but the diagnostic set every impact result to `complete: false`.

```rpgle
**FREE
changedBy char(10);
```

Expected: no diagnostic. Actual before the correction: `UNKNOWN_SYMBOL`, because `CHAR` is used like a call. Now the [place of the directive](symbol-resolver.md#places-of-files) decides what the text means. Names such as `CHAR` have no special treatment, so a procedure with this name is still found. Scenario: `03-copybooks/subfields`; the expected result is that of the first audit. More combinations are checked in `internal/pipeline/fragments_test.go`. The review of this correction found [three related defects](release-readiness.md#corrections-after-the-review), ISSUE-115 to ISSUE-117, which no scenario of the audit covers. They are corrected, and `TestInlineAndIncluded` compares random copybooks with the same text in one file.

### ISSUE-070: `%GEN` gets no diagnostic

Priority: high. `DATA-GEN` calls the program or procedure named by [`%GEN`](https://www.ibm.com/docs/en/i/7.6.0?topic=functions-gen-generator-options). The review identified this gap because the original audit contained no scenario for the operation. The report omitted the generator and returned `complete: true`.

```rpgle
**FREE
dcl-ds row qualified;
  id int(10);
end-ds;

data-gen row
  %data('orders.json' : 'doc=file')
  %gen('JSONGEN');
```

Expected: `UNSUPPORTED_SYNTAX`, and `complete: false`. Actual before the correction: nothing. Scenario: `06-dynamic/data-gen-generator`, written before the correction.

## How the audit was done

1. The authors wrote 161 scenarios, including sources and expectations, before running the analyzer.
2. The first run gave 858 TP, 0 FP and 3 FN. The authors reviewed the 11 scenarios with discrepancies against the documentation.
3. Five scenarios contained mistakes in their source code or expectations. The following corrections were made.

   | Scenario | Correction | Reason |
   |---|---|---|
   | `01-calls/only-text` | A literal in double quotes was removed | No page of IBM allows it in RPG |
   | `02-procedures/on-exit` | The prototype `unlock` got another name | `UNLOCK` is an operation code, so the call [needs `CALLP`](https://www.ibm.com/docs/api/v1/content/ssw_ibm_i_75/rzasd/zzcallp.htm). This was one of the 3 FN |
   | `06-dynamic/procedure-pointer` | The procedure `other` got another name | The same with `OTHER`. This was one of the 3 FN |
   | `07-recovery/enumeration` | `dcl-c` was added before the constant `open` | It is [required for names of operation codes](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/enums.htm) |
   | `07-recovery/sql-swallows-call` | `UNSUPPORTED_SQL` instead of `SYNTAX_ERROR` | The damaged statement has the form of new names for the columns of a table, which are [not supported](sql-parser.md#diagnostics) |

4. In `04-native-files/keywords` the reserved word `*file` was replaced with `*status`, because the pages of IBM that were read then show only the latter. The review found the [description of `*FILE`](https://www.ibm.com/docs/en/i/7.5.0?topic=structure-file-feedback-information), so both are valid. The difference stayed ([ISSUE-063](#issue-063-reserved-words-instead-of-data-types-are-a-syntax-error)). Three scenarios (`05-sql/count`, `06-dynamic/constant-or-variable`, `06-dynamic/subfield-and-parameter`) became `SYNTHETIC`, because they have no link to IBM.
5. 20 scenarios were added after the first run, again with their expectations before their own first run. Two of them had differences, both true defects. Finally `ext-without-extname` got the lost table as an impact target, so that the audit shows the effect of ISSUE-062.
6. `06-dynamic/data-gen-generator` was added after the review had found [ISSUE-070](#issue-070-gen-gets-no-diagnostic). It failed before the correction, as expected.

### Check of the audit

To verify the audit's ability to catch regressions, the authors introduced 30 artificial defects individually using `go test -overlay`. The audit detected all 30.

| Artificial defect | Scenarios that fail |
|---|---:|
| Calls in procedures are lost | 27 |
| An additional call of the program for each call of a procedure | 58 |
| Includes in procedures are lost | 2 |
| Changed columns of `UPDATE` are lost | 16 |
| Another table instead of the right one | 44 |
| The program instead of the calling procedure | 27 |
| Calls one line too early | 112 |
| Only the first line of a statement as evidence | 38 |
| Ambiguous calls as `EXACT` | 4 |
| Ambiguous columns as `EXACT` | 3 |
| Ambiguous tables as `EXACT` | 2 |
| `allColumns` is lost | 28 |
| `complete` is always `true` | 70 |
| `complete: true` despite dynamic SQL | 3 |
| `complete` is always `false` | 112 |
| `DYNAMIC_CALL` is lost | 8 |
| The last item of an impact result is lost | 18 |
| A wrong dependency in the path of an impact item | 21 |
| A copy of the first dependency with a new number | 180 |
| The same with the same number | 180 |
| A copy of the last dependency before all others | 180 |
| A copy with another resolution | 180 |
| A copy with another `allColumns` | 180 |
| A copy only in reports with an impact | 180 |
| Wrong evidence only in reports with an impact | 180 |
| A resolution that does not exist | 179 |
| Another target in impact results without items | 12 |
| Another target in impact results with items | 178 |
| The report of `impact` contains no impact | 182 |
| The report of `analyze` contains an impact | 182 |

Each count records scenarios with an unexpected difference.

### Defects of the audit

The review uncovered three defects in the audit itself. All have been fixed, with no change to the measured results.

| Defect | Correction |
|---|---|
| ISSUE-067: a repeated dependency replaced the first one, so only the last copy was compared | Every copy is compared, and every repetition is an error, in any order |
| ISSUE-068: the target of an impact result was not compared. A result without items could belong to any target | The target must be the one that the test asked for. A missing impact, and one in the report of `analyze`, are errors |
| ISSUE-069: the table of a column was recognized by the beginning of its name, so the schema `SALES` of `column:SALES.ORDERS.ID` was taken for its table | The test splits the identifier at its dots. It does not use the functions of LegacyScope for that |

Testing the corrections with artificial defects exposed two more gaps. The audit now checks that `impact` and `analyze` report the same dependencies and rejects unknown resolutions.

## Limitations

- **Compiler verification.** No scenario has been compiled on IBM i (`COMPILER_VERIFIED` is zero). Validity was assessed from IBM's documentation.
- **Scenario selection.** The same authors wrote the analyzer and its independent expectations. Production source code from other developers is needed to broaden the coverage.
- **Small projects.** [Integration testing](integration-testing.md) covers larger projects.
- **Unmeasured limitations.** The audit leaves out indirect data flow through variables, logical files and alternate table names. See [Known limitations](mvp-scope.md#known-limitations).

## Commands

Run these commands from `backend/`. The audit is part of the default suite and takes about one second.

```bash
go test -count=1 ./tests/correctness
go test -count=1 -v -run '^TestAudit$' ./tests/correctness      # also prints the metrics
go test -run 'TestAudit/05-sql/literals$' ./tests/correctness   # differences of one scenario only
```
