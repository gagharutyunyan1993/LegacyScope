# Testing

Run the commands on this page from `backend/`. They require Go, plus a C compiler for the [race detector](#race-detector). The [explorer](../frontend/README.md#commands) has its own test suite.

[Continuous integration](continuous-integration.md) runs the default suite on Linux and Windows, including 32-bit builds, and tests the explorer for every change. The weekly workflow runs [race detection, large projects, fuzzing and performance checks](continuous-integration.md#extended-checks). A separate workflow performs [release checks](continuous-integration.md#release-checks).

## Kinds of checks

| Kind | What it checks | Where | When it runs |
|---|---|---|---|
| Functional | Results, diagnostics, positions, ownership, ordering, malformed sources and file safety | `Test...` | Always |
| Memory | Allocations, memory growth and retained text | `TestMemory...`, `TestAllocations...`, `TestTextsAreNotKept` | Always |
| Performance | Runtime and how it grows with input size | `TestPerformance...` in `performance_test.go` | Only with the build tag `performance` |
| Correctness | Precision, recall and impact of 182 scenarios with [independent expectations](correctness-audit.md) | `tests/correctness/` | Always |
| Demo | All dependency and impact paths for six targets in the [demo project](../demos/northstar-parts/README.md), checked against hand-written expectations | `tests/demo/` | Always |
| Integration | Complete reports for generated projects with up to 1,002 files | `tests/integration/` | Small projects always, large ones only with the build tag `integration` |
| Fuzz tool | The fuzz runner, including targets that fail, hang or skip themselves | `tools/fuzz/` | With a mock `go` command always, with real targets under `integration`, and repository target discovery under `repository` |
| Release | Platform archives, reproducible builds, corrupted archives and extracted executables | `tools/release/` | Failures of the tool and damaged archives always, real archives only with the build tag `integration` |
| Explorer | The web application, with [commands of its own](../frontend/README.md#commands) | `frontend/tests/` | Separately, with Node.js |
| Benchmarks | Timing and allocation measurements for comparison | `Benchmark...` | Only with `-bench` |
| Fuzzing | Invariants across arbitrary inputs | `Fuzz...` | Seed inputs always, generated inputs with `-fuzz` |

The default suite has no analyzer performance thresholds. Packages can run in parallel and in any order.

## Default suite

```bash
go test -count=1 ./...
go test -count=1 -shuffle=on ./...     # another order of the tests
go test ./internal/cli -run TestRun    # some tests of one package
```

`-count=1` disables Go's test result cache. With `-shuffle=on`, a failing package prints the shuffle seed (`-test.shuffle`). Add `-v` to see the seed for every package. To reproduce the order, pass the recorded seed, for example `-shuffle=1766870000000000000`.

Go skips tests of symbolic links and permissions when the environment does not support them, such as on Windows without the required privileges. Run the tests on Linux as well.

### Memory

Allocation counts and bytes are much less sensitive to system load than runtime. The default suite measures them with the test helper package `internal/measure`.

- `Allocated` measures the number of allocations and allocated bytes of a function. It takes the minimum of three runs to reduce noise from background runtime activity.
- `MemoryGrowth` compares two input sizes. The allocation limit is twice the growth factor to allow for stepped slice and map capacity. For an eightfold increase in input size, the limit is 16 times the memory. Quadratic growth would use 64 times the memory. The shapes with pairs of copybooks use a factor of 16, because their defects grew with the power of 1.5 of the project: 16 times the size needed 64 times the memory, and the limit is 32.

Allocation counters are process-wide. Each package has its own test process, so packages can run independently. Packages with allocation checks must avoid `t.Parallel`.

## Performance

```bash
go test -tags=performance -p 1 -count=1 -run '^TestPerformance' ./...
```

Keep `-p 1` to run packages sequentially and avoid other CPU-intensive tasks during measurement. The suite takes about three minutes. Add `-v` to see the timings.

| Test | Package | Finds |
|---|---|---|
| `TestPerformanceDamagedCode` | `lexer` | Repeated search in damaged code, for example for the end of a comment |
| `TestPerformanceLongNames` | `lexer` | Repeated reading of a name with many parts |
| `TestPerformanceDamagedCode` | `parser/rpgle` | Repeated search for the end of a damaged statement |
| `TestPerformanceDamagedBlocks` | `parser/rpgle` | Repeated search for the end of a damaged procedure or data structure |
| `TestPerformanceLongNames` | `parser/rpgle` | Repeated reading of a name with many parts |
| `TestPerformanceRepetitions` | `parser/sql` | Any part of an SQL statement that is repeated many times |
| `TestPerformanceIncludes`, `...Entities`, `...Calls`, `...Database`, `...Resolve` | `resolver` | Steps of the resolver that grow faster than the project |
| `TestPerformanceConditionalFiles` | `resolver` | Many `dcl-f` in [conditional branches](symbol-resolver.md#files-in-conditional-branches), also in blocks inside of each other |
| `TestPerformanceConstantChains` | `resolver` | Every step of the resolver for long chains of copybooks with [constants that can be calls](symbol-resolver.md#constants-that-can-be-calls) |
| `TestPerformanceWorkloads` | `resolver` | Many files, procedures or statements that share names or tables but each add something of their own: 97 shapes in nine groups, for [damaged constants](symbol-resolver.md#performance), [calls](symbol-resolver.md#performance-of-calls) and [columns](symbol-resolver.md#performance-of-tables-and-columns). 51 of them are about copybooks with many names of which only a few are needed |
| `TestPerformanceFragments` | `resolver` | Copybooks with [parts of declarations](symbol-resolver.md#places-of-files): one with many subfields, shared ones, long chains, common tails, cycles, the same files in 1 to 30 data structures, trees with repeated files, and constants for enumerations |
| `TestPerformanceBuild` | `graph` | Excessive growth in graph construction |
| `TestPerformanceOtherMembers` | `graph` | Unnecessary scans of members when the result is empty |
| `TestPerformanceSearch` | `impact` | A search that grows faster than the project |
| `TestPerformanceReport` | `report` | Writing that grows faster than the report |

### How the time is measured

- A warm-up run primes the caches and is excluded from the medians. If the large input takes over five seconds during warm-up and exceeds twice the limit, the test fails immediately to avoid spending several minutes on a quadratic function.
- The test alternates small and large inputs so changes in system load affect both. It runs the garbage collector before each measurement.
- Functions that take less than 5 ms are called repeatedly to compensate for Windows clock granularity of around half a millisecond.
- The test measures three runs and uses their median. If it exceeds the limit, up to nine runs are measured before a failure. After three runs, the test fails early if even the shortest time exceeds twice the limit.

### Limits

The runtime limit is three times the input growth factor. An eightfold input increase allows 24 times the runtime. Quadratic growth would take 64 times as long. Times up to 100 ms are accepted to reduce failures from system load. A few tests have a fixed limit well above their normal runtime. `TestPerformanceReport` uses a factor of 30 and an additional millisecond.

The tests catch excessive growth in runtime. Their limits leave these cases undetected:

- constant-factor slowdowns, which benchmarks can identify
- quadratic growth at input size ratios of two or four, which are too close to the threshold. `TestPerformanceDamagedBlocks` also measures 2,000 and 4,000 blocks. Only 8,000 and 16,000 blocks give a reliable result
- quadratic growth that is still faster than 100 ms for the sizes that are measured.

### After a failure

Rerun the failing test on its own with `-v`. Check for competing processes if failures are intermittent. Investigate persistent failures, for example with `-cpuprofile`, before considering any change to the limit.

## Integration

```bash
go test -tags=integration -count=1 ./tests/integration
go test -tags=integration -count=1 ./tools/release
```

The first command builds the CLI and runs it against generated projects in about one minute. The default suite runs the same tests with smaller projects. See [Integration Testing](integration-testing.md) for the project layouts and expected results.

The second command builds the [release](release.md) twice, including once with an empty cache, and verifies the archives in about 90 seconds. `TestNativeArtifact` requires a completed release and platform name. See [Checking the archives](release.md#checking-the-archives). `TestNativeArtifactFails` exercises it with invalid programs.

## Benchmarks

```bash
go test ./internal/parser/rpgle -run '^$' -bench BenchmarkDamagedBlocks -benchmem -count 6
```

Benchmarks require no build tag. Compare results on the same machine, for example before and after a commit.

## Fuzzing

```bash
go test ./internal/lexer -run '^$' -fuzz '^FuzzLexer$' -fuzztime 60s
```

The [weekly workflow](continuous-integration.md#fuzzing) divides the targets between four machines. The following command runs all targets sequentially. To run one quarter locally, add `-shards 4 -shard 0` and replace 0 with the desired index (0–3).

```bash
go run ./tools/fuzz -out ../build/fuzz            # 60 seconds for each target, almost an hour
go run ./tools/fuzz -time 5s -out ../build/fuzz   # a short try, about five minutes
```

`-out` must be a new or empty directory. Increase the time budget if a target reports `the time was over before all seeds were tried`, since Go first runs inputs saved from previous runs. The runner discovers fuzz targets from source files and flags targets that `go test` reports as successful without actually testing them, including ones excluded by build tags. Run `go test -tags=repository -count=1 -run Repository ./tools/fuzz` to check repository target discovery without fuzzing.

Packages are given as `./internal/lexer` or `./internal/...`. See [Continuous integration](continuous-integration.md#fuzzing) for what the tool guarantees and what it cannot see.

When Go finds a failing input, it saves it in `testdata/fuzz/`. Fix the error and add a regression test. Many fuzz targets compare the result with a simpler reference implementation. After changing the resolver or graph, run `FuzzResolvedProject` in `internal/graph` to verify that the graph accepts everything returned by the resolver. `FuzzIncludeContexts` in `internal/pipeline` compares a copybook inside a data structure with the same text written directly into the structure. `FuzzInlineAndIncluded` writes whole programs twice, in one file and with parts of them in copybooks, and compares dependencies, diagnostics, variables and impact. `TestInlineAndIncluded` does this for 2,000 random programs in every run. In `internal/resolver`, `TestLookupOfRandomProjects`, `TestDatabaseOfRandomProjects` and `TestSharedConstantsOfRandomProjects` compare the resolver with simple versions without shared tables, for 10,000 random projects each.

Three more targets write a program and know, without the analyzer, what must be found in it: `FuzzDamagedStructures` (nested data structures, prototypes, interfaces and enumerations with open parentheses) and `FuzzConstants` (names and values of `dcl-c` in the same or in different lines) in `internal/parser/rpgle`, and `FuzzNativeFiles` (repeated and damaged `dcl-f` of all devices, in procedures, copybooks and conditional branches, next to SQL) in `internal/resolver`.

`FuzzAmbiguousConstants` in `internal/resolver` adds a damaged `dcl-c` with a line that can be a constant or a call to a program with copybooks. No dependency may appear or disappear. `FuzzSharedConstants` compares what a name means in every file and procedure with a version that copies all included texts into one list. `FuzzNewConsumer` in `internal/pipeline` adds a program that includes the same copybooks and has a prototype with the name of the constant. Nothing may change for the other programs: neither entities, dependencies and their evidence nor the impact.

The last two and `FuzzNativeFiles` also run with thousands of random programs in the default suite. For files in conditional branches, the simple version tries all ways in which one branch of each block can count.

## Race detector

```bash
go test -race -count=1 ./...
```

The entire default suite can run with race detection enabled. The race detector requires cgo and a C compiler and is unavailable on 32-bit systems. Its overhead makes it unsuitable for performance checks.

A cross-compiler can build race-enabled tests for another system. Run each resulting test executable from its package directory.

```bash
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 CC="zig cc -target x86_64-linux-gnu" go test -race -c -o lexer.test ./internal/lexer
```

## Coverage

```bash
go test -count=1 -cover ./...
```

Every package under `internal/` has 100% coverage in the default suite. `cmd/legacyscope` has 80% because coverage excludes the program started in a separate process. `tools/release` has 93% and `tools/fuzz` 88% without the `integration` tag, because their entry points run in the real tools. For important invariants, introduce an intentional defect in a copy of the repository and verify that a test detects it.

## Tests of the program

`cmd/legacyscope/main_test.go` builds and runs the CLI to verify arguments, streams, exit codes, closed pipes and panics. On a machine without Go, build the tests and CLI elsewhere and set the binary path.

```bash
LEGACYSCOPE_BINARY=/path/to/legacyscope ./cmd.test
```

The race detector checks the test process only in this configuration.

## 32-bit systems

```bash
GOARCH=386 go test -count=1 ./...
```

In PowerShell, set `$env:GOARCH = '386'` first. The tests run on 64-bit Windows and Linux and can catch integer overflows as well as memory limits that depend on pointer size.

## Rules for new tests

1. Derive the expected result independently from the documented contract.
2. Keep timing assertions out of the default suite. Use generous timeouts for tests that must wait for an event.
3. Put timing checks in the package's `performance_test.go` with `//go:build performance` and name them `TestPerformance...`. Use `internal/measure` for measurements.
4. Cover the same behavior with a small-input test in the default suite.
5. Add an allocation check for memory regressions so it runs in the default suite.
6. Use `tempdir.New(t)` for temporary directories. On Windows, another process may briefly prevent the removal of a directory. `tempdir.New` retries for up to five seconds before reporting an error, allowing time for transient locks to clear while still detecting open files.
7. Reintroduce the defect in a copy of the repository and verify that the new test catches it.
