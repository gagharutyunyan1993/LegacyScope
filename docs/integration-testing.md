# Integration Testing

The integration suite in `backend/tests/integration/` complements the hand-written [reference samples](../samples/rpgle/README.md). It covers projects with up to a thousand business programs, nested calls, duplicate program names across libraries, damaged files and changes between runs. See [Testing](testing.md) for the other test suites.

All projects are generated in temporary directories. Neither the sources nor the reports are stored in Git.

## Commands

Run these commands from `backend/`.

```bash
go test ./tests/integration                             # small projects
go test -tags=integration -count=1 ./tests/integration  # the compiled program and large projects, about one minute
```

| | Default suite | With the tag `integration` |
|---|---|---|
| What runs | The CLI in the test process, visible to the race detector | The compiled CLI in a separate process |
| Programs in "Mass Dependency" | 1, 10 | 1, 10, 100, 1,000 |
| Programs in "Settlement System" | 1, 32 | 1, 32, 1,000 |
| Tests | All | The same |

On a machine without Go, use tests built elsewhere with `go test -c -tags=integration` and set the compiled CLI's path in `LEGACYSCOPE_BINARY`. There are no performance thresholds in these tests.

## Structure

| File | Contents |
|---|---|
| `generator_test.go` | Source generators and file creation helpers |
| `helpers_test.go` | Expected reports, CLI invocation and comparisons |
| `binary_test.go` | Program and sizes for the tag `integration` |
| `large_project_test.go` | "Mass Dependency" |
| `enterprise_test.go` | "Settlement System", also with a damaged file |
| `changes_test.go` | Analysis of a directory that changes between runs |
| `decode_test.go` | Validation of exactly one JSON document |
| `determinism_test.go` | File creation order, project location and line endings |
| `export_test.go` | Exports the largest report for the [explorer](../frontend/README.md#commands) to the new file specified by `LEGACYSCOPE_EXPORT`. Skipped when the variable is unset. `LEGACYSCOPE_EXPORT_TARGET` adds impact for that target. Other tests verify that existing files, directories and links remain untouched |

### Generators

`massDependency(programs)` and `settlement(programs, libraries...)` produce deterministic maps of file paths to contents. `damaged` adds a non-text file and `withCRLF` changes the line endings. `write` creates the files in a specified order. `shuffled` generates an order from a seed.

### Expected reports

Each project generates its complete expected report, including all entities, dependencies, diagnostics, impact items and paths. The tests compare the full lists.

The expectations derive independently from the project structure and the documented contracts in [Data model](data-model.md), [Impact Analysis](impact-analysis.md) and [Command Line](cli.md). Their generators construct identifiers explicitly without the functions of `model` and never call `resolver.Resolve`, `graph.Build`, `impact.Analyze` or `pipeline.Analyze`.

- **One document.** `TestDecode` requires exactly one JSON value without unknown fields, followed only by whitespace. The [report](json-report.md) tests verify its exact format.
- **Evidence.** The tests locate the expected line ranges by searching for each statement in the generated source.
- **Numbers.** The expected dependencies are sorted and numbered according to the data model.
- **Paths.** The expected paths identify dependencies by source, type and target. `checkPaths` also follows each reported path from the target using the report alone.
- **Diagnostic messages.** The data model leaves the message text unspecified. The tests compare the names and numbers in the messages.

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

When the table itself is the target, each path contains the dependency on `AMOUNT`, since it has the lowest of the three dependency numbers.

## Settlement System

N programs call `SETTLE`, which calls `POSTENTRY`. The only access to the table comes from a procedure in `POSTENTRY`. One variant uses `LIBA`, and the other uses `LIBA` and `LIBB`, each containing a program named `POSTENTRY`.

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

K is the number of libraries. The example values use N = 32.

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

With one library, the program's identifier is `program:POSTENTRY`. With two libraries, both identifiers include their paths, and the unqualified identifier is absent.

Impact of `column:ORDERS.AMOUNT`:

| Distance | Items | K = 1 | K = 2 |
|---|---|---|---|
| 1 | The procedures `LOADAMOUNT` and the programs that own them | 2 | 4 |
| 2 | `SETTLE` | 1 | 1 |
| 3 | The business programs | 32 | 32 |
| All | | 35 | 37 |

Both copies of `POSTENTRY` are affected. The path for `SETTLE` and its callers goes through `LIBA` because its dependencies have lower numbers. The tests also check each `POSTENTRY` program and procedure as an impact target.

### Damaged file

Each variant is analyzed again with `BAD.rpgle`, containing a NUL byte. The exit code remains 0. The report gains one file with status `FAILED` and its hash, one `INVALID_ENCODING` diagnostic and one warning on standard error. `complete` becomes `false`. Programs, dependencies, impact items and paths remain identical.

## Changes of a project

`TestChanges` analyzes the same directory with N = 32 after each step. Comparing the full report catches data left over from an earlier state.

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

Reports from steps 1, 5 and 8 must match byte for byte, as must reports from steps 2 and 4. The final check compares all earlier reports and results to detect any mutation by later runs.

## Determinism

The tests create the same files in reverse order, in seeded random orders and in directories whose names vary, including spaces and Unicode characters. They also analyze the project from within its root. The resulting reports must be byte-identical.

Changing LF to CRLF changes only the file hashes in the report.

## Limitations

- The sources are short and nearly identical across programs. Their limited syntax covers scalability and dependencies, while the [samples](../samples/rpgle/README.md) and [parser tests](rpgle-parser.md) cover individual constructs.
- The sources follow the language specification and have not been compiled on IBM i.
- The projects use one table and at most two programs with the same name. They omit real library lists, service programs and conditional compilation.
- The expected reports rely on there being at most one dependency of each type between any two entities.
- The large-project tests check results. Timing checks run separately under [Performance](testing.md#performance).

## New scenarios

1. Write a function that returns the `sources`, and verify at least one file of each kind in `TestGenerators`.
2. Derive the expected report from the project structure. Calculate and check the expected counts independently to catch mistakes in the generator.
3. Use small sizes in the default suite, and add large ones in `binary_test.go`.
4. Introduce an intentional analyzer defect in a copy of the repository and verify that the new test catches it.
