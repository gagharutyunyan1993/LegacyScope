# Analysis Pipeline

This document describes what happens during one analysis run, from source files to the JSON report. [`pipeline.Analyze`](architecture.md#analysis-pipeline) runs stages 1 to 8 and returns the result; its caller, the [command line](cli.md), writes the report. Component contracts are in [Architecture](architecture.md); entities, fields and diagnostic codes are in the [data model](data-model.md).

## Overview

```mermaid
flowchart TD
    S1[1. Discover files] --> S2[2. Detect language]
    S2 -->|parser available| S3[3. Read source]
    S2 -.->|no parser| D[(Diagnostics)]
    S3 --> S4[4. Parse]
    S3 -.->|unreadable| D
    S4 --> S5[5. Build intermediate representation]
    S4 -.->|syntax problems| D
    S5 --> S6[6. Resolve references]
    S6 --> S7[7. Build dependency graph]
    S6 -.->|unknown, dynamic, ambiguous| D
    S7 --> Q{Impact target given?}
    Q -->|yes| S8[8. Analyze impact]
    Q -->|no| S9[9. Write JSON report]
    S8 --> S9
    D -.-> S9
```

| Stage | Component | Works on |
|---|---|---|
| 1. Discover files | Source Scanner | Project |
| 2. Detect language | Parser Registry | One file |
| 3. Read source | Source Scanner | One file |
| 4. Parse | Parser | One file |
| 5. Build intermediate representation | Parser | One file |
| 6. Resolve references | Symbol Resolver | Project |
| 7. Build dependency graph | Dependency Graph | Project |
| 8. Analyze impact | Impact Analyzer | Project |
| 9. Write JSON report | JSON Report | Project |

Stages 2 to 5 handle each file independently, so a failure affects only that file. Stage 6 starts when all files have been processed.

## Stages

### 1. Discover files

The scanner walks the project root recursively and lists the regular files of every type, sorted by relative path. Paths keep their case and use `/` on every platform.

The scanner skips the following.

- files and directories whose names start with a dot, with everything in such a directory
- symbolic links, and junctions on Windows, wherever they point
- special files such as devices and pipes

| Path | Result |
|---|---|
| `.hidden.rpgle`, `.rpgle` | Skipped |
| `src/.backup/ORDER.rpgle` | Skipped |
| `src/ORDER.pgm.rpgle`, `src.v2/ORDER.rpgle` | Listed |

These rules apply only below the project root. The root itself may have a name that starts with a dot or be a symbolic link, because the user chose it.

The remaining stages ignore skipped files. An include directive that refers to it gets `UNRESOLVED_INCLUDE`.

If a directory cannot be listed, the run stops with a [fatal error](#fatal-errors), because an incomplete list would hide dependencies without a trace. The same applies to a name that is not valid Unicode: it cannot be written to the report unchanged.

### 2. Detect language

The registry uses the file's last extension, ignoring ASCII letter case.

| Extensions | Language | MVP |
|---|---|---|
| `.rpgle`, `.sqlrpgle`, `.rpgleinc` | RPGLE | Parsed |
| `.rpg` | RPG | Skipped |
| `.cbl`, `.cob`, `.cblle`, `.sqlcblle` | COBOL | Skipped |
| `.clp`, `.clle` | CL | Skipped |
| `.pf`, `.lf`, `.dspf`, `.prtf` | DDS | Skipped |
| `.sql` | SQL | Skipped |

A file with any of these extensions is a **recognized file** and always appears in the report. Files in a language without a parser are not read: they are marked `SKIPPED` and get `UNSUPPORTED_LANGUAGE`, so the user can see what was not analyzed. Files with other extensions are ignored and do not appear.

| Path | Result |
|---|---|
| `ORDER.RPGLE`, `order.PGM.RpGlE`, `src.v2/ORDER.sqlrpgle` | RPGLE |
| `ORDER.rpgle.bak`, `ORDER`, `ORDER.` | Ignored |

### 3. Read source

The scanner processes the file in the following order.

1. Read the raw bytes. If this fails, for example because the file was removed after stage 1, the file gets `UNREADABLE_FILE`.
2. Compute the SHA-256 hash of the raw bytes.
3. Check the encoding. Text that is not valid UTF-8 or contains a NUL byte gets `INVALID_ENCODING`. The hash is kept.
4. Remove one byte order mark from the start.
5. Replace every CRLF and every remaining CR with LF.

Later stages receive LF line endings without changes to line numbers. Two files that differ only in line endings have the same text but different hashes.

The scanner reads only regular files inside the project root and never writes to the project. The path is checked again on every read, so a file that was replaced by a link after stage 1 is not read either.

### 4. Parse

The [lexer](lexer.md) splits the text into tokens with exact positions, and the parser works with these tokens.

The RPGLE parser first checks the source format. A source is fully free-form only if `**FREE` starts in column 1 of the first line and the rest of that line is blank. Any other source is column-limited. The check applies to every file separately, because [in RPGLE](https://www.ibm.com/docs/en/i/7.5?topic=statements-fully-free-form) `**FREE` does not carry over to included files.

**Fully free-form files.** The parser splits the text into statements and recognizes the constructs listed in [MVP scope](mvp-scope.md#supported-constructs). A statement ends at its semicolon. Statements that cannot create a dependency are only searched for calls and checked for unbalanced parentheses and unterminated literals.

**Column-limited files.** These are supported only as copybooks, and only for free-form declarations. The parser cannot determine whether another file includes the current one, so it reads every column-limited file in the same limited way and sets `copybookOnly` in the result. Stage 6 [decides whether to keep it](#6-resolve-references).

| Part of a line | Treatment |
|---|---|
| Columns 1–5, and everything after column 80 | Ignored |
| `*` in column 7, or `//` as the first text from column 6 on | Comment |
| `/copy` or `/include` as the first text from column 7 on | Recognized |
| `dcl-pr`, `dcl-s`, `dcl-c`, `dcl-ds` in columns 8–80, with [columns 6 and 7 blank](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/freestmt.htm) | Recognized, including parameters and subfields up to `end-pr` or `end-ds` |
| Blank lines | Ignored |
| Anything else | `UNSUPPORTED_SYNTAX`, one for each unbroken block of such lines |

In both formats, compile-time data at the end of the source (`**CTDATA`, `**FTRANS`, `**ALTSEQ`, or `**` and a blank, in column 1) is ignored as data.

In both formats, conditional directives (`/if`, `/elseif`, `/else`, `/endif`, `/define`, `/undefine`, `/eof`) are not evaluated. All branches, and everything after `/eof`, are analyzed, and the file gets one `CONDITIONAL_COMPILATION` diagnostic.

### 5. Build intermediate representation

The parser returns a `ParsedUnit` with declarations, unresolved references and diagnostics. Four details matter for later stages:

- In RPGLE, `name(x)` can be a call or an array element. The parser cannot always tell, because `name` may be declared in a copybook. It records a reference for every such name and stage 6 decides. Built-in functions, operation codes, operators and qualified subfields are [never calls](rpgle-parser.md#calls).
- A `dcl-f` declaration becomes one or two table references, as described under [native files](#native-files). If a name is given by a variable or constant, the reference contains its name as a symbol, and stage 6 decides between a table and `DYNAMIC_FILE`.
- The meaning of a copybook such as `amount packed(11:2);` depends on where another file includes it. The parser returns [every possible meaning](rpgle-parser.md#files-inside-declarations), and stage 6 chooses.
- Include directives are converted to file patterns:

| Directive | Patterns |
|---|---|
| `/copy LIB/SRCFILE,MEMBER` | `**/LIB/SRCFILE/MEMBER.*`, then `**/SRCFILE/MEMBER.*` |
| `/copy SRCFILE,MEMBER` | `**/SRCFILE/MEMBER.*` |
| `/copy MEMBER` | `**/QRPGLESRC/MEMBER.*` |
| `/copy dir/file.rpgleinc` | `dir/file.rpgleinc` from the project root, then from the directory of the including file |

An argument that contains neither a comma nor `/` nor `.` is a member name. An argument without a comma but with `/` or `.` is a path.

An argument in quotes is always a path and is used exactly as written. A path without a suffix is also tried with `.rpgle` and `.rpgleinc`, in this order and for each directory. Patterns that lead out of the project are left out. An absolute path is treated as relative to the project root.

Patterns are matched ignoring case against all recognized files, **whether or not they could be parsed**. Files [skipped by the scanner](#1-discover-files) are not among them. A pattern that ends in `.*` matches only files in the same language as the including file. The name before it ends at any dot, so `ORDER.*` also matches `ORDER.pgm.rpgle`. The search is described in [Symbol Resolver](symbol-resolver.md#finding-included-files).

`EXEC SQL INCLUDE member` looks for `MEMBER.*` in the directory of the including file. `SQLCA` and `SQLDA` are built-in structures, not files, so including them creates no reference. Other forms, such as a path in quotes, get `UNSUPPORTED_SQL`.

SQL statements are read by the [SQL parser](sql-parser.md).

### Result of stages 1 to 5

Every recognized file gives one entry for the [resolver](symbol-resolver.md), in the order of the paths:

| Situation | `status` | Diagnostic | `sha256` | `ParsedUnit` |
|---|---|---|---|---|
| Parsed | `PARSED` | Only those of the parser, in the `ParsedUnit` | yes | yes |
| No parser for the language | `SKIPPED` | `UNSUPPORTED_LANGUAGE` | `null`, because the file is not read | no |
| Cannot be read | `FAILED` | `UNREADABLE_FILE` | `null` | no |
| Not valid text | `FAILED` | `INVALID_ENCODING` | yes | no |
| The parser panicked | `FAILED` | `PARSER_FAILURE` | yes | no |

- The statuses are preliminary, and the roles are not known yet. Stage 6 decides both, including `PARTIAL` and what happens to files with `copybookOnly`.
- **If a parser panics**, the other files are processed as usual. Everything it found in the file is dropped, because it can be incomplete. The report contains no text of the panic. Only the call of the parser is protected this way: a mistake in the pipeline itself stays visible as an error.
- Files are processed one after the other. Each one is read once, and its text is dropped as soon as it is parsed.
- Any other problem, such as a project directory that cannot be listed or closed, is a [fatal error](#fatal-errors), and there is no result.

### 6. Resolve references

The resolver works in this order:

1. **Includes and roles.** Each include directive takes the first pattern that matches at least one file. The source of `INCLUDES` is the procedure that contains the directive, otherwise the program or copybook. All directives count for roles and cycles, but the place of a directive decides [where the names of the copybook are visible](symbol-resolver.md#visible-names). The [roles](data-model.md#sourcefile) of files are set as described below.
2. **Entities.** Programs, procedures and variables get their identifiers. If a name is declared twice in one scope, the first declaration is used and the resolver reports `DUPLICATE_DECLARATION`. A prototype and the procedure it describes are not duplicates, and neither are declarations in different files. A prototype with `extpgm` describes a program, so it cannot share its name with a procedure. What a duplicate contains is [not used](symbol-resolver.md#duplicate-declarations). A native file in one branch of a condition is [no duplicate](symbol-resolver.md#files-in-conditional-branches) of one in another branch, but one after a block whose branches all declare it. A constant that can also be a call [is ignored](symbol-resolver.md#constants-that-can-be-calls) wherever it would hide a procedure or prototype.
3. **Calls.** Names are looked up as described below.
4. **Database objects.** Tables and columns are created from SQL references, `extname`, `ext` and `dcl-f`. See [Symbol Resolver](symbol-resolver.md#tables-and-columns).
5. **Resolved project.** The results are merged, files get their [final status](symbol-resolver.md#final-status), all lists are sorted, and dependencies and diagnostics are numbered. Later stages keep the order and the numbers, because impact paths refer to them.

**Roles** are found by following include directives:

1. Start with every parsed file that is not marked `copybookOnly`, and with every `.rpgleinc` file.
2. Every file included by a file reached so far becomes a copybook. If it was parsed, its own directives are followed in the same way, until no new files are found.
3. A `copybookOnly` file that was not reached is a program in an unsupported format. Its result is discarded, including references and diagnostics, and it is marked `SKIPPED` with a single `UNSUPPORTED_FORMAT`.

Directives in a skipped program are therefore ignored: they create no dependencies and do not change the roles of other files. The roles do not depend on the order in which files are processed.

Copybooks are not pasted into programs. Each is parsed once, and its declarations are visible where it is included, directly or through another copybook. If its text is a part of a data structure, interface or prototype, the [place of the directive](symbol-resolver.md#places-of-files) decides what it means. A file with several places has several meanings, but its entities exist only once.

**Names** are looked up in this order. The first declaration found decides:

| Step | In a procedure | Outside of procedures |
|---|---|---|
| 1 | Declarations of the procedure | |
| 2 | Copybooks that the procedure includes | |
| 3 | Declarations of the file | Declarations of the file |
| 4 | Copybooks that the file includes outside of procedures | The same |

A copybook also brings what it includes outside of its own procedures, directly or through others. Copybooks are searched in the order of the directives, each one followed by its own includes; if a directive matches several files, they are taken in path order.

A name that only another procedure includes is therefore not visible. Directives in a procedure that is a duplicate or whose name cannot be read make no names visible, but they still create `INCLUDES`.

**Calls** depend on what the name stands for:

| Declaration | Result |
|---|---|
| Variable, constant, parameter or data structure | Array element, not a call: the reference is dropped. This includes subfields of a structure that is not qualified |
| Procedure | `CALLS` to that procedure |
| Prototype with `extpgm` | `CALLS` to the program with that name. A library qualifier is ignored, because source files do not say which library they are compiled into |
| Any other prototype | `CALLS` to the procedure with that name in the visible copybooks or in the same file, in the order of the names. Failing that, to an exported procedure with that `externalName` anywhere in the project |
| None is visible | `UNKNOWN_SYMBOL` |

The details are in [Symbol Resolver](symbol-resolver.md#calls).

If an external name is a named constant, its literal value is used. If this value is no name, such as an empty text, the call or declaration gets `UNSUPPORTED_SYNTAX`. If the external name is a variable, the target is known only at run time: see [dynamic calls](#dynamic-calls) and [native files](#native-files).

**Tables** are identified by the name written in the code. `SALES.CUSTOMERS` and `SALES/CUSTOMERS` are the same table.

**Columns** belong to the table given by their qualifier or, without one, to the only table that can own them. These are the tables in `FROM` and `JOIN` of the same `SELECT`, or the target table of an `UPDATE`, `DELETE` or `INSERT` column list. The target of an `INSERT` never owns columns of the `SELECT` that supplies the rows. The parser replaces table aliases with the table names they stand for.

### 7. Build dependency graph

Entities become nodes and dependencies become edges from `source` to `target`. The graph indexes them in both directions. It also knows which procedures belong to a program or copybook and which columns to a table; this is needed for the start set of the next stage and creates no edges. The details are in [Dependency Graph](dependency-graph.md).

### 8. Analyze impact

This stage runs only if the user gives a target. Supported targets are programs, procedures, tables, columns and copybook files. Variables are rejected, because their uses are not tracked and an empty result would be misleading.

The analysis starts from the target and everything that is part of it:

| Target | Start set |
|---|---|
| Program | The program and its procedures |
| Copybook | The file and its procedures |
| Procedure | The procedure |
| Table | The table and its columns |
| Column | The column, plus dependencies on its table with `allColumns` |

A column that the code never names is also accepted as a target if its table has at least one dependency with `allColumns`. Otherwise columns that are used only through `dcl-f` or `SELECT *` could not be analyzed. Such a column is not added to `columns`.

It then searches the graph by distance, against the direction of the dependencies:

1. Every entity that depends on an affected entity is affected, one step further away.
2. If a procedure is affected, its owner is affected at the same distance and with the same path.
3. An entity is visited once, by its shortest path. Among equally short paths, the one with the lowest dependency numbers, compared in order from the target, is used.

The details, with examples, are in [Impact Analysis](impact-analysis.md).

Entities in the start set are not listed. If the target is a procedure, its owner is listed with distance 0 and an empty path; this is the only item without evidence of its own.

The result identifies potential effects of a change. Determining whether the change actually breaks the code requires further review.

### 9. Write JSON report

The report is [written](json-report.md) in the [canonical JSON format](data-model.md#json-format). The order of the lists and the numbers of dependencies and diagnostics come from [stage 6](#6-resolve-references) and are not changed.

A report file is first written under a temporary name and gets its final name when it is complete, so an error never leaves a damaged report. An existing file is replaced only if this was [requested](cli.md#report-files). The output path must not be one of the files in the report, whatever way leads to it. The rules are in [Report files](json-report.md#report-files).

## Notices

To keep reports [identical across computers](#determinism), diagnostics omit system-specific read errors and parser failure locations. The caller can get these details through the callback `OnNotice`:

| Code | `Detail` |
|---|---|
| `UNREADABLE_FILE` | [Safe reason](#safe-reasons), such as `Access is denied.` |
| `INVALID_ENCODING` | `not valid UTF-8 text` or `contains a NUL byte` |
| `PARSER_FAILURE` | Line of LegacyScope where the parser failed, such as `rpgle/parser.go:142`; empty if it is not known |

- There is exactly one notice for each diagnostic with one of these codes, and none for any other.
- `Path` is relative to the project directory, as in the report.
- The callback is called while the files are processed, in their order, and the analysis waits for it. If a fatal error follows, there can have been notices before.
- It cannot change the settings of the analysis, which are [copied before the first call](architecture.md#analysis-pipeline), or the data of the analysis. It can still change the world outside: if it changes files that have not been read yet, the analysis reads the changed files.
- If it panics, the panic reaches the caller of `Analyze`, like every panic outside of a parser.
- A notice never contains source text, the value of a panic, a stack trace or an absolute path.

### Safe reasons

Errors can be wrapped several times, and the text of every wrapper can contain a path or anything else. The error text is used without searching or truncating it. It is used only if it is known to be harmless:

- the message of the operating system for an error number;
- a fixed text of LegacyScope or the Go library, such as `file does not exist`.

LegacyScope looks for such a cause inside the error, from the outside to the inside and, where several errors are joined, in their order. It uses the first one. If there is none, the reason is `unknown error`.

## Special cases

| Case | Dependency | Diagnostic |
|---|---|---|
| Unsupported syntax | None for that statement | `UNSUPPORTED_SYNTAX`, `UNSUPPORTED_SQL` or `UNSUPPORTED_FORMAT` |
| Native file, name known | `REFERENCES` to the table | `UNSUPPORTED_NATIVE_IO` |
| Native file, name dynamic | Only to the compile-time file | `UNSUPPORTED_NATIVE_IO` and `DYNAMIC_FILE` |
| Included file found but not parsed | `INCLUDES` | The diagnostic of the included file |
| Included file not found | None | `UNRESOLVED_INCLUDE` |
| Damaged file | None, or only from readable statements | `UNREADABLE_FILE`, `INVALID_ENCODING`, `SYNTAX_ERROR` or `PARSER_FAILURE` |
| Circular calls | All, as usual | None |
| Circular includes | All, as usual | `CIRCULAR_INCLUDE` |
| Unknown program | To an external program | `UNKNOWN_PROGRAM` |
| Dynamic call | None | `DYNAMIC_CALL` |
| [Procedure or program that is passed on](rpgle-parser.md#indirect-calls), such as `%paddr(process)` | All others of the statement | `UNSUPPORTED_SYNTAX` |
| Constant that contains no valid name | None | `UNSUPPORTED_SYNTAX` |
| Ambiguous reference | One for each candidate | `AMBIGUOUS_REFERENCE` |

### Unsupported syntax

The parser skips the statement up to its closing semicolon and continues. A statement with an [indirect call](rpgle-parser.md#indirect-calls) is not skipped: it gets the diagnostic, and the rest of it is analyzed. The file is marked `PARTIAL`. A statement is never skipped without a diagnostic.

### Native files

A file declared with `dcl-f` on the `DISK` device, which is the [default](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/freefiledef.htm), gives access to a database table without SQL. RPGLE distinguishes two names, and the program depends on both:

- **The compile-time file** supplies the column layout. It is the name in [`extdesc`](https://www.ibm.com/docs/en/ssw_ibm_i_75/rzasd/fextdesc.htm) or, without it, the declared name. Program-described files, such as `disk(80)`, have none.
- **The run-time file** is the one that is opened. It is the name in [`extfile`](https://www.ibm.com/docs/en/i/7.5.0?topic=keywords-extfilefilename-extdesc) or, without it, the declared name, even if `extdesc` is present. `extfile(*extdesc)` selects the name in `extdesc`.

| Declaration | `REFERENCES` to |
|---|---|
| `dcl-f CUSTOMERS;` | `CUSTOMERS` |
| `dcl-f CUSTOMERS extfile('SALES/CUSTHIST');` | `CUSTOMERS` and `SALES.CUSTHIST` |
| `dcl-f CUST extdesc('CUSTOMERS');` | `CUSTOMERS` and `CUST` |
| `dcl-f CUST extdesc('CUSTOMERS') extfile(*extdesc);` | `CUSTOMERS` |
| `dcl-f CUSTOMERS extfile(fileName);` | `CUSTOMERS`, plus `DYNAMIC_FILE` for the run-time file |
| `dcl-f DATA disk(80);` | `DATA`, as the run-time file |
| `dcl-f DATA disk(80) extfile(fileName);` | None; `DYNAMIC_FILE` for the run-time file |

All these dependencies have `allColumns: true` as a conservative assumption: the declaration does not show which columns are used. Names in `extfile`, `extdesc` and `extname` literals keep their case. The library `*LIBL` means that there is no schema.

`READ`, `CHAIN`, `WRITE`, `UPDATE` and other record operations are not analyzed. Every `DISK` declaration therefore also gets `UNSUPPORTED_NATIVE_IO`, which covers all operations on that file. The operations themselves get no diagnostic.

Files on the `WORKSTN` and `PRINTER` devices are not tables. They create no dependency, and a diagnostic only with a [`handler`](rpgle-parser.md#indirect-calls). Declarations with `SEQ`, `SPECIAL`, `likefile` or `template` get `UNSUPPORTED_SYNTAX`.

### Included files that cannot be parsed

An include directive proves the dependency by itself. If a matching file exists, the resolver creates `INCLUDES` even if the file is `SKIPPED` or `FAILED`. The file keeps its own diagnostic, which has `mayHideDependencies`, so `ImpactResult.complete` is `false`. Its declarations are unavailable, and calls that need them get `UNKNOWN_SYMBOL`.

`UNRESOLVED_INCLUDE` means only that no recognized file matches the directive. It creates no dependency, because there is no file to point to.

### Damaged files

- **Unreadable or undecodable:** the file is marked `FAILED`. Files containing NUL bytes count as undecodable.
- **Malformed statement:** the parser reports one `SYNTAX_ERROR`, skips to the first semicolon after the error and continues with the next statement. If the semicolon is missing, it stops earlier, [where another statement clearly starts](rpgle-parser.md#recovery-after-errors).
- **Missing `end-proc`:** the procedure gets `SYNTAX_ERROR` and ends with its last statement before the next `dcl-proc` or the end of the file. Other declarations without their end keyword are treated [in a similar way](rpgle-parser.md#missing-end-keywords).
- **Parser panic:** the pipeline catches it, reports `PARSER_FAILURE`, marks the file `FAILED` and discards its partial result.

### Cyclic dependencies

Programs that call each other, and recursive procedures, are valid code and get no diagnostic. Impact analysis visits each entity once, so it always finishes.

Circular includes usually rely on conditional directives, which are not evaluated. The resolver follows each included file once. It reports one `CIRCULAR_INCLUDE` for each group of files that include each other: in the first file of the group by path, at its first directive that leads to another file of the group or to itself.

### Unknown programs

If the name is known but no analyzed file defines the program, the resolver creates a `Program` with `external: true` and an ordinary dependency with evidence. The external program can be used as an impact target. Unknown procedures are handled the same way, with `UNKNOWN_PROCEDURE`.

A skipped or failed file defines no program. If the project contains such a file with the called name, for example `PAYMENT.cbl` for a call to `PAYMENT`, the message of `UNKNOWN_PROGRAM` names it.

### Dynamic calls

```text
dcl-pr runReport extpgm(programName);
end-pr;
```

Here the program name is in a variable. There is no provable target, so no dependency is created, and every call gets `DYNAMIC_CALL`. Programs that run a command passed as text can start any other program, so calls to them also get `DYNAMIC_CALL`, in addition to the ordinary dependency and, if it applies, `UNKNOWN_PROGRAM`. The resolver takes their names from a configured list, which contains `QCMDEXC` in the MVP.

Dynamic SQL is reported where its text is supplied: `PREPARE` and `EXECUTE IMMEDIATE` get `DYNAMIC_SQL`. A later `EXECUTE` of the prepared statement gets no second diagnostic.

### Ambiguous references

The resolver creates one dependency for each candidate, all with `resolution: "AMBIGUOUS"` and the same evidence. This happens when:

- several programs or exported procedures have the called name
- an include pattern matches several files
- a column without a qualifier is used where [several tables can own it](#6-resolve-references)
- a table is used both with and without a schema: an unqualified reference then gets a dependency on the unqualified table and on every qualified table with that name; columns of the unqualified table are treated the same way

If one statement refers to the same target both exactly and ambiguously, only the `EXACT` dependency is kept.

## Fatal errors

Only these conditions stop a run:

- the project root does not exist, is not a directory, cannot be read, or its path is not valid UTF-8
- the files of the project [cannot be listed completely](#1-discover-files)
- the impact target does not exist, except for the [columns described above](#8-analyze-impact), or has an unsupported type
- the report cannot be written, the output file exists and may not be replaced, or the output path is one of the analyzed files
- the project name, impact target or analyzer version is not valid UTF-8, or a given name or target is empty
- an internal error occurs outside the parsing of a single file; `Analyze` then panics, and the program ends as described in [Internal errors](cli.md#internal-errors)

A project without supported files is not an error. Its report still lists every recognized file. For a project that contains only `PAYMENT.cbl`:

| List | Entries |
|---|---|
| `files` | 1, with status `SKIPPED` |
| `programs` | 0 |
| `dependencies` | 0 |
| `diagnostics` | 1, `UNSUPPORTED_LANGUAGE` |

All lists are empty only if the project has no recognized files at all.

## Determinism

The same input must produce a byte-identical report on any machine. The following values define the input.

| Input | Appears in the report as |
|---|---|
| Relative path and raw bytes of every recognized file | `files` |
| LegacyScope version | `analyzerVersion`, `schemaVersion` |
| Project name, if set with `--name` | `project.name` |
| Impact target, if set with `--target` | `impact.target` |

Nothing else may influence the report. In particular, the location and name of the root directory and the output path are not part of the input. Without `--name`, `project.name` is `null` rather than the directory name.

File contents are compared as raw bytes. If a version control system converts line endings on checkout, both the input and file hashes change.

A file that cannot be read because of its permissions or a disk error counts as different input, since its bytes are not available.

Rules that follow:

- Files are processed, and lists sorted, by Unicode code point, not by locale.
- The report contains no timestamps, durations, absolute paths, or user and host names.
- Diagnostic messages contain no text from the operating system or from exceptions, because it varies between platforms and languages. Such details are only available as [notices](#notices), which the command line writes to [standard error](cli.md#warnings).
- If files are ever parsed in parallel, results are put back in path order before stage 6.
- The report is written in the [canonical JSON format](data-model.md#json-format), so equal results are also equal bytes.
