# RPGLE Reference Samples

Small RPGLE projects with hand-written expected results verify the analyzer against the [data model](../../docs/data-model.md) and [analysis pipeline](../../docs/analysis-pipeline.md).

> **These sources have not been compiled on IBM i.** They follow the ILE RPG documentation. All names and data are fictional.

## Scenarios

Analyze each directory as a separate project.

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

These intentionally invalid files test error handling. Keep them as they are.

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

This test fixture format describes the relevant parts of a report. The tests analyze scenarios `01`?`10` without a project name or impact target.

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

The shortened example uses the directory name as `scenario`. The `expected` fields follow these rules.

| Field | Required | Rule |
|---|---|---|
| `files`, `programs`, `procedures`, `variables`, `tables`, `columns` | yes | Exact number of entries in the report list with the same name. External programs and procedures count too |
| `fileStates` | yes | Complete list. Every file in the report must be listed with the same `role` and `status` |
| `entities` | no | Partial list. The report must contain an entity with each `id`, and every field given here must have the same value. Other fields and other entities are not checked |
| `dependencies` | yes | Complete list of dependencies that must match the report exactly |
| `diagnosticCodes` | yes | Complete list. Each code appears as many times as there are diagnostics with it |

The comparison uses all fields shown above and omits the dependency `id`, which follows from the sort order.

The comparison is order-independent. Fixtures sort `fileStates` by `path`, `entities` by `id`, `diagnosticCodes` alphabetically and dependencies [as in a report](../../docs/data-model.md#analysisresult).

## Changing samples

- Derive the expected result independently from the documentation.
- Evidence contains line numbers, so adding or removing a line changes the expectations.
- All sources use LF line endings, which `.gitattributes` enforces. The hashes in `11-order-demo` depend on it.
- The sources of `11-order-demo` must match the listings in the [data model](../../docs/data-model.md#entities) exactly, without the line numbers.
