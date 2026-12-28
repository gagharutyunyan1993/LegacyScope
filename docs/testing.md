# Testing

This document describes the checks of the analysis core, how to run them, and the rules for new ones. All commands run in `backend/` and need nothing but Go, apart from the [race detector](#race-detector). The [explorer](../frontend/README.md#commands) has its own tests.

[Continuous integration](continuous-integration.md) runs the default suite on Linux and Windows, also for 32 bits, and the tests of the explorer for every change. A second workflow runs the [race detector, large projects, fuzzing and the performance checks](continuous-integration.md#extended-checks) once a week. A third one checks a [release](continuous-integration.md#release-checks). The rest of this page is run by hand.

## Kinds of checks

| Kind | What it checks | Where | When it runs |
|---|---|---|---|
| Functional | Results, diagnostics, positions, owners, order, damaged sources, safety of files | `Test...` | Always |
| Memory | Allocated memory, its growth with the input, texts that are kept too long | `TestMemory...`, `TestAllocations...`, `TestTextsAreNotKept` | Always |
| Performance | Time, and its growth with the input | `TestPerformance...` in `performance_test.go` | Only with the build tag `performance` |
| Correctness | Precision, recall and impact of 182 scenarios with [independent expectations](correctness-audit.md) | `tests/correctness/` | Always |
| Demo | The [demo project](../demos/northstar-parts/README.md): all dependencies, and six impact results with every step of their paths, against documents written by hand | `tests/demo/` | Always |
| Integration | Complete reports of generated projects with up to 1,002 files, made by the compiled program | `tests/integration/` | Small projects always, large ones only with the build tag `integration` |
| Fuzz tool | The program that runs all fuzz targets, with real targets that fail, never end or skip themselves | `tools/fuzz/` | With a replaced `go` command always, with real targets only with the build tag `integration`, the list of the repository only with `repository` |
| Release | Archives of all platforms, equal results of two builds, damaged archives, the unpacked program | `tools/release/` | Failures of the tool and damaged archives always, real archives only with the build tag `integration` |
| Explorer | The web application, with [commands of its own](../frontend/README.md#commands) | `frontend/tests/` | Separately, with Node.js |
| Benchmarks | Exact figures for comparisons; they never fail | `Benchmark...` | Only with `-bench` |
| Fuzzing | Rules that hold for any input | `Fuzz...` | The seeds always, new inputs only with `-fuzz` |

The default suite has no limit for the time of LegacyScope, so its result does not depend on the speed of the computer or on other work. Packages can be tested in parallel, in any order.

## Default suite

```bash
go test -count=1 ./...
go test -count=1 -shuffle=on ./...     # another order of the tests
go test ./internal/cli -run TestRun    # some tests of one package
```

`-count=1` prevents Go from showing a kept result of an earlier run. With `-shuffle=on`, a package that fails also prints the seed of the order (`-test.shuffle`), and with `-v` every package does. To repeat the order, pass the seed: `-shuffle=1766870000000000000`.

Tests of symbolic links and permissions are skipped if the computer does not allow them, for example on Windows without special rights. Run the tests on Linux, too.

### Memory

Unlike the time, the size and number of allocations hardly change between two runs, whatever else the computer does. Therefore, these checks are part of the default suite. They use the package `internal/measure`, which only tests import:

- `Allocated` returns the bytes and the number of all objects that a function allocates. It is the smallest result of three runs, because work of the Go runtime in the background can only add something.
- `MemoryGrowth` compares an input with one that is larger by a factor. The memory may grow by twice the factor, because lists and maps grow in steps. Quadratic growth with a factor of 8 means 64 times the memory, and the limit is 16.

The counters belong to the whole process. `go test` starts a process for each package, so packages do not disturb each other, but a package with such a check must not use `t.Parallel`.

## Performance

```bash
go test -tags=performance -p 1 -count=1 -run '^TestPerformance' ./...
```

`-p 1` tests one package after the other. **Do not leave it out**, and do not run anything else that needs the processor at the same time. A run takes about one and a half minutes. Add `-v` to see all times.

| Test | Package | Finds |
|---|---|---|
| `TestPerformanceDamagedCode` | `lexer` | Repeated search in damaged code, for example for the end of a comment |
| `TestPerformanceLongNames` | `lexer` | Repeated reading of a name with many parts |
| `TestPerformanceDamagedCode` | `parser/rpgle` | Repeated search for the end of a damaged statement |
| `TestPerformanceDamagedBlocks` | `parser/rpgle` | Repeated search for the end of a damaged procedure |
| `TestPerformanceLongNames` | `parser/rpgle` | Repeated reading of a name with many parts |
| `TestPerformanceRepetitions` | `parser/sql` | Any part of an SQL statement that is repeated many times |
| `TestPerformanceIncludes`, `...Entities`, `...Calls`, `...Database`, `...Resolve` | `resolver` | Steps of the resolver that grow faster than the project |
| `TestPerformanceBuild` | `graph` | The same for the graph |
| `TestPerformanceOtherMembers` | `graph` | A search through all members where the answer is empty at once |
| `TestPerformanceSearch` | `impact` | A search that grows faster than the project |
| `TestPerformanceReport` | `report` | Writing that grows faster than the report |

### How the time is measured

- A first run of both inputs fills the caches. Its times are not part of the medians. There is one exception: if the large input takes more than five seconds in this run and more than twice the limit, the check fails at once, because a quadratic function would otherwise take several minutes.
- The small and the large input take turns, so that a change of the speed of the computer concerns both. The garbage collector runs before each measurement.
- A function that takes less than 5 ms is called several times, because the clock of Windows moves in steps of about half a millisecond.
- The median of three runs counts. If it is above the limit, there are up to nine runs, and the median of all must be above the limit. After three runs, the check also ends if even the shortest time is more than twice the limit.

### Limits

The time may grow by three times the factor. For a factor of 8 this is 24, while quadratic growth means 64. Times up to 100 ms are always accepted, because they depend too much on other work. A few tests also have a fixed limit, which is far above the normal time. `TestPerformanceReport` accepts a factor of 30 and one more millisecond instead.

The checks find a wrong order of growth. They do not find:

- code that becomes slower by a constant factor: compare benchmarks for this;
- quadratic growth with a factor of 2 or 4, which is not far enough from the limit. `TestPerformanceDamagedBlocks` measures 2,000 and 4,000 blocks as well, but only 8,000 blocks give a safe answer;
- quadratic growth that is still faster than 100 ms for the sizes that are measured.

### After a failure

Run the test again alone, with `-v`. If it fails only sometimes, look for other work on the computer. If it always fails, the code has become slower. **Never raise a limit only to make a test pass**: find the cause, for example with `-cpuprofile`.

## Integration

```bash
go test -tags=integration -count=1 ./tests/integration
go test -tags=integration -count=1 ./tools/release
```

The first command builds the program and analyzes generated projects with it, which takes about one minute. The default suite contains the same tests with small projects. The projects and their control numbers are described in [Integration Testing](integration-testing.md).

The second command builds the [release](release.md) twice, once with an empty cache, and checks the archives. This takes about one and a half minutes. `TestNativeArtifact` is skipped, because it needs a finished release and the name of the platform, see [Checking the archives](release.md#checking-the-archives). `TestNativeArtifactFails` runs it with wrong programs.

## Benchmarks

```bash
go test ./internal/parser/rpgle -run '^$' -bench BenchmarkDamagedBlocks -benchmem -count 6
```

Benchmarks need no build tag. Compare only results of the same computer, for example of the commits before and after a change.

## Fuzzing

```bash
go test ./internal/lexer -run '^$' -fuzz '^FuzzLexer$' -fuzztime 60s
```

Go runs one fuzz target at a time. To run all of them one after the other, use the tool that the [weekly workflow](continuous-integration.md#fuzzing) uses:

```bash
go run ./tools/fuzz -out ../build/fuzz            # 60 seconds for each target, almost an hour
go run ./tools/fuzz -time 5s -out ../build/fuzz   # a short try, about five minutes
```

`-out` must be a new or empty directory. With a short time, a target can fail with `the time was over before all seeds were tried`: Go first tries all inputs that it has kept from earlier runs on this computer. Then use more time. The tool also notices targets that were not really tested, for which `go test` reports a success. It finds new targets by itself. It reads the source files for this, so a target that Go leaves out, for example because of a build tag, is an error. `go test -tags=repository -count=1 -run Repository ./tools/fuzz` makes only this check, without any fuzzing.

Packages are given as `./internal/lexer` or `./internal/...`. See [Continuous integration](continuous-integration.md#fuzzing) for what the tool guarantees and what it cannot see.

When Go finds an error, it saves the input in `testdata/fuzz/`. Fix the error and add the case to an ordinary test. Many targets compare the result with a second, simpler implementation. After a change of the resolver or the graph, run `FuzzResolvedProject` in `internal/graph`: the graph must accept everything that the resolver returns.

## Race detector

```bash
go test -race -count=1 ./...
```

All tests run, and none has to be left out. The race detector needs cgo and a C compiler, and is not available for 32-bit systems. It makes the code many times slower, so never use it with the tag `performance`.

Without a C compiler for the computer itself, the tests can be built for another system and run there, each from the directory of its package:

```bash
CGO_ENABLED=1 GOOS=linux GOARCH=amd64 CC="zig cc -target x86_64-linux-gnu" go test -race -c -o lexer.test ./internal/lexer
```

## Coverage

```bash
go test -count=1 -cover ./...
```

Every package under `internal/` has 100%, also without the tag `performance`: that code runs only in performance checks is a mistake. `cmd/legacyscope` has 80%, because its tests start the program as a process, which is not counted. `tools/release` has 92% without the tag `integration`, because only the real tool runs its start. Full coverage does not prove that a test finds an error. For important rules, damage the code in a copy of the repository and make sure that a test fails.

## Tests of the program

`cmd/legacyscope/main_test.go` builds the program and runs it: arguments, streams, exit codes, closed pipes and panics. On a computer without Go, build the tests and the program elsewhere and name the program:

```bash
LEGACYSCOPE_BINARY=/path/to/legacyscope ./cmd.test
```

The race detector then checks only the tests, not the program that they start.

## 32-bit systems

```bash
GOARCH=386 go test -count=1 ./...
```

In PowerShell, set the variable first: `$env:GOARCH = '386'`. This works on 64-bit Windows and Linux. It finds numbers that do not fit into 32 bits and shows whether memory limits depend on the size of a pointer.

## Rules for new tests

1. Work the expected result out from the documents, not from the output of the program.
2. Never compare a time in the default suite. A test that waits for something can have a generous limit after which it gives up, but the speed must not decide about the result.
3. Put a check of the time into `performance_test.go` of the package, with `//go:build performance`, and call it `TestPerformance...`. Use `internal/measure` instead of an own measurement.
4. A performance check contains nothing that is not also checked without the tag. Add a test with a small input for the result of the same code.
5. If a defect needs too much memory, add a check of the memory: it is exact and always runs.
6. Use `tempdir.New(t)` instead of `t.TempDir()`. On Windows, a directory sometimes still counts as not empty for some milliseconds after its files were deleted. Probably another program, such as a virus scanner, holds one of them, but this is not proven. `t.TempDir` then reports an error at once. `tempdir.New` waits up to five seconds, so a file that the code really leaves open is still an error.
7. Bring the old defect back in a copy and make sure that the new check finds it.
