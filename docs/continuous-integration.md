# Continuous Integration

GitHub Actions runs three workflows. All of them only read the repository. They publish nothing, create no release and no tag, and need no secret.

- [`ci.yml`](../.github/workflows/ci.yml) checks every change. This page describes it first.
- [`extended.yml`](../.github/workflows/extended.yml) runs once a week the checks that take too long for every change. See [Extended checks](#extended-checks).
- [`release.yml`](../.github/workflows/release.yml) runs both of them, and builds and checks the files of a [release](release.md). See [Release checks](#release-checks).

## When it runs

- for every push to `main`;
- for every pull request to `main`. A new commit cancels the run of the one before;
- by hand, with "Run workflow" on the page of the workflow;
- as a part of [`release.yml`](#release-checks).

## Jobs

The five jobs do not wait for each other. A failure in one of them never hides the result of another one.

| Job | System | What it checks | Limit |
|---|---|---|---:|
| Backend Linux | Ubuntu 24.04, amd64 | `go vet`, format, the [default suite](testing.md#default-suite) in a random order | 20 min |
| Backend Windows | Windows Server 2025, amd64 | The same | 30 min |
| Backend 32-bit | Ubuntu 24.04, amd64 | The default suite as a program for 386 | 20 min |
| Explorer | Ubuntu 24.04, x64 | Types, build with all [license checks](../frontend/README.md#licenses-of-the-libraries), unit tests, the 27 stored reports | 20 min |
| Browser | Ubuntu 24.04, x64 | All browser tests with Chromium and the built page | 30 min |

Every job first compares the versions of its tools with the expected ones:

| Tool | Version | Where it is set |
|---|---|---|
| Go | 1.27.5 | `GO_VERSION` in the workflow. `GOTOOLCHAIN=local` keeps Go from loading another version |
| Node.js | 22.22.1 | `NODE_VERSION` in the workflow |
| Playwright, which brings its own Chromium | 1.66.1 | `frontend/package-lock.json` |

At the moment there are 684 unit tests and 153 browser tests.

The job Explorer has two more checks:

- **No unit test was skipped.** 15 tests run the real command line in Bash and are skipped on a computer without Go, and one needs links. Here everything exists, so a skipped test is an error. The check sees only tests that Vitest finds, so it does not notice a file of tests that is missing.
- **No file was changed.** The commands must leave the repository as it was.

There is no cache, so an old one can never influence a result.

## The same on your computer

These are the commands of the jobs. On Windows, use Git Bash.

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
| Test, only in Backend 32-bit | Look for a number that does not fit into 32 bits, see [Testing](testing.md#32-bit-systems) |
| Build | Errors about a notice or a text: see [Licenses of the libraries](../frontend/README.md#licenses-of-the-libraries) |
| Check that no test was skipped | The step before names the skipped test. If it needs something that the runner does not have, install it in the workflow |
| Check the stored reports | The analyzer, its version or a sample was changed. Create the reports again and look at the difference, see [Explorer](../frontend/README.md#commands) |
| Check that no file was changed | The output contains the difference. Commit it, or correct the command that writes the file |
| Test, in Browser | Load `playwright-traces-browser` from the page of the run and open a file with `npx playwright show-trace trace.zip`. It contains pictures, the page and the network at every step |

The traces are kept for seven days, and only after a failure. They show only the page and the reports of this repository.

**Never repeat a test until it passes.** No job does it by itself. A test that fails sometimes has a defect, or has found one: look for the reason. To make a race visible, repeat the test many times (`npx playwright test --project=explorer -g "name" --repeat-each=20`), or make the step slower that it does not wait for.

## Extended checks

`extended.yml` looks for rare errors: races, inputs that nobody thought of, large projects, and code that becomes slow. It is not needed for a merge. A failure creates work, but blocks nothing.

### When it runs

- every Sunday at 02:17 UTC;
- by hand, with "Run workflow". `checks` chooses the group: `all`, `race`, `integration`, `fuzz` or `performance`;
- as a part of [`release.yml`](#release-checks), always with `all`.

GitHub starts scheduled workflows only for the default branch, sometimes later than planned, and stops them in a public repository without activity for 60 days. "Enable workflow" on the page of the workflow starts them again.

### Extended jobs

The six jobs do not wait for each other.

| Job | Group | System | What it runs | Limit | Local time |
|---|---|---|---|---:|---:|
| Race detector | `race` | Ubuntu 24.04 | The default suite of all packages with `-race`, in a random order | 40 min | 1.5 min |
| Backend integration Linux | `integration` | Ubuntu 24.04 | [Large generated projects](integration-testing.md) with the compiled program | 20 min | 10 s |
| Backend integration Windows | `integration` | Windows Server 2025 | The same | 30 min | 1 min |
| Explorer integration | `integration` | Ubuntu 24.04 | The page with reports of 1,002 files, and all stored reports for another version | 30 min | 1 min |
| Fuzzing | `fuzz` | Ubuntu 24.04 | Every fuzz target for 60 seconds, one after the other | 110 min | 48 min |
| Performance | `performance` | Ubuntu 24.04 | 15 checks of Go, then 18 of the explorer, one after the other | 60 min | 2 min |

The versions of the tools are those of [`ci.yml`](#jobs), and there is no cache either.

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

`backend/tools/fuzz` finds all fuzz targets itself, so a new target needs no change of the workflow. There are 47 at the moment. It tests one target after the other and always goes on after a failure. At the end it prints:

```text
Discovery:  complete
Discovered: 47
Executed:   47
Passed:     47
Failed:     0
Skipped:    0
```

The job is green only if the list of targets is complete and all of them passed.

**The list.** A fuzz target is tested if

1. it is a function with the right name and parameter in a test file, which the tool reads with the parser of Go;
2. Go uses this file (`go list`), so it is not left out, for example because of a build tag;
3. Go can compile and start the tests of its package (`go test -list`).

A target that only meets the first condition is missing. The tool does not use the text that `go test -list` prints, because everything that the package itself prints, for example in `init` or `TestMain`, is mixed into it. Such a text never adds, hides or confirms a target.

If a target is missing, or if a package cannot be compiled, all known targets are still tested. The job then fails, with `Discovery:  INCOMPLETE` and the reasons at the end of the summary. The same happens if there is no target at all.

The step `Test the tool` before it uses only small projects of its own, so an error in another package does not stop the fuzzing. The one exception is `internal/tempdir`, which the tests of the tool use.

**The targets.** `go test -fuzz` alone is not enough for that, because **Go also reports a success for a target that was not tested**. The tool reads the output of Go and also counts these cases as failures:

- the target skips itself, or tries nothing but its seeds;
- an input never ends. Go stops it at the end of the time and says `PASS`. The tool notices that the time was exceeded by two seconds. Windows stops such an input earlier, so **it is only noticed on Linux and macOS**;
- the time for all targets (`-limit`, 85 minutes) is over before the last one, or the run is cancelled. The rest counts as skipped.

**What it cannot see.** Go only says how many inputs it has tried, not what the target did with them. If a target calls `t.Skip()` or returns early for every input, the tool counts thousands of inputs and reports a success. Whether a target checks anything useful must be seen in its code, or tried by damaging the code that it tests.

The tool passes `-fuzzminimizetime 100x` to Go. By default, Go spends up to a minute on making one interesting input smaller. For targets whose steps differ from run to run, this used up the whole time: `FuzzResolve` tried 9 inputs in 6 seconds, and about 24,000 with the limit. The disadvantage is that a failing input is made less small.

### Results of a run

They are kept for seven days on the page of the run, and contain no other files of the repository.

| Name | When | Content |
|---|---|---|
| `fuzz-results` | Always | `summary.txt`, the output of Go for every target, for example `logs/internal/lexer@FuzzLexer.log`, and a directory for every failure, for example `failures/internal/lexer@FuzzLexer/`. Go does not allow `@` in the path of a package, so the results of two targets never get into the same place |
| `performance` | Always | The measurements (`go.txt`, `explorer.txt`, `explorer.json`), and the computer and versions they belong to (`system.txt`) |
| `playwright-traces-large` | After a failure in Explorer integration | As in the job [Browser](#after-a-failure) |

### An input that fails

1. Load `fuzz-results` and open `failures/<package>@<target>/failure.txt`. It names the package, the target, the reason and the commands.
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

Do not look for the process by its name: this would also end other checks that run at the same time.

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
| Section of the version in the changelog | Not checked | Exactly one, with a date and a description: `## [0.1.0] - 2027-01-15`. Headings in [examples and comments](#examples-in-the-changelog) do not count, and a comment, an empty line or another heading is no description |
| All checks and builds | Yes | Yes |
| Name of the result | `legacyscope-rehearsal-<version>` | `legacyscope-release-<version>` |
| May be published | **No** | Yes |

GitHub starts no workflow if more than three tags are pushed at once.

#### Examples in the changelog

The check knows these places, where a heading is no section:

- blocks of code with ` ``` ` or `~~~`, also directly behind the mark of a list item (`-`, `+`, `*`, `1.`, `1)`). Such a block ends with its last line, or where the text is indented less than the block;
- comments (`<!-- -->`), and code that is indented by four spaces.

It is no complete parser of Markdown. A block of code that begins later in a list item should have an end: without one, the check looks for it behind the item as well.

### Release jobs

| Job | Needs | What it does | Limit |
|---|---|---|---:|
| Version | | The checks of the table above, and the stored reports of the explorer | 10 min |
| CI | Version | All five jobs of `ci.yml` | |
| Extended CI | Version | All six jobs of `extended.yml` | |
| Build Linux | Version | Tests the release tool, builds all files, checks them with `TestArtifacts` | 30 min |
| Build Windows | Version | The same on another computer, with its own cache | 45 min |
| Compare the builds | Both builds | Exactly seven files in each, the right checksums, the same bytes | 10 min |
| Start on ... | Build Linux, Compare | Six computers. Each starts the program for its platform from the files of Build Linux | 20 min |
| Keep the release | All others | Checks all results together, keeps the files, writes the summary | 10 min |

The last job starts only if all others have passed, so **after any failure there is no result**. No job has a condition of its own.

- **One commit.** The action `checkout` gets the commit of the run in every job, and stops if the tag was moved in the meantime. The jobs of `release.yml` itself also compare what they have checked out with `GITHUB_SHA`. The jobs of `ci.yml` and `extended.yml` have no such step; GitHub takes both files from the commit of the run.
- **Two builds.** The files of the builds are handed on by the numbers that GitHub gives them, and not by a name. Before they are loaded, `go run ./tools/release builds` makes sure that there are two different numbers, and `compare` refuses two paths to the same directory. So a mistake in the workflow cannot compare one build with itself. `TestFilesOfWorkflow` in the default suite describes every step of Compare, Start and Keep the release that loads, uses or keeps files, and fails if one of them is missing, comes too early, uses other files or has a condition. Whoever changes these steps must change the test as well.
- **Proofs of the platforms** are loaded by the pattern `proof-*`. Without other settings, `download-artifact` looks only at the current run. A proof names the SHA-256 of its archive, so one for other files is refused.
- **Separate runs.** No run cancels another one. A new start has a new `run_id`. "Re-run" keeps the `run_id` and has a new `run_attempt`, so files of the attempt before can still be there. How this works together can only be seen [at GitHub](#what-was-checked-and-what-was-not).
- **Nothing left out.** A job that is skipped does not make a workflow fail. The last job therefore gets the result of every single job of both workflows. The tool knows the names of all eleven: each must be there exactly once with `success`, and no other name is accepted. Whoever adds a job to `ci.yml` or `extended.yml` must add it to `results` at the top of the file and to the list in `backend/tools/release/verify.go`; `TestJobsOfWorkflows` in the default suite fails otherwise.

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

`TestArtifacts` is not enough here: it also passes if no archive belongs to the computer. `TestNativeArtifact` gets the expected platform and fails on any other. It never builds the program. It [unpacks the archive and uses the program](release.md#checking-the-archives), and only after a success it writes a small file with the platform and the SHA-256 of the archive. The last job compares this SHA-256 with the files that it keeps.

The summary shows `Started` only for a platform with such a file, and otherwise **Inspected only**. The programs for amd64 must be started on all three systems, otherwise there is no result. If GitHub stops offering a computer for arm64, its line can be removed from the workflow.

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
go run ./tools/release check -mode "Release candidate" -tag v0.1.0
go run ./tools/release compare ../dist /path/to/another/dist      # two builds, not one directory twice
LEGACYSCOPE_NATIVE=linux/amd64 LEGACYSCOPE_DIST=/absolute/path/to/dist \
  go test -tags=integration -count=1 -v -run '^TestNativeArtifact$' ./tools/release
```

These commands change nothing.

## Actions of others

All actions are fixed to the full SHA of a commit, because a tag can be moved to other code. The comment behind it names the version.

| Action | Version | Commit |
|---|---|---|
| [`actions/checkout`](https://github.com/actions/checkout/releases/tag/v7.0.1) | v7.0.1 | `3d3c42e5aac5ba805825da76410c181273ba90b1` |
| [`actions/setup-go`](https://github.com/actions/setup-go/releases/tag/v7.1.0) | v7.1.0 | `d8cbb8045d7f43706b9177cceb36c1f91a6644d5` |
| [`actions/setup-node`](https://github.com/actions/setup-node/releases/tag/v7.2.0) | v7.2.0 | `8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce` |
| [`actions/upload-artifact`](https://github.com/actions/upload-artifact/releases/tag/v7.0.2) | v7.0.2 | `cf430e030ddbb5b0abf93d22962f4752f3646cd9` |
| [`actions/download-artifact`](https://github.com/actions/download-artifact/releases/tag/v8.0.2) | v8.0.2 | `9000827ccba6bdab643e8b6fd33ac0654aef8333` |

For every one of them was checked: the tag of the release in the repository of GitHub points to this commit, the commit is signed, and it is a part of the branch `main`. The last point matters, because GitHub also finds commits of forks under the address of the original.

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

Other browsers are checked by hand. So is everything that follows a [release run](#release-checks): signing does not exist, and [publishing](release.md#publishing) is a decision of a person.

## What was checked, and what was not

The repository is not published yet, so **GitHub has never run these workflows**. The first run of `ci.yml` will be the first permitted push, that of `extended.yml` the Sunday after it, or a start by hand, and that of `release.yml` a rehearsal by hand. Until then this was checked for `ci.yml`:

- `actionlint` 1.7.12 with `shellcheck` 0.12.0: no errors.
- The commands of every job were taken from the workflow and run with `bash -eo pipefail`, as a runner does, in fresh clones: the job for Windows on Windows 11, the others on Ubuntu 22.04 with exactly these versions of Go and Node.js. All passed, after two races in the browser tests [were corrected](release-readiness.md#changes-after-the-audit).
- Ten damaged copies, one for each kind of error: format, `go vet`, a failing Go test, an overflow on 386, types, a unit test, a changed report, a report of an old version, a license, a browser test. The expected step failed in all of them. The overflow was found only by the job for 386, as intended.
- Every action was compared with the tag of its release, as described above.

And for `extended.yml`:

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

And for `release.yml`:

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

Only the first run can show:

- whether the actions themselves work, and the installation of Chromium with `--with-deps`, which needs rights of an administrator. Locally the two missing libraries were unpacked by hand;
- the behavior of Ubuntu 24.04 and Windows Server 2025;
- whether the program works on macOS and on arm64. It was **never started** there;
- how files are handed on between jobs, the results of the called workflows, and a start by a tag;
- **that runs do not mix their files:** two starts by hand, one after the other and at the same time, and "Re-run failed jobs" and "Re-run all jobs" of one run. Compare the summaries and the lists of files;
- **links on Windows.** The runner has the right to create symbolic links, and the computer of the development has not. About 20 tests that were always skipped on Windows will run there for the first time. A failure would be a finding, not a defect of the workflow;
- the real duration. The limits of the jobs are several times the local times;
- whether the speed of the computers of GitHub is even enough for the [performance checks](#an-unstable-measurement).
