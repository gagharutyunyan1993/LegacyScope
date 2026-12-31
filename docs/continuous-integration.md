# Continuous Integration

Three GitHub Actions workflows check LegacyScope with read-only access to the repository. They need no repository secrets and never create tags or publish releases.

- [`ci.yml`](../.github/workflows/ci.yml) checks each change to `main`.
- [`extended.yml`](../.github/workflows/extended.yml) runs the longer [extended checks](#extended-checks) weekly.
- [`release.yml`](../.github/workflows/release.yml) runs both workflows, builds the [release archives](release.md) and [verifies them](#release-checks).

## When it runs

- On every push to `main`.
- On pull requests targeting `main`. A new commit cancels the previous run for that pull request.
- Manually, via "Run workflow" in GitHub Actions.
- As part of [`release.yml`](#release-checks).

## Jobs

The five jobs run independently. A failure in one job leaves the others running.

| Job | System | What it checks | Limit |
|---|---|---|---:|
| Backend Linux | Ubuntu 24.04, amd64 | `go vet`, format, the [default suite](testing.md#default-suite) in a random order | 20 min |
| Backend Windows | Windows Server 2025, amd64 | The same | 30 min |
| Backend 32-bit | Ubuntu 24.04, amd64 | The default suite as a program for 386 | 20 min |
| Explorer | Ubuntu 24.04, x64 | Types, build with all [license checks](../frontend/README.md#licenses-of-the-libraries), unit tests, the 27 stored reports | 20 min |
| Browser | Ubuntu 24.04, x64 | All browser tests with Chromium and the built page | 30 min |

Each job checks the versions of the tools it uses before running tests.

Keep `shell: bash` and `working-directory` together in job-level `defaults.run`. The [first hosted Windows run](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52473852530/job/162331712269) used PowerShell for a Bash version check because the job set only the directory. Go 1.27.5 was installed correctly, but the check failed.

| Tool | Version | Where it is set |
|---|---|---|
| Go | 1.27.5 | `GO_VERSION` in the workflow. `GOTOOLCHAIN=local` keeps Go from loading another version |
| Node.js | 22.22.1 | `NODE_VERSION` in the workflow |
| Playwright, which brings its own Chromium | 1.66.1 | `frontend/package-lock.json` |

The explorer has 786 unit tests and 153 browser tests.

The Explorer job also checks two conditions.

- **No skipped unit tests.** The runner has Go and Bash for the 15 CLI tests and supports the symlinks required by another test. Any skip fails the job. This check covers only tests Vitest discovers, so a missing test file can go unnoticed.
- **Clean working tree.** The commands must leave the repository unchanged.

The workflows do not restore build caches from previous runs.

## The same on your computer

Run each block from the repository root. On Windows, use Git Bash.

```bash
cd backend
go vet ./...
gofmt -l .                              # must print nothing
go test -count=1 -shuffle=on ./...
GOARCH=386 go test -count=1 ./...
```

```bash
cd frontend
npm ci
npm run typecheck
npm run build
npm test
npm run check:reports                   # needs Go
git status --porcelain                  # must print nothing that you have not changed
```

```bash
cd frontend
npx playwright install --with-deps chromium   # on Linux it installs packages of the system
npm run test:browser
```

## After a failure

| Step | What to do |
|---|---|
| Check the version of Go, of Node.js | The action installed another version than the workflow names. Compare both numbers in the output |
| Vet | The output names the file and the line |
| Check the format | Run `gofmt -w` for the files in the output |
| Test, in a backend job | The output of a package that fails contains the seed, for example `-test.shuffle 1766870000000000000`. Repeat the order with `go test -count=1 -shuffle=1766870000000000000 ./internal/cli` |
| Test, in Backend Windows: `exception dispatched below goroutine stack bottom` | This is a [defect of Go](#on-github), not of the project. Compare the message and the packages before you run the failed job again |
| Test, only in Backend 32-bit | Look for a number that does not fit into 32 bits, see [Testing](testing.md#32-bit-systems) |
| Build | Errors about a notice or a text: see [Licenses of the libraries](../frontend/README.md#licenses-of-the-libraries) |
| Check that no test was skipped | The step before names the skipped test. If it needs something that the runner does not have, install it in the workflow |
| Check the stored reports | The analyzer, its version or a sample was changed. Create the reports again and look at the difference, see [Explorer](../frontend/README.md#commands) |
| Check that no file was changed | The output contains the difference. Commit it, or correct the command that writes the file |
| Test, in Browser | Load `playwright-traces-browser` from the page of the run and open a file with `npx playwright show-trace trace.zip`. It contains pictures, the page and the network at every step |

GitHub retains traces from failed runs for seven days. They contain only the explorer page and the reports bundled with this repository.

**Never repeat a test until it passes.** No job does it by itself. A test that fails sometimes has a defect, or has found one: look for the reason. To make a race visible, repeat the test many times (`npx playwright test --project=explorer -g "name" --repeat-each=20`), or make the step slower that it does not wait for.

## Extended checks

`extended.yml` looks for rare errors: races, inputs that nobody thought of, large projects, and code that becomes slow. It is not needed for a merge. A failure creates work, but blocks nothing.

### When it runs

- every Sunday at 02:17 UTC;
- by hand, with "Run workflow". `checks` chooses the group: `all`, `race`, `integration`, `fuzz` or `performance`;
- as a part of [`release.yml`](#release-checks), always with `all`.

GitHub starts scheduled workflows only for the default branch, sometimes later than planned, and stops them in a public repository without activity for 60 days. "Enable workflow" on the page of the workflow starts them again.

### Extended jobs

The six checks run independently. Fuzzing uses a matrix of four jobs.

| Job | Group | System | What it runs | Limit | Local time |
|---|---|---|---|---:|---:|
| Race detector | `race` | Ubuntu 24.04 | The default suite of all packages with `-race`, in a random order | 40 min | 6 min |
| Backend integration Linux | `integration` | Ubuntu 24.04 | [Large generated projects](integration-testing.md) with the compiled program | 20 min | 10 s |
| Backend integration Windows | `integration` | Windows Server 2025 | The same | 30 min | 1 min |
| Explorer integration | `integration` | Ubuntu 24.04 | The page with reports of 1,002 files, and all stored reports for another version | 30 min | 1 min |
| Fuzzing | `fuzz` | Ubuntu 24.04 | Four shards, 60 seconds per target | 110 min per shard | 57 min sequentially, [16 min on GitHub](#on-github) |
| Performance | `performance` | Ubuntu 24.04 | 19 checks of Go, then 18 of the explorer, one after the other | 60 min | 4 min |

These jobs use the same [tool versions](#jobs) as `ci.yml` and restore no caches.

### Extended checks on your computer

```bash
cd backend
CGO_ENABLED=1 go test -race -count=1 -shuffle=on ./...        # needs a C compiler
go test -tags=integration -count=1 ./tests/integration
go test -tags=integration -count=1 ./tools/fuzz               # checks the tool itself
go run ./tools/fuzz -out ../build/fuzz                        # all targets, almost an hour
go run ./tools/fuzz -time 5s -out ../build/fuzz ./internal/lexer   # one package, for a short time
go test -tags=performance -p 1 -count=1 -v -run '^TestPerformance' ./...
```

```bash
cd frontend
npm run test:large                      # needs Go
npm run test:versions                   # needs Go
npm run test:performance
```

### Fuzzing

`backend/tools/fuzz` finds all fuzz targets itself, so a new target needs no change of the workflow. There are 56 at the moment. Each of the four jobs discovers the full list, sorts by package and target name, and takes every fourth target starting at its zero-based shard index. With 56 targets each job runs 14. The `-parallel 4` flag controls workers within a single target. The matrix keeps running after a failure.

To reproduce the first shard locally from `backend/`, run `go run ./tools/fuzz -shard 0 -shards 4 -time 60s -parallel 4 -out ../build/fuzz-0`. The other indexes are 1, 2 and 3. Use a separate output directory for each. Without these flags, the tool runs the complete list sequentially. The numbers that keep [names like `FuzzID` and `FuzzId`](#results-of-a-run) apart come from the full list, so `logs/` and `failures/` of all shards can be put into one directory. Only `summary.txt` has the same name in each.

Each shard reports the full discovery count and its own results. A successful first shard currently prints

```text
Discovery:  complete
Discovered: 56
Shard:      0 of 4 (zero-based)
Selected:   14
Executed:   14
Passed:     14
Failed:     0
Skipped:    0
```

All shards must pass. Each requires complete discovery, at least one assigned target and a pass for every assigned target.

**Discovery.** The tool checks three conditions for each fuzz target.

1. The Go parser finds a test function with a valid fuzz target name and signature.
2. `go list` includes its file in the build. A build tag, for example, can exclude it.
3. `go test -list` can compile and start the package's tests.

A function that meets only the first condition counts as missing. The tool reads target names from source code because the text printed by `go test -list` can also include output from `init` and `TestMain`.

If discovery misses a target or a package fails to compile, the tool still runs every available target in its shard. It then fails with `Discovery:  INCOMPLETE` and lists the reasons in the summary. An empty target list also fails the job.

The preliminary `Test the tool` step uses small, self-contained projects. Its only dependency on other project packages is `internal/tempdir`, so a build failure there can still stop fuzzing.

**Execution.** `go test -fuzz` can exit successfully without exercising the target. The tool checks the output and fails the job in the following cases.

- The target skips itself or runs only its seed corpus.
- An input hangs until Go ends the run with `PASS`. On Linux and macOS the tool detects a two-second overrun. Windows stops the input earlier, so this check cannot detect it there.
- The run reaches the 85-minute limit (`-limit`) or is cancelled. Remaining targets count as skipped.

**Limits.** Go counts attempted inputs. A target that immediately returns or calls `t.Skip()` for every input can still appear to pass. Review the target or introduce a deliberate defect to check whether it catches errors.

The tool sets `-fuzzminimizetime 100x` to limit the effort spent shrinking each interesting input. The default can take up to a minute per input. In one six-second run, `FuzzResolve` tried only 9 inputs with the default and about 24,000 with the limit. The trade-off is that saved failures can be larger.

### Results of a run

GitHub keeps these artifacts on the run page for seven days. They contain no other repository files.

| Name | When | Content |
|---|---|---|
| `fuzz-results-0` through `fuzz-results-3` | Once per shard | `summary.txt`, the output of Go for every target, for example `logs/internal/lexer@FuzzLexer.log`, and a directory for every failure, for example `failures/internal/lexer@FuzzLexer/`. Go does not allow `@` in the path of a package, so the results of two targets never get into the same place |
| `performance` | Always | The measurements (`go.txt`, `explorer.txt`, `explorer.json`), and the computer and versions they belong to (`system.txt`) |
| `playwright-traces-large` | After a failure in Explorer integration | As in the job [Browser](#after-a-failure) |

### An input that fails

1. Download the failed shard’s `fuzz-results-<index>` and open `failures/<package>@<target>/failure.txt`. It names the package, the target, the reason and the commands.
2. If there is a directory `input`, copy its content over `backend/`. It contains `testdata/fuzz/<target>/<name>`, where Go looks for it. Run the last command in `failure.txt`: it tries only this input.
3. Correct the error. Add the case to an ordinary test with a name that explains it.
4. Commit the input only if it says more than this test. All files in `testdata/fuzz/` are tried by every `go test`.

**An input that did not end** is not saved by Go. To get it, run the target on Linux with one process for the inputs:

```bash
go test ./internal/lexer -run '^$' -fuzz '^FuzzLexer$' -fuzztime 10m -parallel 1 &
run=$!
```

As soon as the number behind `execs` stops growing, end this process in the same terminal. The command starts the test program, and the test program starts the process for the inputs, so its number is found from `$run`:

```bash
kill -QUIT "$(pgrep -P "$(pgrep -P "$run")")"
```

Use the PID from this run. Killing processes by name could interrupt unrelated tests.

Go then reports `fuzzing process hung or terminated unexpectedly` and saves the input as usual.

### An unstable measurement

A performance check fails if the time grows much faster than the input. [Testing](testing.md#how-the-time-is-measured) describes how it is measured. The computers of GitHub are shared, so their speed can change during a run.

1. Compare the times in `go.txt` or `explorer.txt` with those of an earlier run, and `system.txt` with its computer.
2. Run the check alone on a quiet computer, with the commit of the run and with an older one.
3. If it fails there too, the code has become slower. Find the cause.
4. If it fails only at GitHub, write down the times of several weeks before you change anything. If they are never even enough, the check needs another computer.

**Never raise a limit and never repeat the check until it passes.** The workflow does neither.

## Release checks

`release.yml` answers one question: can exactly these files be published? A person publishes them, see [Release](release.md#publishing).

### Two modes

| | Rehearsal | Release candidate |
|---|---|---|
| Start by hand, with `mode` | Yes, the default | Yes |
| Start by a tag that begins with `v` | No | Yes |
| Version | `X.Y.Z` or `X.Y.Z-dev` | Only `X.Y.Z` |
| Tag | Not checked | Must be `v` and the version, if the run belongs to a tag |
| Section of the version in the changelog | Not checked | Exactly one, with a date and a description: `## [0.2.0] - 2027-01-15`. Headings in [examples and comments](#examples-in-the-changelog) do not count, and a comment, an empty line or another heading is no description |
| All checks and builds | Yes | Yes |
| Name of the result | `legacyscope-rehearsal-<version>` | `legacyscope-release-<version>` |
| May be published | **No** | Yes |

GitHub starts no workflow if more than three tags are pushed at once.

#### Examples in the changelog

The changelog check ignores headings inside the following Markdown constructs.

- Fenced code blocks using ` ``` ` or `~~~`, including fences directly after a list marker (`-`, `+`, `*`, `1.`, `1)`). A fence within a list item ends at its closing fence or the item boundary.
- HTML comments (`<!-- -->`) and code indented by four spaces.

The check handles a subset of Markdown. Close every fence explicitly. If a second block in a list item has a missing or misplaced closing fence, the check can accept an example heading or miss a real section.

### Release jobs

| Job | Needs | What it does | Limit |
|---|---|---|---:|
| Version | | The checks of the table above, and the stored reports of the explorer | 10 min |
| CI | Version | All five jobs of `ci.yml` | |
| Extended CI | Version | All six checks of `extended.yml`, including the four fuzz shards | |
| Build Linux | Version | Tests reproducibility with separate caches, then builds and checks the upload with `TestArtifacts` | 30 min |
| Build Windows | Version | Tests the tool, builds and checks the upload with `TestArtifacts`. Skips the extra pair of builds | 45 min |
| Compare the builds | Both builds | Exactly seven files in each, the right checksums, the same bytes | 10 min |
| Start on ... | Build Linux, Compare | Six computers. Each starts the program for its platform from the files of Build Linux | 20 min |
| Keep the release | All others | Checks all results together, keeps the files, writes the summary | 10 min |

Only a successful run of all required jobs produces a final release bundle. Jobs in `release.yml` have no custom conditions.

- **One commit.** Each job checks out the run's commit. Checkout fails if the tag has moved. Jobs defined in `release.yml` also compare the checkout with `GITHUB_SHA`. GitHub loads `ci.yml` and `extended.yml` from the same commit. Their jobs omit this extra comparison.
- **Two builds.** GitHub assigns an artifact ID to each build. The `builds` command checks that the two IDs are numeric and distinct before download. `compare` rejects paths to the same directory. `TestFilesOfWorkflow` checks that both hosts run `TestArtifacts` on the files they upload, ID validation precedes both downloads, the expected files reach each step, and the final job requires every check. Either download can run first. Compression level and retention period do not affect this test.
- **Platform checks.** `download-artifact` collects `proof-*` files from the current run. Each proof must match the SHA-256 of its archive.
- **Separate runs.** Each new run gets a distinct `run_id`. Runs never cancel one another. A rerun keeps the same `run_id` and increments `run_attempt`, so earlier artifacts can remain available. This has [yet to be tried on GitHub](#what-was-checked-and-what-was-not).
- **All jobs required.** GitHub can mark a workflow successful even if a job was skipped. The release tool therefore checks the results of both workflows. Each of the eleven expected jobs must appear exactly once with `success`. Unknown jobs fail the check. When adding a job, update `results` in the workflow and the list in `backend/tools/release/verify.go`. `TestJobsOfWorkflows` checks that the lists agree and that no job or step in the two workflows has `continue-on-error`. `TestShardsOfWorkflow` checks that the fuzz shards cover all targets together. It compares the commands and settings of the fuzz job, so a package, a repeated flag or a condition is an error, while the order of the flags, line breaks and comments do not matter. Write each flag as `-name value`. The test does not run the shell and does not look at steps without `tools/fuzz` or an artifact.

### Starting the programs

| Platform | Computer |
|---|---|
| linux/amd64 | `ubuntu-24.04` |
| linux/arm64 | `ubuntu-24.04-arm` |
| windows/amd64 | `windows-2025` |
| windows/arm64 | `windows-11-arm` |
| darwin/amd64 | `macos-26-intel` |
| darwin/arm64 | `macos-26` |

All of them are [standard computers of GitHub](https://docs.github.com/en/actions/reference/runners/github-hosted-runners): free for public repositories. In a private repository, all jobs use the included minutes and cost money after that; macOS costs about ten times as much as Linux.

`TestArtifacts` can pass when no archive matches the host. `TestNativeArtifact` requires a specific platform, [unpacks and runs the binary](release.md#checking-the-archives) without rebuilding it, then records the platform and archive SHA-256 only after success. The final job checks that hash against the archive it keeps.

The summary marks a platform `Started` only with matching evidence. Otherwise it shows `Inspected only`. All three amd64 platforms must run for the bundle to qualify. If GitHub discontinues an arm64 runner, remove its entry from the matrix before rebuilding.

### Results of a release run

The page of the run shows a summary: version, tag, commit, version of Go, the comparison of the builds, the jobs, the platforms and the checksums.

| Name | Content | Kept |
|---|---|---:|
| `legacyscope-release-<version>`, `legacyscope-rehearsal-<version>` | The six archives and `checksums.txt` | 30 days |
| `build-Linux`, `build-Windows` | The files of each build, also if they are different | 7 days |
| `proof-<platform>` | Which archive was started | 7 days |

The other names belong to [`extended.yml`](#results-of-a-run) and [`ci.yml`](#after-a-failure).

### After a failure of a release run

| Step | What to do |
|---|---|
| Check the version, the tag and the changelog | The message names all problems. See [Preparing a version](release.md#preparing-a-version). The workflow never changes a version, a document or a report |
| Check the stored reports of the explorer | They were forgotten, see [Reports of the explorer](release.md#reports-of-the-explorer) |
| Check that there are two builds | A mistake in the workflow: both numbers are the same, or one is missing |
| Compare | Load `build-Linux` and `build-Windows` and compare their content. Do not publish either of them: find the reason |
| Start the program | A real error on this platform, or a difference of the system. The output names the command |
| Check all results | The message names the job, the platform or the file |

Correct the cause with a new commit and start again. "Re-run failed jobs" is right only if GitHub itself had a problem. It uses the same commit and the files of the jobs that have passed, which are kept for seven days.

### Release checks on your computer

In `backend/`, after `go run ./tools/release`:

```bash
go run ./tools/release check -mode Rehearsal
# Only after preparing the stable version and its changelog entry
go run ./tools/release check -mode "Release candidate" -tag v0.2.0
go run ./tools/release compare ../dist /path/to/another/dist      # two builds, not one directory twice
LEGACYSCOPE_NATIVE=linux/amd64 LEGACYSCOPE_DIST=/absolute/path/to/dist \
  go test -tags=integration -count=1 -v -run '^TestNativeArtifact$' ./tools/release
```

These commands change nothing.

## Actions of others

Each action is pinned to a full commit SHA. The comment beside it records the release tag, which can move.

| Action | Version | Commit |
|---|---|---|
| [`actions/checkout`](https://github.com/actions/checkout/releases/tag/v7.0.1) | v7.0.1 | `3d3c42e5aac5ba805825da76410c181273ba90b1` |
| [`actions/setup-go`](https://github.com/actions/setup-go/releases/tag/v7.1.0) | v7.1.0 | `d8cbb8045d7f43706b9177cceb36c1f91a6644d5` |
| [`actions/setup-node`](https://github.com/actions/setup-node/releases/tag/v7.2.0) | v7.2.0 | `8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce` |
| [`actions/upload-artifact`](https://github.com/actions/upload-artifact/releases/tag/v7.0.2) | v7.0.2 | `cf430e030ddbb5b0abf93d22962f4752f3646cd9` |
| [`actions/download-artifact`](https://github.com/actions/download-artifact/releases/tag/v8.0.2) | v8.0.2 | `9000827ccba6bdab643e8b6fd33ac0654aef8333` |

For each action we checked that the release tag points to the pinned commit, the commit is signed and it belongs to the upstream `main` branch. The branch check matters because GitHub can also display commits from forks under the upstream URL.

To update an action:

1. Read the notes of all releases in between, above all changes of the inputs that the workflow uses.
2. Get the commit of the tag. If there is a second line with `^{}`, it is the right one:

   ```bash
   git ls-remote https://github.com/actions/checkout "refs/tags/v7.0.1" "refs/tags/v7.0.1^{}"
   ```

3. Open `https://github.com/actions/checkout/commit/<SHA>`. The page must show the signature "Verified", and no warning that the commit belongs to no branch of the repository.
4. Change the SHA and the comment in all workflows that use the action, and the table above. Every action is written only once in each file: `&checkout` names the step, and `*checkout` repeats it.
5. Run [actionlint](https://github.com/rhysd/actionlint) in the root of the repository, because its settings apply only there. `.github/actionlint.yml` turns off one message about `jobs.<job>.result`, which GitHub [describes](https://docs.github.com/en/actions/reference/workflows-and-actions/contexts#jobs-context), but actionlint 1.7.12 does not know.

To update Go or Node.js, change the number at the top of all three workflows and the table of versions. A new Go also changes the archives of a [release](release.md#license-of-go).

## Not a part of the workflows

Browser automation covers Chromium only. Other browsers require manual testing. The [release workflow](#release-checks) leaves [publication](release.md#publishing) to the maintainer. The binaries have no publisher signature.

## What was checked, and what was not

### On GitHub

GitHub first ran the workflows on 29 December 2026, with version `0.1.0-dev`.

| Run | Commit | Result |
|---|---|---|
| [CI](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52473852530) | `9daa38c` | Failed on Windows, because a step [used the wrong shell](#jobs) |
| [CI](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52474381367) | `73322fe` | All 5 jobs passed in 4 min |
| [Rehearsal](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52475505264) of Release CI | `73322fe` | All 22 jobs passed in 50 min, including Extended CI |
| [CI](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52910430536) of 0.1.0 | `d253dc3` | All 5 jobs passed, the Windows job at the [second attempt](release-readiness.md#verdict) |
| [Release candidate](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52912238946) of 0.1.0 | `d253dc3` | All 22 jobs passed in 59 min |
| [Release candidate](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52921194972), started by the tag `v0.1.0` | `d253dc3` | All 22 jobs passed in 59 min |
| [CI](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52985828132) of 0.2.0-dev | `6055bfa` | All 5 jobs passed, the Windows job at the second attempt |
| [Extended CI](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52986876206) with four fuzz shards | `6055bfa` | All 9 jobs passed in 16 min |

These runs confirmed what local checks could not:

- The actions work on every runner, and `--with-deps` installs Chromium.
- All checks pass on Ubuntu 24.04 and Windows Server 2025.
- All six programs start on their own platforms, including macOS and arm64.
- Files and proofs reach the jobs that need them, and the results of both reusable workflows reach the last job.
- Every job stayed far below its limit. Fuzzing took longest, with 49 to 58 of 110 minutes in a single job.
- Four shards test all 56 targets, 14 each. The combined logs match the list from the source code: no target is missing or repeated.

| Fuzzing | One job, two runs of 0.1.0 | Four shards |
|---|---:|---:|
| Time until the end | 58:16 and 57:48 | 15:46 |
| Time of all runners together | 58:16 and 57:48 | 62:34 |

**A defect of Go on Windows.** Backend Windows failed at the first attempt for both `d253dc3` and `6055bfa` with `fatal error: exception dispatched below goroutine stack bottom`. Go 1.27.5 can stop the whole program when it handles a nil pointer on Windows amd64, see [golang/go#81238](https://github.com/golang/go/issues/81238). Reports there connect it with Intel processors that have AMX; our logs do not name the processor. The three packages that failed for `6055bfa`, `cmd/legacyscope`, `internal/failure` and `internal/pipeline`, use a nil pointer on purpose. The fix is [planned for Go 1.27.6](https://github.com/golang/go/issues/82978). Update Go before releasing 0.2.0, and keep these tests.

Still open:

- **One failed shard.** GitHub does not describe how it combines the results of a matrix in `jobs.fuzz.result`. If a shard fails, two things should stop a release: `extended` fails, so Keep the release is skipped, and `summary` accepts only `fuzz=success`. To try it, start a rehearsal on a separate branch with a fuzz target that fails.
- **Isolation between runs.** Release CI has run three times, never twice at once. Compare summaries and file lists for consecutive and concurrent manual runs. Repeat with "Re-run failed jobs" and "Re-run all jobs".
- **Stable measurements.** The [timing checks](#an-unstable-measurement) passed once. It takes several weekly runs to see whether the runners are even enough.
- **Windows symlinks.** The default suite passed on Windows. Its output does not show whether the tests with symbolic links, about 20, ran or were skipped.

### Before the first push

The following results come from local runs.

- `actionlint` 1.7.12 with `shellcheck` 0.12.0: no errors.
- The commands of every job were taken from the workflow and run with `bash -eo pipefail`, as a runner does, in fresh clones: the job for Windows on Windows 11, the others on Ubuntu 22.04 with exactly these versions of Go and Node.js. All passed, after two races in the browser tests [were corrected](release-readiness.md#changes-after-the-audit).
- Ten damaged copies, one for each kind of error: format, `go vet`, a failing Go test, an overflow on 386, types, a unit test, a changed report, a report of an old version, a license, a browser test. The expected step failed in all of them. The overflow was found only by the job for 386, as intended.
- Every action was compared with the tag of its release, as described above.

Local checks for `extended.yml` included the following.

- `actionlint` with `shellcheck`: no errors.
- The commands of every job were taken from the workflow and run in the same way, on Ubuntu 22.04, and those of Backend integration Windows also on Windows 11. All passed. For the race detector, the computer had no C compiler, so Clang from `zig cc` was used instead of GCC.
- Damaged copies. In all of them, the expected step failed:

  | Damage | Found by |
  |---|---|
  | A race in Go that the same test without `-race` does not notice | Race detector |
  | The dependency number 5,000 gets lost | Backend integration |
  | The impact is cut after 999 items | Backend integration |
  | Text after the JSON report | Backend integration |
  | An outdated stored report | Explorer integration, both commands |
  | A quadratic loop in the graph, in Go | Performance; the checks of the explorer still ran |
  | A quadratic loop in the projection of the explorer | Performance |
  | A fuzz target that fails | Fuzzing. The kept input repeats the failure in another clone |
  | The failing target is the first one | Fuzzing. All others were still tested |
  | No fuzz targets, or the command that lists them fails | Fuzzing |
  | A package with fuzz targets cannot be compiled | Fuzzing. The targets of other packages were still tested |

- A new fuzz target was found without any other change.
- A command that fails before `| tee` fails the step. With `bash -e`, without `pipefail`, the same command counts as a success, so `shell: bash` in the workflow must stay.

Local checks for `release.yml` included the following.

- `actionlint` with `shellcheck`: no errors, apart from the message above.
- **Run locally:** the commands of all its own jobs, taken from the workflow, each in a fresh clone, on Windows 11. The files were handed on by their numbers as on GitHub. This was a rehearsal of `0.1.0-dev`, and a release candidate with the tag `v0.1.0` in a copy with that version. The builds were also made on Ubuntu 22.04 and Windows 11, and their bytes compared. The programs for Windows amd64 and Linux amd64 were started.
- **Only modelled:** the order of the jobs and what follows a failure, the results of the two other workflows, and the proofs of the platforms that this computer does not have.
- Damaged copies. In all of them the run was red and there was no result:

  | Damage | Stopped by |
  |---|---|
  | Release candidate of `0.1.0-dev`; tag `v0.1.1` for `0.1.0`; version `0.1`; no section in the changelog; old reports of the explorer | Version |
  | An archive is missing, damaged, or there is another file, directly after the build | Build |
  | The same after the files were handed on | Compare the builds |
  | `LICENSE-Go` is missing in both builds, with the right checksums | Build |
  | One build has another archive with the right checksums | Compare the builds |
  | One archive has the same content, but is compressed in another way | Compare the builds |
  | The computer has another architecture | Start |
  | The program names another version; the program writes another report. Both with the right checksums | Start |
  | A job of CI or of Extended CI fails; a program cannot be started (modelled) | No result, because the last job is skipped |
  | A job of Extended CI is skipped (modelled) | Keep the release |
  | The workflow gives the number of one build twice | Compare the builds, before anything is loaded |
