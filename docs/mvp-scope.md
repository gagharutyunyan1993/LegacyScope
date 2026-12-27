# MVP Scope

The first version is a command-line tool that analyzes fully free-form RPGLE and writes a JSON report. This document sets its limits. The design behind it is in [Architecture](architecture.md), [Data model](data-model.md) and [Analysis pipeline](analysis-pipeline.md).

## Features

| Feature | MVP |
|---|---|
| Fully free RPGLE | ✅ |
| Static program calls | ✅ |
| Variable declarations | ✅ |
| Procedures | ✅ |
| Simple embedded SQL queries | ✅ |
| Dependency graph | ✅ |
| Impact analysis | ✅ |
| JSON export | ✅ |
| CLI | ✅ |
| Fixed-format RPG | ❌ |
| COBOL | ❌ |
| AI | ❌ |
| Web interface | ❌ |
| PostgreSQL | ❌ |
| Authentication | ❌ |

Include directives (`/copy`, `/include`) are also in scope. The `INCLUDES` dependency type requires them, and program prototypes usually live in copybooks.

## Supported constructs

| Area | Supported | Not supported |
|---|---|---|
| Source format | Files that start with `**FREE` | Column-limited files, including copybooks without `**FREE` |
| Declarations | `dcl-s`, `dcl-c`, `dcl-ds` with subfields, `dcl-pi`, `dcl-pr`, `dcl-proc` | `dcl-f` is detected, but record operations are not analyzed |
| Calls | `callp` and calls by name, to programs (`extpgm`) and procedures (`extproc`, local or exported) | Calls through a variable or procedure pointer |
| Includes | `/copy`, `/include`, `EXEC SQL INCLUDE` | Evaluation of `/if`, `/define` and similar directives |
| SQL statements | `SELECT INTO`, `DECLARE CURSOR` for a `SELECT`, `INSERT`, `UPDATE`, `DELETE` | Dynamic SQL, `MERGE`, `CALL`, DDL |
| SQL structure | One table, or joins with `ON` | Subqueries, common table expressions, `UNION` |

SQL statements that access no table by name, such as `OPEN`, `FETCH`, `CLOSE` and `COMMIT`, are accepted and ignored. A cursor's table access is recorded at its `DECLARE`.

Unsupported constructs always produce a diagnostic. They are never ignored silently.

## CLI

```text
legacyscope analyze <project> [--output <file>]
legacyscope impact  <project> --target <entity id> [--output <file>]
```

Both commands write the same report. `impact` also fills the `impact` field. Without `--output` the report goes to standard output; messages always go to standard error.

| Exit code | Meaning |
|---|---|
| 0 | The report was written, possibly with diagnostics |
| 1 | [Fatal error](analysis-pipeline.md#fatal-errors); no report |
| 2 | Invalid command-line arguments |

## Known limitations

- **Native file access is not analyzed.** Many RPG programs use `READ`, `CHAIN`, `WRITE` and `UPDATE` on files declared with `dcl-f` instead of SQL. Their table dependencies will be missing.
- **Table definitions are not read.** Columns are known only if the code names them, and long and short names of the same table are treated as different tables.
- **Variable uses are not tracked.** Impact analysis does not follow a value from a column through variables.
- **Binding is not known.** Sources do not say which modules form a program, so a call to an exported procedure is matched by name across the whole project.
- **Only UTF-8 files are read.** Sources in other encodings must be converted first.

Where a limitation affects a project, the report contains diagnostics, and `ImpactResult.complete` is `false` if dependencies may be missing. The exceptions are variable uses and tables with several names: they cannot be detected, so `complete: true` does not cover them.

## Open questions

These need a decision before the parser is implemented. The documents describe the behavior in the first column.

| Current scope | Alternative | Why it matters |
|---|---|---|
| Native file access only produces a diagnostic | Record `dcl-f` as `REFERENCES` to the table, or analyze record operations fully | It is common in existing RPG code, so impact analysis may miss most table use |
| Copybooks without `**FREE` are skipped | Parse free-form declarations in column-limited copybooks | Prototypes in such copybooks are lost, and calls that use them become `UNKNOWN_SYMBOL` |
| `.sql` files are skipped | Read `CREATE TABLE` statements | Known columns would remove ambiguity in joins and give exact results for `SELECT *` |
