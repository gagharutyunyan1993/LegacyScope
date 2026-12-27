# JSON Report

This document defines the contract of the package `backend/internal/report`. It writes a finished [`AnalysisResult`](data-model.md#analysisresult) as canonical JSON:

```go
func Write(w io.Writer, result *model.AnalysisResult) error
```

```mermaid
flowchart LR
    RESOLVER[Resolver] --> PIPELINE[Pipeline]
    GRAPH[Graph] --> PIPELINE
    IMPACT[Impact Analyzer] --> PIPELINE
    VERSION[Version] --> PIPELINE
    PIPELINE --> RESULT[AnalysisResult]
    RESULT --> REPORT[JSON Report]
    REPORT --> WRITER[io.Writer]
```

The package imports only `model` and the standard library.

## Contract

The report contains exactly what the result contains, in the same order. The package does not sort, number or calculate anything, adds no metadata and reads no files. It also does not check whether the result makes sense, for example whether a dependency leads to an existing entity: that is the work of the [graph](dependency-graph.md).

The result is only read. One result can be written several times, also at the same time, and always gives the same bytes on every platform.

## Format

The canonical format is defined in the [data model](data-model.md#json-format). This is the complete report of a project without files:

```json
{
  "schemaVersion": "1.0",
  "analyzerVersion": "0.1.0-dev",
  "project": {
    "name": null
  },
  "files": [],
  "programs": [],
  "procedures": [],
  "variables": [],
  "tables": [],
  "columns": [],
  "dependencies": [],
  "diagnostics": [],
  "impact": null
}
```

Every field is always present. A missing optional value is `null`, and a list without elements is `[]`, also if it is `nil` in the result.

## Text

Only the characters that JSON does not allow in a string are escaped:

| Character | Written as |
|---|---|
| `"` and `\` | `\"` and `\\` |
| U+0008, U+0009, U+000A, U+000C, U+000D | `\b`, `\t`, `\n`, `\f`, `\r` |
| Other characters below U+0020 | `\u0000`, `\u001b` and so on, in lower case |
| All others, also `<`, `>`, `&`, `/`, U+007F and U+FFFD | As they are, in UTF-8 |

### U+2028 and U+2029

Many JSON libraries escape the line separator U+2028 and the paragraph separator U+2029, because they were not allowed in JavaScript strings before 2019. The canonical format writes them as they are.

Replacing `\u2028` in the finished text would be wrong, because a source can also contain these six characters:

| Text | In the report |
|---|---|
| The character U+2028 | The character U+2028 |
| `\u2028`, six characters | `\\u2028` |
| A backslash and the character U+2028 | `\\` and the character U+2028 |

### Invalid text

Text that is not valid UTF-8 is an error, in any field. JSON cannot represent it, and libraries often replace it with U+FFFD without notice: different identifiers would become equal. The error names the place, such as `/impact/items/0/path/0`.

## Versions

Both versions come from the result, never from this package. A real run will use the constants of `internal/version`. Tests with expected reports use the fixed version `0.1.0`, so a new version of LegacyScope does not change these files.

## Errors

| Situation | Result |
|---|---|
| No writer or no result | Error, nothing is written |
| Text that is not valid UTF-8 | Error |
| The writer returns an error | Error; the original one can be found with `errors.Is` |
| The writer takes fewer bytes than it was given and returns no error | `io.ErrShortWrite` |

After the first failure, the writer is not called again. It is never closed.

**After an error, the writer may have received the beginning of a report.** The report is written while it is created, so the caller must not use the output if there was an error.

## Performance

The time grows in proportion to the size of the report. The report is not collected in memory: apart from the result, writing needs about 64 KB, whatever the size. Only a single text that is longer needs more.

The largest part can be the paths of an impact analysis. Every affected entity has its [complete path](impact-analysis.md#complexity), so a chain of 2,000 programs gives a report of about 42 MB.

## Implementation

The package uses `encoding/json/v2` and `encoding/json/jsontext`, which are part of the standard library since Go 1.27. Unlike `encoding/json`, they keep U+2028 and U+2029, write `nil` lists as `[]` and reject invalid UTF-8. The tests compare every report with a second, simple implementation of the format, so a change of the library cannot change the reports unnoticed.
