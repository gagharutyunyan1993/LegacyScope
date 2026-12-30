# MVP Scope

Version 0.1.0 analyzes fully free-form RPGLE and writes JSON reports. For implementation details, see [Architecture](architecture.md), [Data model](data-model.md) and [Analysis pipeline](analysis-pipeline.md).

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

The release archives contain the CLI. The [interactive explorer](../frontend/README.md) is available separately in this repository.

Also in scope:

- **Include directives** (`/copy`, `/include`), including copybooks that declare program prototypes.
- **Column-limited copybooks** containing free-form declarations.
- **Native file declarations** (`dcl-f`) as references to tables.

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

The analyzer accepts SQL statements such as `OPEN`, `FETCH`, `CLOSE`, `EXECUTE` and `COMMIT` without adding any table dependencies. It records a cursor's table access at `DECLARE`. `WORKSTN` and `PRINTER` file declarations are accepted and ignored unless they specify a `handler`.

Detected unsupported constructs produce a diagnostic. For record operations, the diagnostic is attached to the file declaration. See the exceptions under [Known limitations](#known-limitations).

## CLI

```text
legacyscope analyze <project> [--name <name>] [--output <file> [--overwrite]]
legacyscope impact  <project> --target <entity id> [--name <name>] [--output <file> [--overwrite]]
legacyscope --help
legacyscope --version
```

Both commands write the analysis report, and `impact` fills its `impact` field. Without `--output`, the report goes to standard output. Command-line messages go to standard error. Replacing an existing file requires `--overwrite`.

See [Command line](cli.md) for arguments, exit codes and messages.

## Known limitations

- **Native file access is analyzed only partly.** A `dcl-f` declaration creates a reference to its table. Impact analysis treats every column as used, regardless of the actual record operations.
- **Logical files and views are separate tables.** Their underlying physical files are unresolved.
- **Table definitions are not read.** LegacyScope derives columns from references in the code and treats long and short names of the same table as distinct tables.
- **Variable uses are not tracked.** Impact analysis does not follow a value from a column through variables.
- **Binding is not known.** Without module binding information, calls to exported procedures are resolved by name across the project.
- **Subfields in a copybook that nothing includes.** What `amount packed(11:2);` means depends on [where the copybook is included](symbol-resolver.md#places-of-files). If no analyzed file includes it, it is read as code and gets `UNKNOWN_SYMBOL` for `PACKED`.
- **Only UTF-8 files are read.** Sources in other encodings must be converted first. LF, CRLF and CR line endings are accepted.
- **Hidden files and links are skipped.** Files and directories whose names start with a dot, and symbolic links, are not analyzed and do not appear in the report. See [Discover files](analysis-pipeline.md#1-discover-files).

A detected limitation that may hide dependencies produces a diagnostic and sets `ImpactResult.complete` to `false`. Variable uses, logical files, views, alternate table names and unreferenced skipped files go undetected, even when `complete` is `true`.

## To be corrected before 0.1.0

These defects are known and still open. None of them is left for a later version.

- **Ends of other blocks after an open parenthesis (ISSUE-119, medium priority).** In `x const(` and `end-enum;` on the next line, `end-enum` is read as a subtraction, as `end-ds` was before its [correction](release-readiness.md#corrections-of-declarations). The enumeration stays open, so a `dcl-c` directly after it counts as one of its constants and is missing. A call can then use a constant with the same name from another scope and get a wrong target. `end-pr` and `end-pi` have the same mistake, but only cause a second `SYNTAX_ERROR`. The report always contains the `SYNTAX_ERROR`, so `complete` is `false`.
- **Faster search in shared include trees (ISSUE-034, low priority).** [Call resolution](symbol-resolver.md#performance-of-calls) takes quadratic time when thousands of programs or procedures use different copybooks that all lead to the same large tree. This affects performance only.
- **Many queries in one line (ISSUE-044, low priority).** [Table resolution](symbol-resolver.md#performance-of-tables-and-columns) takes quadratic time when hundreds of statements on one line use an unqualified table with other tables, and hundreds of schemas contain a table with that name. This affects performance only.

## Planned for v0.2.0

- **SQL DDL parser.** Reading `CREATE TABLE` from `.sql` files will make the columns of a table known, which removes ambiguity in joins and gives exact results for `SELECT *`. Until then, tables and columns are derived from their use in the code. The design [already allows for it](architecture.md#adding-a-language).

Full analysis of record operations and support for fixed-format RPG are left for later versions.
