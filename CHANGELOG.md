# Changelog

All notable changes of LegacyScope are described here.

## [Unreleased]

The first version: a command-line tool that analyzes RPGLE sources and writes a JSON report.

### Added

- **Fully free RPGLE.** Files that start with `**FREE`: declarations, procedures, scopes, calls and copybooks. Damaged statements are reported, and the code after them is still analyzed.
- **Embedded SQL.** Tables and columns that `SELECT INTO`, `DECLARE CURSOR`, `INSERT`, `UPDATE` and `DELETE` read, change or refer to, also in joins.
- **Native file declarations.** `dcl-f` for database files, with `extfile` and `extdesc`, and external data structures (`extname`, `ext`) are linked to their tables.
- **Program and procedure resolution.** Calls to programs (`extpgm`) and to local and exported procedures, across the whole project. If several targets are possible, all of them are reported as `AMBIGUOUS`.
- **Copybook resolution.** `/copy`, `/include` and `EXEC SQL INCLUDE`, also nested and circular, and free-form declarations in column-limited copybooks.
- **Dependency graph.** Every dependency names the file and the lines that prove it.
- **Impact analysis.** Which programs, procedures and copybooks a change of a program, procedure, table, column or copybook affects, at which distance and through which dependencies. `complete` is `false` if a detected problem can hide something.
- **Canonical JSON reports.** The same sources always give the same bytes.
- **Command line.** `analyze` and `impact`, with documented exit codes. Existing files are only replaced with `--overwrite`, and source files that the analysis has found never.
- Programs for Windows, Linux and macOS, each for amd64 and arm64.

### Known limitations

- **Fixed-format RPG is not supported**, and neither are column-limited program sources. Such code gets a diagnostic.
- **COBOL is not supported.** COBOL files are listed in the report, but not analyzed.
- **Dynamic dependencies are not resolved.** Programs, files and SQL statements whose names are known only at run time get a diagnostic instead of a dependency. The same applies to indirect calls with `%paddr`, `%handler`, `%parser`, `%gen` or the `handler` of a file. One such place in the project makes `complete` `false` for every target.
- **SQL.** Subqueries, common table expressions, `UNION`, `MERGE`, `CALL` and DDL are reported as not supported. Table definitions are not read.
- **Record operations** such as `READ`, `CHAIN` and `UPDATE` are not analyzed. The table of a file declaration counts as used with all its columns.
- **Subfields in a copybook of their own (ISSUE-066).** A copybook that contains only subfields and is included inside a `dcl-ds` can get wrong `UNKNOWN_SYMBOL` diagnostics. No dependency is lost, but `complete` is `false`.
- **Values are not followed through variables**, and logical files and views count as separate tables. These cases get no diagnostic, so `complete: true` does not cover them.
- **Never checked with a compiler of IBM i.** The rules and the test sources were derived from the documentation of IBM. There are no measurements with production code yet.
- **Only UTF-8 sources** are read.
- The programs are not signed, and only those for Windows amd64 and Linux amd64 have been started so far.

The complete list is in [MVP scope](docs/mvp-scope.md#known-limitations).
