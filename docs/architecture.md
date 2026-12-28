# Architecture

LegacyScope reads legacy source code and produces a graph of dependencies in which every edge points to the lines of code that prove it. This document defines the components of the analysis core and the contracts between them.

Related documents:

- [Data model](data-model.md): entities, identifiers and JSON format
- [Analysis pipeline](analysis-pipeline.md): what happens at each stage, including failures
- [MVP scope](mvp-scope.md): what the first version supports
- [ADR-001](adr/001-go-implementation.md): why the core is written in Go
- [ADR-002](adr/002-frontend-architecture.md): why the explorer is a separate web application

## Principles

| Principle | Meaning | How the design enforces it |
|---|---|---|
| Deterministic | The same input always gives the same result | The [input](analysis-pipeline.md#determinism) is defined exactly, and the report has one [canonical form](data-model.md#json-format) |
| Local-first | Analysis works without an internet connection | No component makes network calls |
| Evidence-based | Dependencies are confirmed by source code | `Dependency.evidence` is mandatory; anything that cannot be proven becomes a diagnostic |
| Language-agnostic core | Other languages can be added | Only parsers know a language; everything after them works on the intermediate representation |
| Fault-tolerant | An error in one file does not stop the analysis | Failures are contained per file and reported as diagnostics |
| Read-only | Analyzed files are never modified | Only the Source Scanner opens project files, and only for reading |
| AI-independent | Basic analysis works without language models | No core component depends on a model; AI features may only consume the report |

## Overview

```mermaid
flowchart TD
    SRC[/Source files/] --> SCAN[Source Scanner]
    SCAN --> REG[Parser Registry]
    REG --> RPG[RPGLE Parser]
    REG -.-> FUT[Future Parsers]
    RPG --> IR[Intermediate Representation]
    FUT -.-> IR
    IR --> RES[Symbol Resolver]
    RES --> GRAPH[Dependency Graph]
    GRAPH --> IMPACT[Impact Analyzer]
    IMPACT --> REPORT[/JSON Report/]
```

The [analysis pipeline](#analysis-pipeline) runs the components in this order. It passes data between them and collects diagnostics. Components do not call each other.

## Components

Entity names such as `SourceFile` and `Dependency` are defined in the [data model](data-model.md). Diagnostic codes are listed [there as well](data-model.md#diagnostic-codes).

### Source Scanner

| | |
|---|---|
| **Purpose** | Find the source files of a project and read their text |
| **Input** | Project root directory |
| **Output** | Sorted relative paths of all regular files that are not hidden; hash and text of a file on request, without a byte order mark and with LF line endings |
| **Depends on** | File system |
| **Error handling** | Missing or unreadable root, or a directory that cannot be listed: fatal. Unreadable file: `UNREADABLE_FILE`. Undecodable file: `INVALID_ENCODING`. In both file cases the file is marked `FAILED` and the scan continues |
| **Boundaries** | Does not interpret file content or know which files are source files. Does not follow symbolic links, leave the project root or write to it |

### Parser Registry

| | |
|---|---|
| **Purpose** | Map a file to its language and to the parser for that language |
| **Input** | File path |
| **Output** | Language and parser, or "language known, no parser", or "not a source file" |
| **Depends on** | The languages and parsers registered at startup |
| **Error handling** | A language or extension that is registered twice, in any case of letters, or an invalid extension: fatal at startup |
| **Boundaries** | Decides by extension only. Does not read or parse files. Cannot be changed after it was created. Knows no particular language |

The registry gets one entry for each language:

```go
type Registration struct {
	Language   model.Language
	Extensions []string // of its files, such as ".rpgle"; the case does not matter
	Parse      Func     // nil if there is no parser for the language
}

func NewRegistry(registrations ...Registration) (*Registry, error)
func (r *Registry) Lookup(file string) (model.Language, Func)
```

`Lookup` returns an empty language for a file that is no source file, and no parser for a language that is known but not supported. All entries are in one place, `internal/pipeline/languages.go`.

### Parsers

Every parser is a function with the same contract:

```go
type Func func(file model.SourceFile, text string) model.ParsedUnit
```

The file is a copy for the parser. Whatever the parser does with it, even if it panics or keeps the pointer to the hash, the report contains the values of the scanner.

| | |
|---|---|
| **Purpose** | Turn the text of one file into the intermediate representation |
| **Input** | One `SourceFile` and its text |
| **Output** | One `ParsedUnit` |
| **Depends on** | Intermediate representation types only |
| **Error handling** | Reports `SYNTAX_ERROR` or an `UNSUPPORTED_*` diagnostic and continues with the next statement. An unexpected failure (a panic) is caught by the pipeline and becomes `PARSER_FAILURE`. Go cannot catch a stack overflow, so the depth of recursion must not depend on the source |
| **Boundaries** | Sees one file at a time. Does not open other files, follow includes, or decide what a name refers to |

All language-specific rules live here: statement syntax, name case, built-in functions, comments, embedded SQL extraction and include path conventions.

**RPGLE Parser** is the only parser in the MVP. It accepts fully free-form sources and, for copybooks only, free-form declarations in column-limited sources. Embedded SQL is handled by a separate SQL component, `parser/sql`, so that a future COBOL parser can reuse it.

### Intermediate Representation

| | |
|---|---|
| **Purpose** | Describe the content of a file independently of its language |
| **Input** | Produced by parsers |
| **Output** | Consumed by the Symbol Resolver |
| **Depends on** | `SourceLocation`, `Diagnostic` |
| **Error handling** | None: it is plain data. A unit parsed with errors holds everything that was recognized plus the diagnostics |
| **Boundaries** | Holds unresolved names, not entity identifiers. Internal: never part of the JSON report |

Its structure is described in [Data model: intermediate representation](data-model.md#intermediate-representation).

### Symbol Resolver

| | |
|---|---|
| **Purpose** | Create entities and decide what every name refers to |
| **Input** | All recognized files with their status, and the `ParsedUnit` of each parsed file |
| **Output** | Entities, `Dependency` list, final role and status of each file, diagnostics; all sorted, and dependencies and diagnostics numbered |
| **Depends on** | Intermediate representation, data model |
| **Error handling** | Names that cannot be resolved never stop the stage. See [special cases](analysis-pipeline.md#special-cases) |
| **Boundaries** | The only component that assigns entity identifiers and creates dependencies. Never guesses: if several targets fit, all are reported as `AMBIGUOUS` |

### Dependency Graph

| | |
|---|---|
| **Purpose** | Answer "what does X depend on" and "what depends on X" |
| **Input** | Entities and dependencies |
| **Output** | Directed multigraph with lookup in both directions, and the owner and members of each entity |
| **Depends on** | Data model |
| **Error handling** | Input that contradicts the data model, such as a dependency whose endpoint does not exist, is a programming error and is fatal |
| **Boundaries** | In-memory index only. Does not add, merge or drop dependencies. Cycles are valid |

It is a multigraph because one program can depend on the same target in several places, each with its own evidence. The contract is described in [Dependency Graph](dependency-graph.md).

### Impact Analyzer

| | |
|---|---|
| **Purpose** | Find everything that may be affected by a change to one entity |
| **Input** | Dependency graph, diagnostics, target entity identifier |
| **Output** | `ImpactResult` |
| **Depends on** | Dependency graph, data model |
| **Error handling** | Unknown or unsupported target: fatal, with the reason. An empty result is never returned in place of an error |
| **Boundaries** | Runs only when a target is given. Reports possible impact, not certainty. Does not calculate a risk level |

The contract and the algorithm are described in [Impact Analysis](impact-analysis.md).

### JSON Report

| | |
|---|---|
| **Purpose** | Serialize the result in canonical form |
| **Input** | `AnalysisResult` |
| **Output** | JSON document in the [canonical format](data-model.md#json-format) |
| **Depends on** | Data model |
| **Error handling** | Output cannot be written, or a text is not valid UTF-8: fatal. An output path that is one of the files in the report is rejected, whatever way leads to it. An existing file is replaced only in the mode `Overwrite`. The previous report survives every error before the replacement |
| **Boundaries** | Does no analysis and keeps the order and numbers of the resolver. Contains paths and line numbers but no source text. Creates no directories |

The contract is described in [JSON Report](json-report.md).

### Analysis Pipeline

| | |
|---|---|
| **Purpose** | Run a complete analysis with one call |
| **Input** | Project root directory and options |
| **Output** | `AnalysisResult`, ready for the JSON report |
| **Depends on** | All components above except the JSON report |
| **Error handling** | Turns failures of single files into diagnostics. Every fatal error names its stage and keeps its reason; there is no result then |
| **Boundaries** | Writes nothing: no report, no file and no message. The caller, `cli`, decides where the report goes |

```go
func Analyze(root string, options Options) (*model.AnalysisResult, error)

type Options struct {
	ProjectName     *string      // appears in the report; nil if there is none
	Target          *string      // identifier of the entity whose impact is analyzed; nil if there is none
	AnalyzerVersion string       // appears in the report; the version of LegacyScope if empty
	OnNotice        func(Notice) // receives details that do not belong in the report; can be nil
}

type Notice struct {
	Code   model.DiagnosticCode
	Path   string
	Detail string
}
```

- **Input.** The root, and the name and target if they are given, must not be empty. All texts must be valid UTF-8. They are used exactly as given. This is checked before the project is opened.
- **Copy of the options.** `Analyze` copies the options, including the values behind the pointers, before it checks them and before it calls `OnNotice`. Later changes of these variables have no effect, not even from the callback.
- **Notices.** They are described in [Analysis pipeline: notices](analysis-pipeline.md#notices).
- **Ownership.** The result belongs to the caller. It shares no data with the options or with other results and does not need the project any more. It contains no source text, intermediate representation or graph.
- **Concurrency.** Several analyses can run at the same time. One analysis processes its files one after the other.

## Error policy

There are two kinds of errors:

- **Diagnostics** describe problems in the analyzed code. They are part of the report, and the analysis continues.
- **Fatal errors** mean that no meaningful report can be produced. They stop the run with a message and a non-zero exit code.

A panic of a parser is a diagnostic, because it concerns only one file. Any other panic is a mistake in LegacyScope or in the callback of the caller. No package under `internal/` catches it, neither `pipeline.Analyze` nor `cli.Run`, so tests and other callers see it. Only the program in `cmd/legacyscope` does: it ends with [exit code 1](cli.md#internal-errors) and shows the line that failed, but never the value of the panic or a stack trace.

This protects one goroutine, so code that starts goroutines must handle their panics itself. Fatal errors of the Go runtime, such as a stack overflow, cannot be caught.

## Code layout

The core is written in Go; [ADR-001](adr/001-go-implementation.md) explains why. The module root is `backend/`.

| Directory in `backend/` | Contents |
|---|---|
| `cmd/legacyscope/` | Entry point; only passes arguments and streams to `cli`, and turns a closed pipe and a [panic](#error-policy) into ordinary errors |
| `internal/cli/` | Command line: arguments, help, messages and exit codes. It calls `pipeline` and then `report`, and does nothing with files itself. See [Command line](cli.md) |
| `internal/version/` | Application and schema versions |
| `internal/failure/` | Finds the line of LegacyScope that led to a panic |
| `internal/model/` | Entities and intermediate representation |
| `internal/scanner/` | Source Scanner |
| `internal/lexer/` | Splits source text into tokens for the parsers; see [Lexer](lexer.md) |
| `internal/parser/` | Parser contract and Parser Registry |
| `internal/parser/rpgle/` | RPGLE Parser; see [RPGLE Parser](rpgle-parser.md) |
| `internal/parser/sql/` | Embedded SQL, shared by all languages that contain it; see [SQL Parser](sql-parser.md) |
| `internal/resolver/` | Symbol Resolver; see [Symbol Resolver](symbol-resolver.md) |
| `internal/graph/` | Dependency Graph; see [Dependency Graph](dependency-graph.md) |
| `internal/impact/` | Impact Analyzer; see [Impact Analysis](impact-analysis.md) |
| `internal/pipeline/` | Analysis pipeline: runs the components and collects diagnostics. See [above](#analysis-pipeline) |
| `internal/report/` | JSON Report; see [JSON Report](json-report.md) |
| `internal/measure/` | Measures memory and time in tests; no other code imports it. See [Testing](testing.md) |
| `internal/tempdir/` | Temporary directories for tests; no other code imports it |
| `tools/fuzz/` | Runs all fuzz targets and keeps the inputs that failed. It is no part of the product; see [Continuous integration](continuous-integration.md#fuzzing) |
| `tools/release/` | Builds the archives of a release. It is no part of the product; see [Release](release.md) |
| `tests/correctness/` | Scenarios with independent expectations and metrics; see [Correctness Audit](correctness-audit.md) |
| `tests/demo/` | Compares the analysis of the [demo project](../demos/northstar-parts/README.md) with its documents |
| `tests/integration/` | Tests with generated projects; see [Integration Testing](integration-testing.md) |
| `tests/fixtures/expected/` | Expected results of the [reference samples](../samples/rpgle/README.md) |

Import rules:

- `model`, `version`, `failure`, `measure` and `tempdir` import no other package of the project.
- `scanner`, `lexer`, `parser`, `resolver`, `graph` and `report` import `model` if they need it, but not each other. There are two exceptions inside the parser: `parser/rpgle` imports `lexer` and `parser/sql`, and `parser/sql` imports `lexer`.
- `impact` imports `model` and `graph`.
- `pipeline` connects the components. Only `cli` imports `pipeline`.
- `cli` imports only `pipeline`, `report`, `model` and `version`.
- `cmd/legacyscope` imports only `cli`, `failure` and `version`.
- `tools/fuzz` imports nothing of the project.
- `tools/release` imports only `version`.
- `os.Exit` is called only in `cmd/legacyscope`. All other code returns errors or exit codes.

## Explorer

The explorer in `frontend/` is a separate web application. It reads JSON reports and nothing else: it does not call the core, and the core does not know it. Therefore the [JSON format](data-model.md#json-format) is the only contract between them.

The explorer adds no facts. It groups dependencies for display, and every arrow leads back to the original dependencies and their evidence. It also calculates no impact: it shows results of the [Impact Analyzer](#impact-analyzer), and gives the command for a missing one. See [Graph projection](graph-projection.md), [Visual impact analysis](visual-impact-analysis.md), [ADR-002](adr/002-frontend-architecture.md) and the [README of the explorer](../frontend/README.md).

## Adding a language

1. Implement the parser contract in a new package under `internal/parser/`.
2. Register the parser in `internal/pipeline/languages.go`. The processing of files does not change.
3. Add sample sources and tests.

If a new language needs changes in `resolver`, `graph` or `impact`, the intermediate representation is missing a concept. Extend the representation rather than adding a language check to the core.

The SQL DDL parser planned for v0.2.0 follows the same steps. It will claim `.sql` files and add declarations of tables and columns to the intermediate representation. The resolver will then match SQL references against these declarations and fall back to today's behavior for tables without one.
