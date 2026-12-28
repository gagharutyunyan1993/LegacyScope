# MVP Scope

The first version, v0.1.0, is a command-line tool that analyzes fully free-form RPGLE and writes a JSON report. This document sets its limits. The design behind it is in [Architecture](architecture.md), [Data model](data-model.md) and [Analysis pipeline](analysis-pipeline.md).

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
| Interactive web explorer | Available separately |
| PostgreSQL | ❌ |
| Authentication | ❌ |

This table describes the command line and the contents of its release archives. The [explorer](../frontend/README.md), a web application that shows the reports, was added later. It is a part of this repository, but not of the archives.

Also in scope:

- **Include directives** (`/copy`, `/include`). The `INCLUDES` dependency type requires them, and program prototypes usually live in copybooks.
- **Column-limited copybooks**, for free-form declarations only. Fixed-format RPG itself stays out of scope.
- **Native file declarations** (`dcl-f`), as references to tables. Record operations stay out of scope.

## Supported constructs

| Area | Supported | Not supported |
|---|---|---|
| Source format | Files that start with `**FREE` | Column-limited program sources |
| Column-limited copybooks | `dcl-pr`, `dcl-s`, `dcl-c`, `dcl-ds`, `/copy`, `/include` | Everything else, including fixed-format specifications |
| Declarations | `dcl-s`, `dcl-c`, `dcl-ds` with subfields, also `PSDS` and `INFDS` with [predefined subfields](rpgle-parser.md#declarations), `dcl-pi`, `dcl-pr`, `dcl-proc` | |
| External data structures | `extname`, and `ext` with the name of the structure | `ext` without `extname` and without a name |
| Native files | `dcl-f` for `DISK` files, with `extfile` and `extdesc` | Record operations (`READ`, `CHAIN`, `WRITE`, `UPDATE` and others), run-time file names, `SEQ`, `SPECIAL`, `likefile`, `template` |
| Calls | `callp` and calls by name, to programs (`extpgm`) and procedures (`extproc`, local or exported) | Calls through a variable or procedure pointer; [indirect calls](rpgle-parser.md#indirect-calls) with `%paddr`, `%handler`, `%parser`, `%gen` or the `handler` of a file |
| Includes | `/copy`, `/include`, `EXEC SQL INCLUDE` | Evaluation of `/if`, `/define` and similar directives |
| SQL statements | `SELECT INTO`, `DECLARE CURSOR` for a `SELECT`, `INSERT`, `UPDATE`, `DELETE` | Dynamic SQL, `MERGE`, `CALL`, DDL |
| SQL structure | One table, or joins with `ON` | Subqueries, common table expressions, `UNION` |

SQL statements that access no table by name, such as `OPEN`, `FETCH`, `CLOSE`, `EXECUTE` and `COMMIT`, are accepted and ignored. A cursor's table access is recorded at its `DECLARE`. Files on the `WORKSTN` and `PRINTER` devices are accepted and ignored, because they are not tables, unless they have a `handler`.

Unsupported constructs always produce a diagnostic. They are never ignored silently. Record operations are covered by the diagnostic of the file declaration.

## CLI

```text
legacyscope analyze <project> [--name <name>] [--output <file> [--overwrite]]
legacyscope impact  <project> --target <entity id> [--name <name>] [--output <file> [--overwrite]]
legacyscope --help
legacyscope --version
```

`analyze` and `impact` write the same report. `impact` also fills the `impact` field. Without `--output` the report goes to standard output; messages always go to standard error. An existing file is only replaced with `--overwrite`.

The complete contract, with the rules for arguments, exit codes and messages, is in [Command line](cli.md).

## Known limitations

- **Native file access is analyzed only partly.** A file declared with `dcl-f` is linked to its table, but the report does not show whether the program reads or changes it, or which columns it uses. Impact analysis treats all columns as used.
- **Logical files and views are separate tables.** The link to the physical file they are based on is not known.
- **Table definitions are not read.** Columns are known only if the code names them, and long and short names of the same table are treated as different tables.
- **Variable uses are not tracked.** Impact analysis does not follow a value from a column through variables.
- **Binding is not known.** Sources do not say which modules form a program, so a call to an exported procedure is matched by name across the whole project.
- **Subfields in a copybook of their own (ISSUE-066).** A copybook that contains only subfields and is included inside a `dcl-ds` is read alone. Data types with a length, such as `char(10)`, are then reported as `UNKNOWN_SYMBOL`. No dependency is lost, but `ImpactResult.complete` is `false`.
- **Only UTF-8 files are read.** Sources in other encodings must be converted first. LF, CRLF and CR line endings are accepted.
- **Hidden files and links are skipped.** Files and directories whose names start with a dot, and symbolic links, are not analyzed and do not appear in the report. See [Discover files](analysis-pipeline.md#1-discover-files).

Where a limitation affects a project, the report contains diagnostics, and `ImpactResult.complete` is `false` if dependencies may be missing. The exceptions are variable uses, logical files, views, tables with several names, and skipped files that the analyzed code does not refer to: they are not detected, so `complete: true` does not cover them.

## Planned for v0.2.0

- **SQL DDL parser.** Reading `CREATE TABLE` from `.sql` files will make the columns of a table known, which removes ambiguity in joins and gives exact results for `SELECT *`. Until then, tables and columns are derived from their use in the code. The design [already allows for it](architecture.md#adding-a-language).
- **Faster search in shared include trees (ISSUE-034, low priority).** If thousands of programs or procedures each include a different copybook, and all of these lead to the same tree of thousands of files, [resolving calls](symbol-resolver.md#performance-of-calls) takes quadratic time. The results are correct.
- **Many queries in one line (ISSUE-044, low priority).** Hundreds of statements in the same line that all use a table without a schema, together with other tables, take [quadratic time](symbol-resolver.md#performance-of-tables-and-columns) if hundreds of schemas have a table with this name. The results are correct.
- **End of a data structure after an open parenthesis (ISSUE-038, low priority).** In `x char(` and `end-ds;` on the next line, `end-ds` is read as a subtraction. The structure is closed by the next statement that cannot belong to it, and gets a second `SYNTAX_ERROR`.
- **Repeated declarations of a file (ISSUE-040, low priority).** If two `dcl-f` in one scope have the same name, [both create dependencies](symbol-resolver.md#limitations). To drop the second one, the intermediate representation must also contain declarations of files.
- **Values in parentheses after the name of a constant.** If the name stands on the next line, as in `dcl-c` and `K (1);`, it is [taken for a call](rpgle-parser.md#damaged-declarations); on one line it is a constant. Whether a compiler accepts `dcl-c K (1);` must be checked on IBM i. [Its documentation](https://www.ibm.com/docs/en/i/7.5.0?topic=statement-free-form-named-constant-definition) does not say so.

Full analysis of record operations and support for fixed-format RPG are left for later versions.
