# Correctness Audit

This audit measures how well LegacyScope 0.1.0-dev understands RPGLE: how many dependencies it finds, misses and invents, and whether it says so when something is missing. It consists of 182 small projects in `backend/tests/correctness/testdata/`. Their expected results were worked out from the documentation of IBM and the contracts of this repository, never from the output of LegacyScope.

The numbers describe these scenarios. They are not an estimate for any real code: the scenarios were written by the authors of LegacyScope, and none of them was [compiled on IBM i](#limitations).

## Result

| Question | Answer |
|---|---|
| How many existing dependencies are found? | All 947 |
| How many dependencies are invented? | None |
| How many ambiguous references are called `EXACT`? | None |
| When is a dependency lost without a diagnostic? | Never |
| When does `complete: true` promise too much? | Never |
| How correct is the impact of a change? | All 380 affected entities are found and none is added; `complete` is right in 255 of 256 results and wrongly `false` in 1 ([ISSUE-066](#issue-066-subfields-in-a-copybook-are-taken-for-calls)) |

A recall of 100 % means that the scenarios find no more missing dependencies, not that there are none. The same applies to `complete`: ISSUE-070 was a wrong `true` that no scenario showed.

1 of the 182 scenarios shows [a defect](#known-defects) that is not corrected yet: ISSUE-066, which is planned for after the first release. Five others are [corrected](#corrected-defects):

| | First audit | After ISSUE-062 and ISSUE-063 | After ISSUE-064, ISSUE-065 and ISSUE-070 |
|---|---:|---:|---:|
| Scenarios | 181 | 181 | 182 |
| Scenarios without differences | 173 | 176 | 181 |
| Dependencies: TP / FP / FN | 946 / 0 / 1 | 947 / 0 / 0 | 947 / 0 / 0 |
| Recall | 99.89 % | 100.00 % | 100.00 % |
| Silent misses | 1 | 0 | 0 |
| Missing diagnostics for code that is not supported | 4 | 4 | 0 |
| Impact items: TP / FP / FN | 379 / 0 / 1 | 380 / 0 / 0 | 380 / 0 / 0 |
| `complete`: right / wrong `true` / wrong `false` / no result | 249 / 3 / 2 / 1 | 251 / 3 / 1 / 0 | 255 / 0 / 1 / 0 |

## Metrics

The test compares these tables with its own results, so they cannot become outdated.

<!-- metrics: start -->
| Category | Scenarios | Without differences | TP | FP | FN | Precision | Recall | F1 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| `01-calls` | 27 | 27 | 115 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `02-procedures` | 24 | 24 | 58 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `03-copybooks` | 21 | 20 | 75 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `04-native-files` | 18 | 18 | 45 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `05-sql` | 45 | 45 | 326 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `06-dynamic` | 13 | 13 | 15 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `07-recovery` | 21 | 21 | 45 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| `08-business` | 13 | 13 | 268 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |
| **All** | **182** | **181** | 947 | 0 | 0 | 100.00 % | 100.00 % | 100.00 % |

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
| Diagnostics for supported and damaged code | 85 | 2 | 0 |
| Diagnostics for code that is not supported | 64 | 0 | 0 |
| Items of the impact analysis | 380 | 0 | 0 |

| `complete` of the impact analysis | Results |
|---|---:|
| Right | 255 |
| Wrong `true`: something is missing without a warning | 0 |
| Wrong `false`: nothing is missing | 1 |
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

Constructs that are [not supported](mvp-scope.md#supported-constructs) have no expected dependencies and are not part of precision and recall. Their scenarios expect the right diagnostic instead, which has its own row.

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

The control projects of B01 differ only in what is added. In all of them a change of `column:CUSTOMERS.STATUS` affects `program:APP` at distance 1:

| Project | Dependencies | Ambiguous | Diagnostics | `complete` |
|---|---:|---:|---:|---|
| `b01-control-1`: one library | 8 | 0 | 0 | `true` |
| `b01-control-2`: the program exists in two libraries | 9 | 2 | 1 | `true` |
| `b01-control-3`: also a file with a dynamic `PREPARE` | 9 | 2 | 2 | `false` |

### Sources

Each scenario says how sure it is that its code is valid:

| Status | Scenarios | Meaning |
|---|---:|---|
| `COMPILER_VERIFIED` | 0 | Compiled on IBM i |
| `DOCUMENTATION_VERIFIED` | 108 | The important construct is described on the linked page of IBM |
| `SYNTHETIC` | 55 | Written for a rule of LegacyScope, or without a page that settles every detail |
| `INTENTIONALLY_INVALID` | 19 | Damaged on purpose |

### Expected results

The expectations say what the code really does. A limitation in the documentation of LegacyScope is no reason to expect less, with these exceptions, which follow the contracts:

- Constructs that [mvp-scope.md](mvp-scope.md#supported-constructs) lists as not supported need a diagnostic, not a dependency.
- `dcl-f` concerns all columns, because the declaration does not show which ones are used.
- All branches of `/if` count.

Each scenario is a project that `legacyscope analyze` can read, with a file `expected.txt` that the scanner ignores:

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

known: ISSUE-066 | What is wrong
extra diagnostic: ...
```

- `AMBIGUOUS` and `ALL_COLUMNS` follow a dependency if they apply. A place is `file:line` or `file:first-last`; a diagnostic for a whole file has only the name of the file.
- An impact item is a distance and an entity. The test also follows the path of each item, from the target that it asked for, through the dependencies of the report. Everything except the impact must be equal to the report of `analyze`, which has no impact.
- `known` lists the exact differences that a defect causes. Any other difference fails the test. So does a known one that no longer occurs: whoever corrects a defect must remove it here.

## Known defects

### ISSUE-066: Subfields in a copybook are taken for calls

Priority: medium; a separate task, because the same copybook can be included in different places, and a list of names such as `CHAR` that are never calls would create new errors. A copybook can contain only subfields and be included between `dcl-ds` and `end-ds`. LegacyScope reads the file alone and takes data types with a length for unknown procedures. No dependency is lost or invented, but every impact result of the project is `complete: false`.

```rpgle
**FREE
changedBy char(10);
```

Expected: no diagnostic. Actual: `UNKNOWN_SYMBOL`, because `CHAR` is used like a call. Scenario: `03-copybooks/subfields`.

## Corrected defects

These defects were found by the audit, except ISSUE-070. Their scenarios have no known differences any more.

### ISSUE-062: `EXT` without `EXTNAME` is lost

Priority: high. Corrected. Without `EXTNAME`, [the name of the data structure is used to locate the external file](https://www.ibm.com/docs/api/v1/content/ssw_ibm_i_75/rzasd/dkwext.htm). LegacyScope created no dependency and no diagnostic, and the table did not exist as an impact target.

```rpgle
**FREE
dcl-ds CUSTINFO ext;
end-ds;
```

Expected: `program:APP REFERENCES table:CUSTINFO` with `allColumns`. Actual before the correction: nothing. Now the name of the structure is used, but never in place of an `EXTNAME` that cannot be read. Scenario: `04-native-files/ext-without-extname`.

### ISSUE-063: Reserved words instead of data types are a syntax error

Priority: medium. Corrected. The subfields of `PSDS` and `INFDS` structures can have [a reserved word in place of the data type](https://www.ibm.com/docs/api/v1/content/ssw_ibm_i_75/rzasd/freesubfield.htm). LegacyScope reported valid code as damaged. No dependency was lost, but the file became `PARTIAL` and every impact result of the project `complete: false`.

```rpgle
**FREE
dcl-ds info psds;
  status *status;
end-ds;
```

Expected: no diagnostic. Actual before the correction: `SYNTAX_ERROR` in line 3. Now all 13 combinations that IBM documents for the [program status](https://www.ibm.com/docs/en/i/7.5.0?topic=exceptionerrors-program-status-data-structure) and the [file information data structure](https://www.ibm.com/docs/en/i/7.5.0?topic=structure-file-feedback-information) are [accepted](rpgle-parser.md#declarations). Scenarios: `04-native-files/feedback-structures`, `04-native-files/keywords`.

### ISSUE-064: Procedures that are passed on get no diagnostic

Priority: high. Corrected. `%paddr` returns the address of a procedure, which proves no call but makes one possible, and `%handler` names a procedure that the system calls. That this creates no dependency is a [documented limitation](rpgle-parser.md#limitations), but [unsupported constructs always produce a diagnostic](mvp-scope.md#supported-constructs). Without one, the impact of a change of the procedure was `complete: true`, although the caller was missing.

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

Priority: high, because `complete: true` could be wrong. Corrected. [`HANDLER`](https://www.ibm.com/docs/api/v1/content/ssw_ibm_i_75/rzasd/fkwhandler.htm) of `dcl-f` and [`%PARSER`](https://www.ibm.com/docs/en/i/7.5.0?topic=functions-parser-parser-options) of `DATA-INTO` name a program that the operation calls. The program was not mentioned anywhere in the report. A `DISK` file is not affected, because its declaration always gets `UNSUPPORTED_NATIVE_IO`.

```rpgle
**FREE
dcl-f ORDERDSP workstn handler('WEBDSP');
```

Expected: `UNSUPPORTED_SYNTAX`, and `complete: false`. Actual before the correction: nothing. Scenarios: `04-native-files/open-access`, `06-dynamic/data-into-parser`.

### ISSUE-070: `%GEN` gets no diagnostic

Priority: high. Corrected. `DATA-GEN` calls the program or procedure that [`%GEN`](https://www.ibm.com/docs/en/i/7.6.0?topic=functions-gen-generator-options) names. This was found in the review and not by the audit, because no scenario contained the operation. The generator did not appear in the report, and its impact was `complete: true`.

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

1. 161 scenarios were written, sources and expectations together, before LegacyScope analyzed any of them.
2. The first run gave 858 TP, 0 FP and 3 FN. 11 scenarios had differences. Each one was compared with the documentation.
3. In five of them the scenario was wrong, not LegacyScope. They were corrected:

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

An audit that finds little must prove that it could find more. 30 artificial defects were built into LegacyScope, one at a time and without changing the files of the project (`go test -overlay`). The audit found all of them:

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

The numbers of scenarios are those with an unexpected difference.

### Defects of the audit

The review of the audit found three defects in the audit itself. They are corrected and had no influence on the measured results:

| Defect | Correction |
|---|---|
| ISSUE-067: a repeated dependency replaced the first one, so only the last copy was compared | Every copy is compared, and every repetition is an error, in any order |
| ISSUE-068: the target of an impact result was not compared. A result without items could belong to any target | The target must be the one that the test asked for. A missing impact, and one in the report of `analyze`, are errors |
| ISSUE-069: the table of a column was recognized by the beginning of its name, so the schema `SALES` of `column:SALES.ORDERS.ID` was taken for its table | The test splits the identifier at its dots. It does not use the functions of LegacyScope for that |

While these were corrected, two more gaps were found with artificial defects and closed: the dependencies in the report of `impact` were not compared with those of `analyze`, and an unknown resolution was read as `EXACT`.

## Limitations

- **No compiler was available.** Whether IBM i accepts the sources is only derived from its documentation. No scenario is `COMPILER_VERIFIED`.
- **The authors wrote both sides.** The expectations are independent of the program, but not of its authors: a construct that they do not know is in neither of them. Real code from other people is the next step.
- **Small projects.** Large ones are the subject of [Integration Testing](integration-testing.md).
- **Known limitations of the product are not measured** where they have no syntax to show, such as values that pass through variables, logical files, and tables with two names; see [mvp-scope.md](mvp-scope.md#known-limitations).

## Commands

Run in `backend/`; the audit is part of the default suite and takes about a second:

```bash
go test -count=1 ./tests/correctness
go test -count=1 -v -run '^TestAudit$' ./tests/correctness      # also prints the metrics
go test -run 'TestAudit/05-sql/literals$' ./tests/correctness   # differences of one scenario only
```
