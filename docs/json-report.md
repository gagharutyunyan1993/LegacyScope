# JSON Report

This document defines the contract of the package `backend/internal/report`. It writes a finished [`AnalysisResult`](data-model.md#analysisresult) as canonical JSON, to any writer or safely to a file:

```go
func Write(w io.Writer, result *model.AnalysisResult) error
func WriteFile(outputPath, projectRoot string, result *model.AnalysisResult) error
```

Both write the same bytes. They differ in what is left after an error:

| | `Write` | `WriteFile` |
|---|---|---|
| Destination | Any `io.Writer`, such as standard output | A file |
| After an error | The writer may have received the beginning of a report | A previous report is unchanged; there is never a partial one |
| Source files | Unknown to the writer | [Protected](#protected-source-files) |

```mermaid
flowchart LR
    RESOLVER[Resolver] --> PIPELINE[Pipeline]
    GRAPH[Graph] --> PIPELINE
    IMPACT[Impact Analyzer] --> PIPELINE
    VERSION[Version] --> PIPELINE
    PIPELINE --> RESULT[AnalysisResult]
    RESULT --> REPORT[JSON Report]
    REPORT --> WRITER[io.Writer]
    REPORT --> FILE[(Report file)]
```

The package imports only `model` and the standard library.

## Contract

The report contains exactly what the result contains, in the same order. The package does not sort, number or calculate anything, adds no metadata and does not read the source files. It also does not check whether the result makes sense, for example whether a dependency leads to an existing entity: that is the work of the [graph](dependency-graph.md).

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

**After an error, the writer may have received the beginning of a report.** The report is written while it is created, so the caller must not use the output if there was an error. `WriteFile` does not have this problem.

## Report files

`WriteFile` never writes into an existing file. It creates a complete new one and then puts it in the place of the old one:

```mermaid
flowchart TD
    CHECK[Check the path and protect source files] --> TEMP[Create a temporary file in the same directory]
    TEMP --> WRITE[Write the report]
    WRITE --> SYNC[Copy permissions, sync, close]
    SYNC --> AGAIN[Check the path again]
    AGAIN --> RENAME[Rename the temporary file]
    RENAME --> DONE[Done]

    WRITE -->|Error| CLEAN[Remove the temporary file]
    SYNC -->|Error| CLEAN
    AGAIN -->|Error| CLEAN
    RENAME -->|Error| CLEAN
```

If any step fails, the old report still has all its bytes. If the new file cannot replace the old one, that is an error; the old one is never removed to make place.

### Output path

A relative path begins at the current directory, not at the project. The report can be inside or outside of the project and needs no particular extension.

| Path | Result |
|---|---|
| New file in an existing directory | Created |
| Existing regular file that is no source file | Replaced |
| Report in a directory that is reached through a link | Written there |
| Empty path, directory, or path that ends with a separator | Error |
| Directory that does not exist | Error; it is not created |
| Link, also a broken one, or special file such as a device or pipe | Error |
| Read-only file | Error on every platform |
| On Windows: a stream (`report.json:x`), a device name (`NUL`), or a name that ends with a dot or space | Error |

**An existing file is replaced whatever it contains**, unless it is one of the source files below. `WriteFile` does not check whether it is a report.

### Protected source files

All files in the `files` list of the result are protected, whatever their status: also those that could not be read or have no parser. A path is rejected if one of these is true:

- **It leads to the same file.** The operating system compares the files, not their names. This covers absolute paths, `..`, linked directories, a project root that is a link, hard links, and names in another case if the file system ignores it.
- **It is the place of a source file**, that is, the same name in the same directory, even if the source file has disappeared since the analysis. On Windows and macOS, the case of the name does not matter here.

If a file cannot be compared, for example because the project directory has disappeared, the report is not written: it would not be known whether a source file is lost.

Files that the analysis does not list, such as text files, [hidden files and links](analysis-pipeline.md#1-discover-files), are not protected.

### Temporary files

They are called `.legacyscope-report-*.tmp` with a random part. The scanner ignores them because of the dot. After an error, the file is removed; if this fails, too, the error contains both reasons. If the process is killed, its temporary file stays. It can be deleted by hand; LegacyScope never deletes it, because it could belong to another process.

### Permissions

On Unix, a new report can be read and written only by its owner (`0600`), because it describes internal systems. A replaced report keeps the permission bits of the old one. The new file belongs to the user who runs LegacyScope; other owners, groups and access lists are not copied. On Windows, it gets the access rights of its directory.

### Limits

- **Replacement.** On Unix, a rename within one directory is atomic on a local file system: other programs see the old or the new report. On Windows, Go does not guarantee this, and the system can refuse to replace a file that another program has open. This is an error, and the old report stays.
- **Several processes.** Reports that are written to one path at the same time do not mix. Any of them can be the last one. On Windows, some of them can fail with "Access is denied".
- **Changes by other programs.** The path is checked again directly before the rename, but another program can still replace a directory or file in the short time between. This is protection against mistakes, not against an attacker who can write to the same directory.
- **File systems.** The protection needs a file system with stable file identities. Some network file systems do not have them.
- **Power failure.** The report is synced before the rename, but the directory is not, so there is no promise which report exists after a power failure.

## Performance

The time grows in proportion to the size of the report. The report is not collected in memory: apart from the result, writing needs about 64 KB, whatever the size. Only a single text that is longer needs more.

The largest part can be the paths of an impact analysis. Every affected entity has its [complete path](impact-analysis.md#complexity), so a chain of 2,000 programs gives a report of about 42 MB.

`WriteFile` compares an existing destination with every source file, twice, but does not read them. This takes about 0.1 ms for each file and check on Windows, so replacing a report for 10,000 files takes about two seconds longer. For a new file, only the names are compared.

## Implementation

The package uses `encoding/json/v2` and `encoding/json/jsontext`, which are part of the standard library since Go 1.27. Unlike `encoding/json`, they keep U+2028 and U+2029, write `nil` lists as `[]` and reject invalid UTF-8. The tests compare every report with a second, simple implementation of the format, so a change of the library cannot change the reports unnoticed.
