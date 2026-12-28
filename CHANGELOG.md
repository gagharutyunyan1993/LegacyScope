# Changelog

All notable changes of LegacyScope are described here.

## [Unreleased]

The first version: a command-line tool that analyzes RPGLE sources and writes a JSON report, and an explorer that shows this report in the browser.

The archives of a release contain the command line, its license, and the license of the Go library that is a part of it. The explorer is not part of them: it runs [from the source code](frontend/README.md#quick-start), or its built files are hosted as a [static web application](frontend/README.md#publishing-the-files).

### Added: command line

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

### Added: explorer

- **Interactive dependency explorer.** Programs, tables and copybooks as a graph, with a search, filters and a list of all objects.
- **Overview and Detailed modes.** The overview groups procedures and columns with their programs and tables, and the detailed view shows them as objects of their own.
- **Visual impact analysis.** The affected entities by distance, and the path from the change to each of them. The results come from the command line.
- **Dependency evidence.** Every arrow and every step of a path shows its files and line numbers. Diagnostics that may hide dependencies are marked.
- **Local report loading.** Reports are read in the browser. They are not uploaded and not stored.
- **Northstar Parts demo.** A demo project with ten programs and five tables, and the impact results for all of its targets. [A walkthrough](docs/demo-walkthrough.md) shows it in three minutes.
- **Licenses of all libraries** in the built files (`licenses.md`), also of those inside of ELK.js, with the place of their source code.
- **Large project exploration.** A graph with more than 150 objects or 400 connections shows the neighborhood of one object. Tested with a generated project of 1,002 files and 5,000 dependencies.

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
- The explorer has been tested with Chromium only.

The complete list is in [MVP scope](docs/mvp-scope.md#known-limitations).
