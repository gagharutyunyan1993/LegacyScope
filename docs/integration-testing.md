# Integration Testing

The [reference samples](../samples/rpgle/README.md) are small and written by hand. The tests in `backend/tests/integration/` add what they cannot show: projects with a thousand programs, several levels of calls, programs with the same name in different libraries, damaged files, and sources that change between two runs. Other kinds of tests are described in [Testing](testing.md).

All projects are generated in temporary directories. Neither the sources nor the reports are stored in Git.

## Commands

Run in `backend/`:

```bash
go test ./tests/integration                             # small projects
go test -tags=integration -count=1 ./tests/integration  # the compiled program and large projects, about one minute
```

| | Default suite | With the tag `integration` |
|---|---|---|
| What runs | The command line inside the process of the tests, so that the race detector sees it | The compiled program as a process of its own |
| Programs in "Mass Dependency" | 1, 10 | 1, 10, 100, 1,000 |
| Programs in "Settlement System" | 1, 32 | 1, 32, 1,000 |
| Tests | All | The same |

On a computer without Go, build the tests with `go test -c -tags=integration` and name the program in the variable `LEGACYSCOPE_BINARY`. The tests have no limit for the time.

## Structure

| File | Contents |
|---|---|
| `generator_test.go` | Sources of the projects, and ways to write them |
| `helpers_test.go` | Expected reports, running of commands, comparison |
| `binary_test.go` | Program and sizes for the tag `integration` |
| `large_project_test.go` | "Mass Dependency" |
| `enterprise_test.go` | "Settlement System", also with a damaged file |
| `changes_test.go` | One directory that changes between the runs |
| `decode_test.go` | What counts as a report: exactly one JSON document |
| `determinism_test.go` | Order of creation, place of the project, line ends |
| `export_test.go` | Writes the largest report for the [explorer](../frontend/README.md#commands) to the new file that `LEGACYSCOPE_EXPORT` names, and is skipped without it. With `LEGACYSCOPE_EXPORT_TARGET`, the report contains the impact of this target. The other tests check that files, directories and links that exist are never changed |

### Generators

`massDependency(programs)` and `settlement(programs, libraries...)` return a map from paths to contents. The same arguments always give the same map. `damaged` adds a file that is not text, and `withCRLF` changes the line ends. `write` creates the files in a given order; `shuffled` returns an order that depends only on a seed.

### Expected reports

Each project has a function that builds the **complete** expected report: all entities, dependencies, diagnostics and, for each target, all items with their paths. The tests compare the whole lists, not only their lengths.

The expectations follow from the structure of the project and from the [data model](data-model.md), [Impact Analysis](impact-analysis.md) and [Command Line](cli.md). They must never come from the analyzer: the tests do not call `resolver.Resolve`, `graph.Build`, `impact.Analyze` or `pipeline.Analyze` for them, and they write out identifiers instead of using the functions of `model`.

- **One document.** The output must contain exactly one JSON value without unknown fields. Only white space may follow it, so a line of text or a second report is an error. `TestDecode` checks this rule. The exact format is checked by the tests of the [report](json-report.md).
- **Evidence.** The expected lines are found by searching for the text of the statement in the generated source.
- **Numbers.** The expected dependencies are sorted as the data model says and then numbered.
- **Paths.** The expectation names the dependencies of each path by source, type and target. In addition, `checkPaths` follows each path from the target with nothing but the report.
- **Texts of diagnostics** are not part of the data model. Only the names and numbers in them are checked.

## Mass Dependency

N programs use the same copybook, program and table.

```mermaid
flowchart LR
    A[APP0000] -->|CALLS| P[POSTENTRY]
    B[APP0001] -->|CALLS| P
    C[APP0999] -->|CALLS| P

    A -->|INCLUDES| I[common.rpgleinc]
    B -->|INCLUDES| I
    C -->|INCLUDES| I

    A -->|READS| T[(ORDERS)]
    B -->|READS| T
    C -->|READS| T

    T -.->|has| M[AMOUNT]
    T -.->|has| D[ID]
```

Each program also reads the column `AMOUNT` and references the column `ID`.

| Number of | Formula | N = 1,000 |
|---|---|---|
| Files | N + 2 | 1,002 |
| Programs | N + 1 | 1,001 |
| Procedures | 0 | 0 |
| Variables | N | 1,000 |
| Tables, columns | 1, 2 | 1, 2 |
| `CALLS`, `INCLUDES`, `REFERENCES` | N each | 1,000 each |
| `READS` | 2N | 2,000 |
| All dependencies, all `EXACT` | 5N | 5,000 |
| Diagnostics | 0 | 0 |

| Target | Items | Distance |
|---|---|---|
| `column:ORDERS.AMOUNT`, `column:ORDERS.ID`, `table:ORDERS`, `program:POSTENTRY`, `file:common.rpgleinc` | N each | 1 |
| `program:APP0000` | 0 | |
| `column:ORDERS.UNKNOWN` | Error, exit code 1 | |

If the table is the target, each path contains the dependency on the column `AMOUNT`: it has the lowest number of the three.

## Settlement System

N programs call `SETTLE`, which calls `POSTENTRY`. Only a procedure of `POSTENTRY` uses the table. There are two variants: with the library `LIBA`, and with `LIBA` and `LIBB`, which both contain a program `POSTENTRY`.

```mermaid
flowchart TD
    A[N business programs] -->|CALLS| S[SETTLE]
    A -->|INCLUDES| C[common.rpgleinc]

    S -->|CALLS, AMBIGUOUS| PA[LIBA / POSTENTRY]
    S -->|CALLS, AMBIGUOUS| PB[LIBB / POSTENTRY]

    PA -->|CALLS| FA[loadAmount]
    PB -->|CALLS| FB[loadAmount]

    FA -->|READS| T[(ORDERS)]
    FB -->|READS| T
```

K is the number of libraries, and the columns with numbers are for N = 32.

| Number of | Formula | K = 1 | K = 2 |
|---|---|---|---|
| Files | N + 2 + K | 35 | 36 |
| Programs | N + 1 + K | 34 | 35 |
| Procedures, variables | K each | 1 | 2 |
| Tables, columns | 1, 2 | 1, 2 | 1, 2 |
| `CALLS`, `EXACT` | N + K, and one of `SETTLE` if K = 1 | 34 | 34 |
| `CALLS`, `AMBIGUOUS` | K if K > 1 | 0 | 2 |
| `INCLUDES` | N | 32 | 32 |
| `READS` | 2K | 2 | 4 |
| `REFERENCES` | K | 1 | 2 |
| All dependencies | 2N + 5K | 69 | 74 |
| Diagnostics | 1 `AMBIGUOUS_REFERENCE` if K > 1 | 0 | 1 |

With one library, the program is `program:POSTENTRY`. With two, both identifiers contain the path, and `program:POSTENTRY` does not exist.

Impact of `column:ORDERS.AMOUNT`:

| Distance | Items | K = 1 | K = 2 |
|---|---|---|---|
| 1 | The procedures `LOADAMOUNT` and the programs that own them | 2 | 4 |
| 2 | `SETTLE` | 1 | 1 |
| 3 | The business programs | 32 | 32 |
| All | | 35 | 37 |

Both programs `POSTENTRY` are affected. The path of `SETTLE` and of its callers leads through `LIBA`, because its dependencies have the lower numbers. The tests also use the other targets, among them each program `POSTENTRY` and each procedure.

### Damaged file

Both variants are also analyzed with the additional file `BAD.rpgle`, which contains a NUL byte. The exit code stays 0. There is one more file with the status `FAILED` and its hash, one more diagnostic `INVALID_ENCODING`, one warning on standard error, and `complete` is `false`. All programs, dependencies, items and paths stay as they were.

## Changes of a project

`TestChanges` analyzes one directory with N = 32 after each step. The complete comparison finds everything that is left from an earlier state.

| Step | Files | Dependencies | Items | Complete |
|---|---|---|---|---|
| 1. `LIBA` only | 35 | 69 | 35 | yes |
| 2. Add `LIBB` | 36 | 74 | 37 | yes |
| 3. Add `BAD.rpgle` | 37 | 74 | 37 | no |
| 4. Remove `BAD.rpgle` | 36 | 74 | 37 | yes |
| 5. Remove `LIBB` | 35 | 69 | 35 | yes |
| 6. Remove the call from `SETTLE` | 35 | 68 | 2 | yes |
| 7. Remove all files | 0 | 0 | The target is an error | |
| 8. Restore all files | 35 | 69 | 35 | yes |

The reports of the steps 1, 5 and 8 have the same bytes, and so have those of the steps 2 and 4. At the end, all reports and results of earlier steps are compared again: later runs must not change them.

## Determinism

The same files are created in reverse order, in random orders with a fixed seed, and in directories with other names, spaces and Unicode characters. The project is also analyzed as the current directory. All reports have the same bytes.

With CRLF instead of LF, the hash of every file is different and nothing else.

## Limitations

- The sources are valid, short and nearly the same in every program. They use few constructs, so they say nothing about the share of a real system that LegacyScope understands. The [samples](../samples/rpgle/README.md) and the tests of the [parser](rpgle-parser.md) check single constructs.
- No compiler has checked the sources. They follow the documented rules of the language.
- There is one table and at most two programs with the same name. A real library list, service programs and conditional compilation are missing.
- Between two entities, there is only one dependency of each type. The expected reports rely on that.
- Large projects are checked for correct results, not for speed; for that, see [Performance](testing.md#performance).

## New scenarios

1. Write a function that returns the `sources`, and compare at least one file of each kind in `TestGenerators`.
2. Build the expected report from the structure of the project. Work the control numbers out by hand and check them separately, so that a mistake in the expectation is found, too.
3. Use small sizes in the default suite, and add large ones in `binary_test.go`.
4. Damage the analyzer in a copy of the repository and make sure that the new test fails.
