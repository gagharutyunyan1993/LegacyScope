# Changelog

## [0.1.0] - 2026-12-29

The first version includes a command-line RPGLE analyzer and a browser-based report explorer.

Release archives include the CLI, a short guide and the project and Go licenses. The explorer runs separately [from source](frontend/README.md#quick-start) or as a [static web application](frontend/README.md#publishing-the-files).

### Added: command line

- **Fully free RPGLE.** Declarations, procedures, scopes, calls and copybooks in `**FREE` sources, with diagnostics and recovery after malformed statements.
- **Embedded SQL.** Table and column dependencies in `SELECT INTO`, `DECLARE CURSOR`, `INSERT`, `UPDATE` and `DELETE`, including joins.
- **Native file declarations.** `dcl-f` for database files, with `extfile` and `extdesc`, and external data structures (`extname`, `ext`) are linked to their tables.
- **Program and procedure resolution.** Project-wide resolution of program calls (`extpgm`) and local or exported procedure calls. Reports all possible targets as `AMBIGUOUS` when necessary.
- **Copybook resolution.** `/copy`, `/include` and `EXEC SQL INCLUDE`, also nested and circular, and free-form declarations in column-limited copybooks.
- **Dependency graph.** Seven types of dependencies: `CALLS`, `INCLUDES`, `READS`, `WRITES`, `UPDATES`, `DELETES` and `REFERENCES`. Every dependency includes its source file and lines.
- **Impact analysis.** Affected programs, procedures and copybooks, with distances and paths from program, procedure, table, column or copybook targets. Detected analysis gaps set `complete` to `false`.
- **Canonical JSON reports.** Identical inputs and analyzer versions produce byte-identical reports.
- **Command line.** `analyze` and `impact`, with documented exit codes. Existing files require `--overwrite`, and detected source files are protected from replacement.
- **Platforms.** Executables for Windows, Linux and macOS, each for amd64 and arm64.

### Added: explorer

- **Dependency explorer.** Search and filter programs, tables and copybooks in the graph or entity list.
- **Overview and Detailed modes.** Overview groups procedures and columns with their owners. Detailed shows them individually.
- **Visual impact analysis.** Explore CLI results by distance and follow the dependency path to each affected entity.
- **Dependency evidence.** Graph connections and path steps include source locations. Diagnostics that may hide dependencies are marked.
- **Local report loading.** The browser reads reports locally without uploads or persistent storage.
- **Northstar Parts demo.** Ten programs and five tables, with precomputed impact results for all supported targets. [A walkthrough](docs/demo-walkthrough.md) shows it in three minutes.
- **Third-party notices** in `licenses.md`, including embedded ELK.js components and links to their source code.
- **Large project exploration.** Graphs with more than 150 objects or 400 connections show a selected entity and its neighbors. Tested with a generated project of 1,002 files and 5,000 dependencies.

### Known limitations

- **Fixed-format RPG** and column-limited program sources are unsupported and produce diagnostics.
- **COBOL.** Files appear in reports without analysis.
- **Dynamic dependencies.** Runtime program and file names, dynamic SQL and indirect calls through `%paddr`, `%handler`, `%parser`, `%gen` or a file `handler` produce diagnostics and make impact results incomplete for every target.
- **SQL.** Subqueries, common table expressions, `UNION`, `MERGE`, `CALL` and DDL are unsupported and produce diagnostics.
- **Record operations** such as `READ`, `CHAIN` and `UPDATE` are unsupported. File declarations count as use of all table columns.
- **Subfields in a copybook of their own (ISSUE-066).** A copybook that contains only subfields and is included inside a `dcl-ds` can get wrong `UNKNOWN_SYMBOL` diagnostics. No dependency is lost, but `complete` is `false`.
- **Data flow through variables, logical files and views.** Variable values are untracked. Logical files and views are treated as separate tables. These gaps produce no diagnostic and may occur in results marked `complete: true`.
- **Validation.** Test sources and language rules are based on IBM documentation. IBM i compilation and production projects remain unverified.
- **Only UTF-8 sources** are read.
- **Unsigned executables.** Windows and macOS may warn you or refuse to start them.
- **Browsers.** The explorer has been tested with Chromium only.

See [MVP scope](docs/mvp-scope.md#known-limitations) for all known limitations.
