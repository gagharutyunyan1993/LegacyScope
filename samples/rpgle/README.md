# RPGLE Reference Samples

Small RPGLE projects with hand-written expected results. They define what a correct analysis looks like, independently of any implementation. The rules behind the results are in the [data model](../../docs/data-model.md) and the [analysis pipeline](../../docs/analysis-pipeline.md).

> **These sources have not been compiled.** They are written to follow the ILE RPG documentation, but no IBM i compiler has checked them. All names and data are fictional.

## Scenarios

Each directory is a separate project: its root is the project root for the analysis.

| Scenario | Checks |
|---|---|
| `01-basic` | Constants, variables, data structures; text and array elements that only look like comments or calls |
| `02-procedures` | Local, exported and missing procedures; nested calls; parameters |
| `03-program-calls` | Static program calls; missing and unsupported programs |
| `04-copybooks` | `/copy` and `/include`, nested and missing copybooks, column-limited copybooks, roles of files |
| `05-embedded-sql` | `SELECT`, `INSERT`, `UPDATE`, `DELETE`, joins, aliases, schemas, delimited names |
| `06-native-files` | `dcl-f` with `extfile` and `extdesc`; displays, printers and program-described files |
| `07-dynamic-references` | Programs, procedures, files and SQL known only at run time |
| `08-circular-dependencies` | Programs that call each other, recursion, copybooks that include each other |
| `09-unsupported-syntax` | Unsupported and damaged code, and recovery after it |
| `10-ambiguous-references` | Names that fit several programs, procedures, copybooks, columns or tables |
| `11-order-demo` | The complete example from the data model |

### Intentionally invalid files

These files are wrong on purpose. Do not fix them.

| File | Problem |
|---|---|
| `09-unsupported-syntax/INVCHECK.sqlrpgle` | Missing parentheses |
| `09-unsupported-syntax/NOENDPRC.rpgle` | A procedure without `end-proc` |
| `04-copybooks/QRPGLESRC/PAYROLL.rpgle` | Includes two complete programs, which a compiler would reject. This checks that a skipped program does not change the roles of other files |
| `09-unsupported-syntax/BADCHARS.rpgle` | ISO 8859-1 instead of UTF-8. An editor that converts it on saving breaks the test |

`04-copybooks/QRPGLESRC/ORDERS.rpgle` is also incomplete on purpose: it includes a copybook that does not exist and one in an unsupported language.

## Expected results

Expected results are in `backend/tests/fixtures/expected/<scenario>/`.

| Scenarios | Files | Comparison |
|---|---|---|
| `01`–`10` | `expectations.json` | By the rules below |
| `11` | `analyze.json`, `impact.json` | The whole report, byte for byte |

The reports for `11-order-demo` use the project name `order-demo`. `impact.json` has the target `column:CUSTOMERS.CUSTOMER_ID`; `analyze.json` has none.

### Format of expectations.json

This is a test format, not a LegacyScope report. It describes the parts of a report that matter for a scenario. All scenarios are analyzed without a project name or impact target.

```json
{
  "scenario": "03-program-calls",
  "expected": {
    "files": 4,
    "programs": 5,
    "procedures": 1,
    "variables": 9,
    "tables": 0,
    "columns": 0,
    "fileStates": [
      {
        "path": "LEDGER.cbl",
        "role": null,
        "status": "SKIPPED"
      }
    ],
    "entities": [
      {
        "id": "program:LEDGER",
        "external": true
      }
    ],
    "dependencies": [
      {
        "source": "program:ORDER",
        "target": "program:INVOICE",
        "type": "CALLS",
        "resolution": "EXACT",
        "allColumns": false,
        "evidence": {
          "file": "ORDER.rpgle",
          "startLine": 41,
          "endLine": 41
        }
      }
    ],
    "diagnosticCodes": [
      "UNKNOWN_PROGRAM",
      "UNKNOWN_PROGRAM",
      "UNSUPPORTED_LANGUAGE"
    ]
  }
}
```

The lists in this example are shortened. `scenario` is the name of the directory. The fields of `expected` are:

| Field | Required | Rule |
|---|---|---|
| `files`, `programs`, `procedures`, `variables`, `tables`, `columns` | yes | Exact number of entries in the report list with the same name. External programs and procedures count too |
| `fileStates` | yes | Complete list. Every file in the report must be listed with the same `role` and `status` |
| `entities` | no | Partial list. The report must contain an entity with each `id`, and every field given here must have the same value. Other fields and other entities are not checked |
| `dependencies` | yes | Complete list. Every expected dependency must be in the report, and the report must contain no others |
| `diagnosticCodes` | yes | Complete list. Each code appears as many times as there are diagnostics with it |

Dependencies are compared by all fields shown above. The `id` of a dependency is not part of the expectations, because it follows from the sort order.

The order of lists does not matter for the comparison. In the files, `fileStates` are sorted by `path`, `entities` by `id`, `diagnosticCodes` alphabetically, and dependencies [as in a report](../../docs/data-model.md#analysisresult).

## Changing samples

- Work out the expected result from the documentation, not from the output of the analyzer.
- Evidence contains line numbers, so adding or removing a line changes the expectations.
- All sources use LF line endings, which `.gitattributes` enforces. The hashes in `11-order-demo` depend on it.
- The sources of `11-order-demo` must match the listings in the [data model](../../docs/data-model.md#entities) exactly, without the line numbers.
