# Symbol Resolver

The package `internal/resolver` decides what the names in the parsed files of a project refer to. It carries out [stage 6](analysis-pipeline.md#6-resolve-references) of the analysis.

| Part | State |
|---|---|
| Includes, roles and status of files | Done, described here |
| Entities, calls, tables and columns | Not implemented |

The package works only on the [intermediate representation](data-model.md#intermediate-representation). It opens no files, calls no parser and does not change its input.

## Contract

```go
func ResolveIncludes(sources []Source) (*Result, error)
```

**Input.** One `Source` for each recognized file, in any order:

| Field | Content |
|---|---|
| `File` | The `SourceFile`. Its role is ignored |
| `Unit` | The `ParsedUnit`; `nil` exactly if the file is `FAILED` or `SKIPPED` |
| `Diagnostics` | Problems found before the file was parsed, such as `UNSUPPORTED_LANGUAGE` |

**Output:**

| Field | Content |
|---|---|
| `Files` | All files, sorted by path, with their final role and status |
| `Files[i].Unit` | The `ParsedUnit` if its declarations and references count, otherwise `nil`. The next steps only look at files with a unit |
| `Files[i].Included` | The files that this one includes directly, in the order of the directives and without repetitions. Files of the same directive are sorted by path |
| `Includes` | One link for each directive and each file it matches, with resolution, scope and location |
| `Diagnostics` | All diagnostics that count, in the order of the files. They are not numbered yet |

Files refer to each other by their position in `Files`.

The links have no source entity yet, because programs and procedures do not exist at this point. File, role and scope are enough to find it later.

An error is returned only if the input contradicts itself: a path is given twice, a unit belongs to another file, or the status does not fit the unit. This is a mistake of the caller, never a problem of the analyzed project.

## Steps

```mermaid
flowchart TD
    A[Sort files by path and build the index] --> B[Start with files that count in any case]
    B --> C{File left?}
    C -->|yes| D[Find the files for its directives]
    D --> E[They become copybooks and count, too]
    E --> C
    C -->|no| F[Find groups of files that include each other]
    F --> G[Set roles and status, collect diagnostics]
    D -.->|no match| U[UNRESOLVED_INCLUDE]
    D -.->|several matches| M[AMBIGUOUS_REFERENCE]
    F -.-> Y[CIRCULAR_INCLUDE]
    G -.->|format only for copybooks, not included| X[UNSUPPORTED_FORMAT]
```

## Finding included files

The parser has already turned each directive into [file patterns](analysis-pipeline.md#5-build-intermediate-representation). The resolver takes the first pattern that matches at least one file and ignores the others.

| Pattern | Matches |
|---|---|
| `copybooks/customer.rpgleinc` | Exactly this path |
| `src/CUSTOMER.*` | Files with this name in `src` |
| `**/QRPGLESRC/PRICE.*` | Files with this name in any directory `QRPGLESRC`, also in one directly below the project root |
| `**/LIB/QRPGLESRC/PRICE.*` | The same, but only if the directory is in `LIB` |

- Case is ignored in all parts, also for letters outside of ASCII. Two paths that differ only in case both match.
- Only `**/` at the start and `.*` at the end are special. All other characters, such as `[`, `?` and `*`, stand for themselves.
- `NAME.*` matches every file whose name starts with `NAME` and a dot. `ORDER.*` therefore finds `ORDER.pgm.rpgle`, because the name of a program [ends at the first dot](data-model.md#program).
- `.*` matches only files in the language of the including file. A complete path can lead to any recognized file.
- `FAILED` and `SKIPPED` files are found like all others.

| Matches | Links | Diagnostic |
|---|---|---|
| None, or no patterns | None | `UNRESOLVED_INCLUDE` |
| One | One, `EXACT` | None |
| Several | One for each file, `AMBIGUOUS` | One `AMBIGUOUS_REFERENCE` for the directive |

**Index.** Files are stored in a sorted list under keys with the name first and the directories from the inside out, such as `RPGLE/PRICE/QRPGLESRC/LIB/`. All matches of a pattern stand next to each other, so a search does not look at other files, not even at those with the same name in another library.

## Roles and status

One file format is supported only for copybooks, and the parser cannot know whether another file includes the current one. Such files have `copybookOnly` in their unit. The resolver finds out by following directives:

1. Parsed files without `copybookOnly` and all `.rpgleinc` files count in any case.
2. Every file that is included by a file that counts is a copybook and counts as well. If it was parsed, its own directives are followed.
3. A `copybookOnly` file that was not reached is a program in an unsupported format. Its declarations, references and diagnostics are dropped, and its directives have no effect on other files.

| File | Role | Status |
|---|---|---|
| `.rpgleinc`, or included by a file that counts | `COPYBOOK` | See below |
| Other parsed file that counts | `PROGRAM_SOURCE` | See below |
| `copybookOnly` file that was not reached | `null` | `SKIPPED`, with a single `UNSUPPORTED_FORMAT` |
| Other `FAILED` or `SKIPPED` file | `null` | Unchanged |

A parsed file that counts is `PARTIAL` if the parser reported one of the codes [listed in the data model](data-model.md#sourcefile), otherwise `PARSED`. The status in the input is not used for this. Unresolved, ambiguous and circular includes do not change the status. Files that were not parsed keep their status, even as copybooks.

## Circular includes

All links of a cycle are kept. Each file is followed once, so cycles do not matter for the search.

Files that include each other, directly or through others, form a group (a strongly connected component, found with Tarjan's algorithm). Each group gets one `CIRCULAR_INCLUDE`: in its first file by path, at the first directive of this file that leads to a file of the group or to itself. Two cycles with a common file are one group. A file that includes itself is a group of its own.

Only files that count are looked at.

## Determinism and performance

- The input is sorted by path, by code point. After that, only the order of directives matters. The order of the input has no influence on the result.
- Time and memory grow in proportion to the number of files, directives and links. The number of links can be much larger than the number of directives if many directives fit many files.
- Only direct includes are stored. A list of everything that a file includes through others would need far too much memory for long chains.
- No step uses recursion, so chains and cycles can have any length.

This is checked by `TestTimeOfLargeProjects` and `BenchmarkResolver`.

## Limitations

- Conditional directives are [not evaluated](analysis-pipeline.md#4-parse), so a cycle that a compiler never sees is reported, too.
- `**/` can match directories that are no libraries. The resolver does not know the library list of a job, so several matches stay ambiguous.
- A program that includes itself, or that another file includes, becomes a copybook and defines no program.
- Paths are compared character by character. `é` as one character and as `e` with an accent are different. Letters without a simple counterpart are different, too, such as `ß` and `SS`.
