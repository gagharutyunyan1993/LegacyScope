# Release Readiness of 0.1.0

[**Published on 31 December 2026**](https://github.com/gagharutyunyan1993/LegacyScope/releases/tag/v0.1.0) under MIT at commit [`d253dc3`](https://github.com/gagharutyunyan1993/LegacyScope/commit/d253dc370359d679a3d50eb3a763bf51e0f0cd3b). The [verdict](#verdict) records the checks on GitHub. This report covers 0.1.0 only.

Users must know three things. The analyzer has not been tried on a production project, the samples were never compiled on IBM i, and some dependencies can be missing without a warning, for example values that pass through variables. See [Open limitations](#open-limitations).

| Part | Contents |
|---|---|
| [Final local check](#final-local-check) | The state of the candidate: checks, checksums and platforms |
| [Audit of 28 December 2026](#audit-of-28-december-2026) to [Limit of the common answers](#limit-of-the-common-answers) | History: the first audit, the runs on GitHub, and each round of corrections with its checks |
| [Libraries and licenses](#libraries-and-licenses) | What the program and the explorer contain |
| [New defects](#new-defects) | ISSUE-093 to ISSUE-114 |
| [Open limitations](#open-limitations), [Verdict](#verdict) | Limitations and published artifacts |

## Final local check

We checked commit `4b0a1a8` in fresh clones. Later commits change only documents, and the archives built from them are the same.

| | Windows | Linux |
|---|---|---|
| System | Windows 11, amd64 | Ubuntu 22.04 in WSL 2, amd64 |
| Go | 1.27.5 | 1.27.5 |
| Node.js | 22.22.1 | 22.22.1 |
| Browser | Chromium of Playwright 1.66.1 | None |

### Checks of the command line

| Check | Result |
|---|---|
| `gofmt`, `go build`, `go vet`, also with the tags `integration`, `performance` and `repository` | Passed |
| Default suite, Windows amd64, in the usual and in a random order | 21 packages, 8,697 tests passed, 31 skipped, in each run |
| Default suite, Windows 386 | 21 packages, 8,697 tests passed, 31 skipped |
| Default suite, Linux amd64 and 386 | 21 packages, 8,689 tests passed, 9 skipped, on each |
| Race detector, Linux amd64 | All 21 packages passed, no data race |
| Large projects, Windows and Linux | Passed |
| Tests of the release tool and of the fuzz tool with real programs, Windows | Passed |
| Performance, Windows, nothing else at the same time | 19 of 19 passed |
| Fuzzing of all targets for 60 s each, Linux | 56 of 56 targets discovered, executed and passed in 57 min, 37,515,486 inputs |
| Coverage | 100 % of every package in `internal/`, 93 % of `tools/release`, 88 % of `tools/fuzz`, 80 % of `cmd/legacyscope` |

All runs in a random order used the seed `20261231`. On Windows, 22 of the skipped tests need the right to create links or to take away permissions, or a second path to the same directory; they ran on Linux. On both systems, eight seeds of a fuzz target do not apply, and `TestExportReport` only creates files for the explorer.

### Results of the analyzer

The programs from the archives for Windows amd64 and Linux amd64 gave the same reports.

| Number | Result |
|---|---|
| Reference projects, reports | 11, 138 with 1,704,428 bytes |
| SHA-256 of all reference reports together | `bc81f4dd69fdd961a3ec113664eef9a628b27071323d2e1ba368975d881a1072` |
| Reference dependencies, diagnostics, impact targets | 110, 50, 114, and 13 columns that the code does not name |
| [Correctness audit](correctness-audit.md) | 182 of 182 scenarios without a difference; 947 dependencies and 380 affected entities, none wrong or missing; `complete` right in 256 of 256 results |
| Northstar Parts | 78 dependencies, no diagnostics, 44 impact targets with 195 affected entities |

### Checks of the explorer

| Check | Result |
|---|---|
| `npm ci`, `npm run typecheck`, `npm run build`, Windows and Linux | Passed |
| Built files, two clones on Windows and one on Linux | The same bytes in all 23 files |
| `npm test` | Windows: 780 passed, 1 skipped, because links need special rights. Linux: 781 passed |
| `npm run check:reports`, Windows and Linux | 27 files are up to date, with 171 impact results |
| `npm run test:versions` | Passed |
| `npm run test:browser` | 153 passed |
| `npm run test:large` | 2 passed. 203 ms from the file to the graph, 221 ms to the impact |
| `npm run test:performance` | 18 passed |
| README and [walkthrough](demo-walkthrough.md), with reports of the program from the archive | All steps lead to the described results, without a request to another server |

All six screenshots were taken again for comparison. Four have the same pixels as those in `docs/images/`. In the other two, only the shades of the control that was clicked last are slightly different, so the images stay.

### Archives

Three independent builds gave the same bytes in all seven files: two on Windows, in different directories and with an empty cache each, and one on Linux.

| File | SHA-256 |
|---|---|
| `legacyscope_0.1.0_darwin_amd64.tar.gz` | `8b79c1406d1d2d0c09090a9d3df7c888424710abedbc79f6943934dcc20e9746` |
| `legacyscope_0.1.0_darwin_arm64.tar.gz` | `ff517780c490aac400ea39e67a5edfb094eaf69c296a0c8e92e699a930ec2d56` |
| `legacyscope_0.1.0_linux_amd64.tar.gz` | `38fcf5a6d88c273d13908e8fb4b2cb7d9d3e79d18f4aee016fe6680e91657ebe` |
| `legacyscope_0.1.0_linux_arm64.tar.gz` | `c818dbf03b479630acf3f3d49d48d3d142d501ee542671d3b6edb3208fbb2e06` |
| `legacyscope_0.1.0_windows_amd64.zip` | `b54c113439ead255c19e9eef8a8e2247ae8530ce188ffc4c9e3939e6dd138f38` |
| `legacyscope_0.1.0_windows_arm64.zip` | `ad36e270777db458a1c9e116c643f117412a92b2c04e6b2f888d4b8a97065d52` |
| `checksums.txt` | `af2ed95fd0bfbe19d593e5694e1e5de1b69950303fa937e1a79ba053c495a800` |

These are the only valid checksums of 0.1.0. All others in this document belong to older sources.

| Platform | Check |
|---|---|
| Windows amd64, Linux amd64 | **Started** from the archive |
| Windows arm64, Linux arm64, macOS amd64 and arm64 | **Inspected only**: entries, permissions, time, licenses, architecture and build settings. Both Release CI runs later started them |

### Deliberate mistakes

| Mistake | Result |
|---|---|
| 15 changes of the limits of the [preparation](symbol-resolver.md#limit-of-the-preparation), such as a start that is too early, or a whole file or merge in one step | All found by the tests |
| Version `0.1.0-dev`; no section in the changelog, or one without a date | Not accepted as a candidate |
| A stored report of another version, or an impact file with a wrong checksum | Found by `npm test` and `npm run check:reports` |
| An archive of an older build; a damaged `checksums.txt` | Rejected by `compare` |
| `LICENSE-Go` missing, `LICENSE` changed, an entry repeated, a program for another platform, each with right checksums | Rejected by `TestArtifacts` |
| `TestNativeArtifact` for another platform | Fails |
| A file of somebody else in `dist/`; an existing report without `--overwrite` | Both stay as they were |
| Six kinds of wrong downloads with the commands of the README, in Bash, PowerShell 5.1 and PowerShell 7 | All stop before anything is unpacked |

### Not checked here

- The programs for macOS and arm64 were not started, and nothing ran on macOS.
- Browser tests ran only on Windows and only with Chromium.
- At the time of the local check, GitHub had only run `0.1.0-dev` at `73322fe`. See the [final results](#verdict) for the subsequent runs.

## Audit of 28 December 2026

This part and all parts up to [Limit of the common answers](#limit-of-the-common-answers) are the history of the checks. Their numbers belong to the commit that each part names.

> **The checksums in these parts must not be used.** They belong to archives with an older analyzer, which must not be published.

The audit used fresh clones of commit `2110514` (`0.1.0-dev`). [Changes after the audit](#changes-after-the-audit) records later fixes and the checks repeated for each one.

| | Windows | Linux |
|---|---|---|
| System | Windows 11, amd64 | Ubuntu in WSL 2, amd64 |
| Go | 1.27.5 | Not installed; the tests were compiled on Windows |
| Node.js | 22.22.1 | 22.23.0 |
| Browser | Chromium of Playwright 1.66.1 | None |

## Inventory

| Part | Files | Lines |
|---|---:|---:|
| Production Go | 102 | 10,431 |
| Go tests | 150 | 27,805 |
| Production TypeScript and TSX | 40 | 4,507 |
| Tests of the explorer | 34 | 4,444 |
| Script and configuration of the explorer | 5 | 271 |
| CSS | 8 | 1,821 |
| Documentation (Markdown) | 30 | 6,000 |
| Reference projects: 11, sources | 50 | 932 |
| Demo project, sources | 12 | 610 |
| Correctness audit: 182 scenarios, sources and expectations | 591 | 6,234 |
| **Generated:** stored reports of the explorer (JSON) | 27 | 12,612 |

- Production Go contains the release tool (4 files, 537 lines) and two packages that only tests use (3 files, 193 lines).
- The audit checks 947 dependencies, 149 expected diagnostics, and 256 impact results with 380 affected entities.
- `samples/cobol/` and `samples/sql/` are empty. They can be deleted later.

### How to count again

Counts cover tracked files only. Line counts include comments and blank lines. Dependencies, caches and build outputs are excluded.

```bash
count() { git ls-files -z -- "$@" | xargs -0 cat | wc -l; git ls-files -- "$@" | wc -l; }   # lines, then files
count 'backend/*.go' ':!*_test.go'                       # production Go
count 'backend/*_test.go'                                # Go tests
count 'frontend/src/*.ts' 'frontend/src/*.tsx'           # production TypeScript
count 'frontend/tests/*.ts'                              # tests of the explorer
count 'frontend/scripts/*' 'frontend/*.config.ts'        # script and configuration
count '*.css'
count '*.md'
count samples/rpgle ':!*.md'
count demos/northstar-parts/src
count backend/tests/correctness/testdata
count 'frontend/public/demo/*.json' 'frontend/tests/*.json'
```

## Contents of Git

The scan covered all 1,745 file versions in the history at the time of the audit. The only deleted files were 14 empty `.gitkeep` placeholders.

| Looked for | Result |
|---|---|
| Private keys, tokens of known services, passwords, addresses with a password | None. One test contains an invented value in an assignment, to prove that messages do not repeat it: `backend/internal/pipeline/notice_test.go` |
| `.env`, local configuration, files of editors, instructions for tools | None |
| Absolute paths of a developer | None. Two tests contain invented paths: `notice_test.go` and `backend/cmd/legacyscope/protect_test.go` |
| Personal data in files | None. One audit scenario contains an address at `example.com` |
| Sources of a company or a person | None. All RPGLE sources were written for this project |
| Temporary files, programs, archives | None. The only files that are no text are the six images in `docs/images/` and `BROKEN.rpgle`, a test file that is damaged on purpose |
| Generated reports | Only the 27 stored reports of the explorer |

At the time of the audit, the Git history contained a personal email address. The author replaced it before publication. See [Changes after the audit](#changes-after-the-audit).

Pattern matching can miss secrets in unfamiliar formats.

## Reproducibility

| Check | Result |
|---|---|
| Archives for six platforms, two clones in different directories, separate caches | The same bytes in all files |
| SHA-256 of the archives, on Windows and on Linux | Correct |
| Explorer, two clones in different directories on Windows | The same bytes in all 23 files |
| Explorer, Windows and Linux with another version of Node.js 22 | The same bytes in all 23 files |
| Local paths in documents, in the built explorer and in the program for Windows amd64 | None |
| Built explorer below a path of a plain static server | Works, without errors and without requests to other servers |
| Demo project without Go | Works. The explorer was also built on a computer without Go |

The explorer builds matched byte for byte with dependencies pinned by `package-lock.json`. The comparison covered only the systems and Node.js versions listed above.

## Test matrix

### Command line

| Check | Result |
|---|---|
| `go vet`, also with the tags `integration` and `performance`; `gofmt` | Passed |
| Default suite, Windows amd64 | 20 packages, 5,426 tests passed, 30 skipped |
| Default suite, Windows 386 | 20 packages, 5,426 tests passed, 30 skipped |
| Default suite, Linux amd64 | 20 packages, 5,415 tests passed, 11 skipped |
| Race detector, Linux amd64 | 20 packages, no data race |
| Integration, Windows amd64 | Passed |
| Release archives, Windows amd64 and Linux amd64 | Passed, with the program started on both |
| Performance, Windows amd64 | 15 of 15 passed |
| Correctness audit | Passed, only the known difference of ISSUE-066 |
| Coverage | 100 % of every package in `internal/` |

The Windows account lacked permission to run some symlink and permission tests. Those passed on Linux. The two tests that needed Go ran on Windows. Both platforms skipped `TestExportReport`, the fixture generator for `test:large`, and eight inapplicable fuzz seeds.

### Explorer

| Check | Result |
|---|---|
| `npm ci`, `npm run typecheck`, `npm run build` | Passed |
| `npm test`, Windows | 463 passed, 1 skipped, because links need special rights |
| `npm test`, Linux | 449 passed, 15 skipped, because they need Go |
| `npm run test:browser` | 145 passed |
| `npm run test:large` | 2 passed. 195 ms from the file to the graph, 257 ms to the impact |
| `npm run test:performance` | 18 passed |
| `npm run check:reports` | 27 files are up to date |
| `npm run test:versions` | Passed |

### Control numbers

| Number | Expected | Result |
|---|---:|---:|
| Reference projects | 11 | 11 |
| Reference dependencies | 110 | 110 |
| Reference diagnostics | 50 | 50 |
| Reference reports | 138 | 138 |
| Correctness scenarios | 182 | 182 |
| Correct dependencies | 947 | 947 |
| Correct impact items | 380 | 380 |
| Northstar dependencies | 78 | 78 |
| Northstar impact targets | 44 | 44 |
| Northstar affected entities across targets | 195 | 195 |
| Stored files of the explorer | 27 | 27 |
| Stored impact results | 171 | 171 |

### Trial of the stable version

We followed the [release procedure](release.md#preparing-a-version) in a separate copy. Switching to `0.1.0` before regenerating the stored reports caused the expected 15 `npm test` failures. Regeneration changed one line in each of 27 files (15 versions and 12 checksums). All 171 impact results, entities, dependencies, diagnostics and evidence stayed the same. The Go suite, explorer unit tests and explorer build passed. Switching back to `0.1.0-dev` restored the original bytes.

### Not checked

This list shows the state on 28 December 2026. [GitHub](#checks-on-github) has since started all six programs and run the browser tests and the fuzz targets on Linux.

- The programs for macOS (amd64, arm64), Linux arm64 and Windows arm64 were **never started**. Their format, architecture, settings and archives were checked.
- Windows and Linux other than the two systems above, and all tests on macOS.
- Firefox, Safari and Edge, and the browser tests on Linux. Linux was [checked later](#changes-after-the-audit).
- New inputs for the 47 fuzz targets. Their stored seeds are a part of the default suite.
- Known vulnerabilities of the Go library, with a tool such as `govulncheck`. For the explorer, `npm ci` reported none.
- The README on GitHub itself. It was only rendered locally with the styles of GitHub.

### Changes after the audit

The changes in this section resolved ISSUE-094 through ISSUE-101 and ISSUE-103 through ISSUE-111. They left the analyzer, explorer application code, samples, dependencies and version unchanged. The tables above retain the original results for `2110514`.

**Copyright and Git history.** On 29 December 2026, Gagik Harutyunyan chose to publish under his name. The [MIT license for 0.1.0](https://github.com/gagharutyunyan1993/LegacyScope/blob/v0.1.0/LICENSE) names him as the copyright holder. Before publication, the Git history was rewritten to replace the personal email address and clean up commit messages. Every commit on `main` uses his GitHub noreply address for author and committer. Commit references in this document point to the rewritten history.

**Release archives.** We repeated the checks affected by the change on `bf899dd`.

| Check | Result |
|---|---|
| `go vet`, also with the tags `integration` and `performance`; `gofmt` | Passed |
| Default suite, Windows amd64 and 386 | 20 packages, 5,467 tests passed, 30 skipped, on each |
| Default suite, Linux amd64, without Go | 20 packages, 5,455 tests passed, 12 skipped |
| Hashes of the 138 reference reports | The same |
| Archives, two clones in different directories, separate caches | The same bytes in all files, four entries in each archive |
| Archives built on Linux with the official Go 1.27.5 | The same bytes as on Windows |
| Finished archives of `0.1.0-dev` and of a trial `0.1.0`, on Windows and Linux amd64 | Passed, with the program started |
| Real archives with the 16 kinds of damage of ISSUE-096, ZIP and TAR.GZ, matching checksums | All 32 rejected |
| Build without the license of Go, and with an empty one | Stopped, the previous release unchanged |

**Explorer licenses.** We checked `0c7b64f`.

| Check | Result |
|---|---|
| `npm ci`, `npm run typecheck`, `npm run build`, Windows and Linux | Passed |
| `npm test`, Windows | 516 passed, 1 skipped |
| `npm test`, Linux | 502 passed, 15 skipped |
| `npm run test:browser` | 145 passed |
| `npm run check:reports` | 27 files are up to date |
| Built files, two clones in different directories on Windows, and Linux | The same bytes in all 23 files |
| Built files before and after the correction | Only `licenses.md` is different |
| 12 kinds of missing or wrong notices | All found by the build or the tests |

**Libraries embedded in ELK.js and stored license texts.** We checked `2d1c88d`.

| Check | Result |
|---|---|
| `npm run typecheck`, `npm run build`, Windows and Linux | Passed |
| `npm test`, Windows | 619 passed, 1 skipped |
| `npm test`, Linux | 605 passed, 15 skipped |
| `npm run check:reports` | 27 files are up to date |
| Built files, two clones in different directories on Windows, and Linux | The same bytes in all 23 files |
| Built files before and after the correction | Only `licenses.md` is different, so the browser tests were not repeated |
| 16 kinds of damage in each of the 5 stored texts | All 80 rejected |
| Real builds in a copy: the 5 damages of ISSUE-098, and 4 damages in each of the other texts | All 21 stopped with the name of the file, without a `licenses.md` |
| 21 changes of `scripts/licenses.ts`, such as a missing component, a wrong version, or a check that is switched off | All found by the build or the tests |

The race detector, the performance checks and the large projects were not repeated.

**Browser tests on Linux.** The first Linux runs exposed two timing issues in the tests. One also occurred on Windows. Both tests read the page before the explorer finished updating.

- With a 400 ms delay in file loading, 24 tests still read the previous report. The tests now wait for the new report to appear.
- After a filter change, React Flow measures nodes in the next animation frame before drawing edges. The test now waits until those edges appear.

On `eabeaf4`, all 145 tests passed in two full runs on each system. Deliberately clearing the graph during a transition still caused the affected tests to fail.

**ELK.js worker, build tools and report loading.** We checked `b633e1b`.

| Check | Result |
|---|---|
| `npm ci`, `npm run typecheck`, `npm run build`, Windows and Linux | Passed |
| `npm test`, Windows | 683 passed, 1 skipped |
| `npm test`, Linux with Go | 684 passed |
| `npm run test:browser`, two complete runs on Windows and two on Linux | 153 passed in each |
| `npm run check:reports` | 27 files are up to date |
| Built files, two clones in different directories on Windows, and Linux | The same bytes in all 23 files |
| Built files before and after the corrections | Only `licenses.md` is different |
| 13 cases of right and wrong files for the worker | 5 accepted, 8 rejected, as intended |
| 16 changes of `scripts/licenses.ts`, such as a missing tool or a check that is switched off | All found by the tests |

The first full Windows run exposed another timing issue. After clicking "Load demo", three tests could still interact with the previous project. They now wait for the demo to finish loading.

## Checks on GitHub

The repository was published on 29 December 2026. The first complete runs used commit `73322fe` with version `0.1.0-dev`.

| Event | Result |
|---|---|
| Repository | [Public](https://github.com/gagharutyunyan1993/LegacyScope) |
| Copyright holder | Gagik Harutyunyan |
| Author address in the Git history | GitHub noreply |
| [CI](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52474381367) | 5 of 5 jobs passed |
| [Release CI, rehearsal](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52475505264) | 22 of 22 jobs passed in 50 min |
| Extended CI, as a part of the rehearsal | Race detector, integration, performance and fuzzing passed |
| Fuzz targets | 47 of 47 passed, 45,558,341 inputs, no failure |
| Builds on Linux and Windows | The same bytes in all seven files |
| Programs started on their own platforms | 6 of 6: Windows, Linux and macOS, each on amd64 and arm64 |

The SHA-256 of `checksums.txt` in the rehearsal (`0.1.0-dev`, not for publication) was `6b09096ff230704646251668c689801b8fc73833d0d6e1eafb2c9569908f42ac`. We downloaded the final artifact and the six proofs. All checksums matched.

The [first CI run](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52473852530) failed because a step for Windows used the wrong shell. Commit `73322fe` corrected it. [Continuous integration](continuous-integration.md#on-github) lists what GitHub has yet to show.

## Preparation of 0.1.0

On 29 December 2026 we followed the [release procedure](release.md#preparing-a-version). The analyzer, the source code of the explorer, the samples and all dependencies stayed the same.

| Check | Result |
|---|---|
| Default suite, Windows amd64 and 386 | 21 packages, 5,576 tests passed, 31 skipped, on each |
| Default suite, Linux amd64 with Go | 21 packages, 5,568 tests passed, 9 skipped |
| Integration tests of large projects and of the release tool, Windows | Passed |
| 27 stored reports of the explorer | One changed line in each: 15 versions and 12 checksums |
| 171 stored impact results | The same |
| Explorer, Windows | 683 unit tests passed and 1 skipped, 153 browser tests, 2 large projects and 18 performance checks passed |
| `npm run test:versions`, now from `0.1.0` to `0.1.0-dev` and back | Passed |
| 138 reference reports, Windows amd64 and 386, Linux amd64 | The same bytes on all three, and the same hash as before |
| Correctness audit | Passed, only the known difference of ISSUE-066 |
| Archives built on Windows and on Linux | The same bytes in all seven files |
| Programs for Windows amd64 and Linux amd64 | Started from the archives |

The SHA-256 of `checksums.txt` (outdated, not for publication) was `0094c53c76885808d27b914c9f638a47d3e1d66e570447a9a8ab34b12076424b`. [Later corrections](#corrections-before-010) changed the analyzer and therefore this checksum.

Fuzzing, the race detector and the programs for macOS and arm64 were not repeated locally. The release candidate covers them.

## Corrections before 0.1.0

On 30 December 2026 we corrected the last three defects that were postponed until after the release: [ISSUE-066](correctness-audit.md#issue-066-subfields-in-a-copybook-are-taken-for-calls), [ISSUE-102](#issue-102-an-unknown-module-is-taken-for-a-known-build-tool) and [ISSUE-113](#issue-113-unit-tests-of-the-explorer-time-out-on-a-busy-computer). The version, the samples, the format of the reports and all dependencies stayed the same. We checked a fresh clone of `c06e2a4`.

| Check | Result |
|---|---|
| Default suite, Windows amd64 and 386 | 21 packages, 5,804 tests passed, 31 skipped, on each |
| Default suite, Linux amd64 with Go | 21 packages, 5,796 tests passed, 9 skipped |
| The four changed packages, Linux 386 and Linux amd64 with the race detector | Passed, no data race |
| Integration tests of large projects, of the release tool and of the fuzz tool, Windows | Passed |
| Performance, Windows amd64 | 16 of 16 passed |
| Fuzzing of the four packages that read or resolve includes, 65 s for each target, Windows | 30 of 30 targets passed, 19,205,173 inputs |
| 138 reference reports | The same bytes and the same hash as before |
| Correctness audit | 182 of 182 scenarios without a difference |
| Explorer, Windows | 780 unit tests passed and 1 skipped, 153 browser tests, 2 large projects and 18 performance checks passed |
| Explorer, Linux | 781 unit tests passed, and the build has the same bytes as on Windows |
| Built files of the explorer before and after the corrections | The same bytes in all 23 files |
| Unit tests of the explorer next to other work, Windows | 8 of 8 runs passed next to one Go suite, 10 of 10 next to two |
| 60 deliberate defects in the corrected code | All found by the tests |
| Archives, two clones in different directories with separate caches, and Linux | The same bytes in all seven files. Only the programs differed from the earlier archives |
| Programs for Windows amd64 and Linux amd64 | Started from the archives |

The SHA-256 of `checksums.txt` (outdated, not for publication) was then `4a6e8fa997375643de2a0e974812c683d01e9b6f71c26be168f505de83e48599`. It replaced the one in [Preparation of 0.1.0](#preparation-of-010), which belongs to the analyzer before the correction of ISSUE-066.

The first round of fuzzing found a mistake in the correction of ISSUE-066 itself. In a copybook with subfields, an interface outside of procedures could change the external name of a procedure, or stop the parser. Commit `c06e2a4` corrects it, and all checks in the table followed after that, apart from the runs next to other work and those of the explorer on Linux. The commit changes nothing in the explorer.

## Corrections after the review

The review of the corrections above found three more defects in copybooks that contain a part of a declaration. All three are older than the correction of ISSUE-066, and the audit did not find them.

| Issue | Priority | Problem | Correction |
|---|---|---|---|
| **ISSUE-115** | High | A copybook that contained only `dcl-c` was read as code in an enumeration, too. Its constant could take the place of a real one with the same name, so a call had a wrong `EXACT` target, and the real one was missing | A file with a `dcl-c` outside of its declarations has a [reading for enumerations](rpgle-parser.md#files-inside-declarations) |
| **ISSUE-116** | Medium | A `dcl-ds` in a copybook was accepted in a data structure that cannot contain another one, with `complete: true` | The directive gets `SYNTAX_ERROR`, see [Places of files](symbol-resolver.md#places-of-files) |
| **ISSUE-117** | Medium | The limit of 30 nested data structures began again in every copybook. This gave dependencies that the same text in one file does not have, and `complete: true` | The resolver counts the structures of [all files together](symbol-resolver.md#nesting-across-files) |

While we corrected ISSUE-116, we found a related mistake: a statement that cannot stand in a data structure got no diagnostic if the copybook was included in a qualified structure without a name (`dcl-ds *n qualified`). This is corrected, too.

A new test writes 2,000 random programs in two ways, in one file and with parts of them in copybooks, and compares what they mean. Before the corrections, 982 of them differed. `FuzzInlineAndIncluded` does the same for random input.

We checked a fresh clone of `399b137`. The version, the samples, the format of the reports and all dependencies stayed the same.

| Check | Result |
|---|---|
| Default suite, Windows amd64 and 386 | 21 packages, 8,021 tests passed, 31 skipped, on each |
| Default suite, Linux amd64 | 21 packages, 8,013 tests passed, 9 skipped |
| The four changed packages, Linux 386 and Linux amd64 with the race detector | Passed, no data race |
| Integration tests of large projects and of the fuzz tool, Windows | Passed |
| Performance, Windows amd64 | 16 of 16 passed, with four new kinds of projects and unchanged limits |
| Fuzzing of the five packages that read, resolve or check includes, at least 60 s for each target, Windows | 34 of 34 targets passed, 20,518,729 inputs |
| Coverage of `internal/` | 100 % of the statements |
| 138 reference reports | The same bytes and the same hash as before |
| Correctness audit | 182 of 182 scenarios without a difference |
| Explorer, Windows | Type check, 780 unit tests passed and 1 skipped, 27 stored files up to date. The explorer did not change |
| 41 deliberate defects in the corrected code | All found by the tests |

The first rounds found these mistakes, which are corrected in the checked commit:

- A structure beyond the limit got no diagnostic if an allowed one stood before it in the same line. A deliberate defect that no test noticed led to it.
- Three checks of fuzz targets were wrong, not the analyzer. Two of them already failed before these corrections.

The archives in [Corrections before 0.1.0](#corrections-before-010) belong to the analyzer before these corrections and must not be published. The [final check](#archives) has built new ones.

## Corrections of declarations

Three more open defects are corrected. All of them concern invalid or unusual declarations.

| Issue | Priority | Problem | Correction |
|---|---|---|---|
| **ISSUE-040** | Medium | Two `dcl-f` with one name in one scope both created dependencies. The table of the second one could also make other references ambiguous | Files are declarations of the intermediate representation. The [first one of a scope](symbol-resolver.md#duplicate-declarations) is used, all others get `DUPLICATE_DECLARATION` |
| **ISSUE-118** | Medium | `dcl-c` with `K (1);` on the next line was taken for a call, but on one line it was a constant | [One rule for all layouts](rpgle-parser.md#constants-with-a-value-in-parentheses): a parenthesis that is separated from the name starts a value |
| **ISSUE-038** | Low | In `x char(` and `end-ds;` on the next line, `end-ds` was read as a subtraction, and the structure stayed open | `end-ds` [ends the structure](rpgle-parser.md#ends-after-an-open-parenthesis), like `end-proc` before |

Two decisions rest on the documentation of IBM alone, and a compiler could show that they are wrong: files share no names with variables, procedures and prototypes, and the value of a constant can begin with a parenthesis.

The check of the other end keywords found ISSUE-119. The review of these corrections found that two of them went too far. All three are [corrected](#boundaries-of-declarations) now.

The samples contain twelve `dcl-f`, so the parser now returns 145 internal declarations for them instead of 133. Reports do not show them.

We checked a fresh clone of `a5bbeb8`. The version, the samples, the format of the reports and all dependencies stayed the same.

| Check | Result |
|---|---|
| Default suite, Windows amd64 and 386 | 21 packages, 8,240 tests passed, 31 skipped, on each |
| Default suite, Linux amd64 | 21 packages, 8,232 tests passed, 9 skipped |
| The five changed packages, Linux 386 and Linux amd64 with the race detector | Passed, no data race |
| Integration tests of large projects, of the release tool and of the fuzz tool, Windows | Passed |
| Performance, Windows amd64 | 16 of 16 passed, with new kinds of projects and unchanged limits |
| Fuzzing of the five changed packages and the graph, at least 60 s for each target, Windows | 40 of 40 targets passed, 28,795,588 inputs |
| Coverage of `internal/` | 100 % of the statements |
| 138 reference reports | The same bytes and the same hash as before |
| Correctness audit | 182 of 182 scenarios without a difference |
| Explorer, Windows | Type check, 780 unit tests passed and 1 skipped, 27 stored files up to date. The explorer did not change |
| 36 deliberate defects in the corrected code | All found by the tests. The first round missed six of them, so tests were added |

The archives in [Corrections before 0.1.0](#corrections-before-010) still belong to an older analyzer and must not be published.

## Boundaries of declarations

| Issue | Priority | Problem | Correction |
|---|---|---|---|
| **ISSUE-119** | High | In `x const(` and `end-enum;` on the next line, `end-enum` was read as a subtraction. The next `dcl-c` was lost, so a call could get a wrong target. `end-pr` and `end-pi` caused a second `SYNTAX_ERROR` | All five end keywords follow [one rule](rpgle-parser.md#ends-after-an-open-parenthesis) |
| **ISSUE-120** | High | The correction of ISSUE-040 took a `dcl-f` after `/else` for a duplicate of the one after `/if`. The table of the second one was missing, although this is valid code | A file is only a duplicate if an earlier one [always exists](symbol-resolver.md#files-in-conditional-branches) when it does |
| **ISSUE-121** | High | The correction of ISSUE-118 took `helper (1:2);` in the line after a damaged `dcl-c` for a constant. It hid the prototype `HELPER`, and the calls after it were lost with `complete: true` | Arguments are [no value](rpgle-parser.md#constants-with-a-value-in-parentheses). If only the names can decide, [the resolver does](symbol-resolver.md#constants-that-can-be-calls) |

ISSUE-121 had three more effects that the review did not name. All of them lost a call without a diagnostic, and all are corrected:

- The constant and the prototype stood in two copybooks of one program.
- A call stood inside the parentheses, as in `helper (isValid(x));`.
- No declaration of the name was visible at all, so `UNKNOWN_SYMBOL` was missing.

One case stays [undecided](#open-limitations): a single `helper (1);` after a damaged `dcl-c`.

The review of these corrections found three more defects, which are [corrected](#names-in-shared-copybooks) now.

We checked a fresh clone of `b07f6a7`. The version, the samples, the format of the reports and all dependencies stayed the same.

| Check | Result |
|---|---|
| Default suite, Windows amd64 and 386 | 21 packages, 8,479 tests passed, 31 skipped, on each |
| Default suite, Linux amd64 | 21 packages, 8,471 tests passed, 9 skipped |
| The five changed packages, Linux 386 and Linux amd64 with the race detector | Passed, no data race |
| Integration tests of large projects, of the release tool and of the fuzz tool, Windows | Passed |
| Performance, Windows amd64 | 17 of 17 passed, with up to 16,000 conditional blocks and unchanged limits |
| Fuzzing of the five changed packages and the graph, at least 60 s for each target, Windows | 41 of 41 targets passed, 27,568,630 inputs |
| Coverage of `internal/model`, `lexer`, `parser/rpgle`, `resolver` and `pipeline` | 100 % of the statements |
| 138 reference reports | The same bytes and the same hash as before |
| Correctness audit | 182 of 182 scenarios without a difference |
| Explorer, Windows | Type check, 780 unit tests passed and 1 skipped, 27 stored files up to date. The explorer did not change |
| 50 deliberate defects in the corrected code | All found by the tests. The first round missed three of them, so tests were added |

The first rounds also found a panic of the parser in the new code, for a value that ends with a name and has no semicolon. It is corrected in the checked commit, with a test.

The archives in [Corrections before 0.1.0](#corrections-before-010) still belong to an older analyzer and must not be published.

## Names in shared copybooks

| Issue | Priority | Problem | Correction |
|---|---|---|---|
| **ISSUE-122** | High | The correction of ISSUE-121 left out a constant for the whole project if one program included its copybook next to a prototype with the same name. Other programs then found another constant and got wrong `EXACT` dependencies | Whether the constant counts depends on [the place where its name is used](symbol-resolver.md#constants-that-can-be-calls) |
| **ISSUE-123** | Medium | The correction of ISSUE-120 used a `dcl-f` after a block whose branches all declare the file. Its table made SQL statements ambiguous, or the result was called complete | The file is [a duplicate](symbol-resolver.md#files-in-conditional-branches) if every branch of a block with `/else` declares it, also with nested blocks |
| **ISSUE-124** | High | The search for conflicts with these constants started again in every copybook of a chain. The time grew with the square of the length | The resolver goes through all files [once for all names](symbol-resolver.md#performance) |

One result changed on purpose: a constant in a copybook now stays in the report even if every program that includes it has a prototype with its name. Its statement gets the same `SYNTAX_ERROR`. Otherwise a new program could make an entity of another one appear or disappear.

Before the last correction, the resolver searched for each name separately. That was fast as long as the prototypes were in one file, but a chain of 8,000 copybooks with a name and a prototype of its own in each still took four to five seconds. Now all 20 kinds of chains grow with their length. The table shows chains in which every copybook has such a constant, with one name for all (*one*) or another name and prototype in each (*own*). Times are in milliseconds, for one run each on Windows amd64.

| Copybooks | 500 | 1,000 | 2,000 | 4,000 | 8,000 | 16,000 |
|---|---:|---:|---:|---:|---:|---:|
| `BuildEntities` at `4edd29f`, one | 14 | 55 | 215 | 891 | 3,945 | 20,265 |
| `ResolveIncludes`, one | 1.3 | 2.8 | 6.7 | 13 | 29 | 60 |
| `BuildEntities`, one | 2.3 | 5.3 | 11 | 22 | 42 | 77 |
| `ResolveCalls`, one | 0.1 | 0.6 | 0.4 | 0.8 | 1.6 | 4.1 |
| `Resolve`, one | 4.1 | 8.7 | 18 | 36 | 77 | 150 |
| `BuildEntities`, own | 3.5 | 15 | 19 | 27 | 62 | 143 |
| `Resolve`, own | 6.2 | 17 | 27 | 56 | 112 | 242 |

From 8,000 to 16,000 copybooks, `Resolve` allocates 74 and 155 MiB in 0.62 and 1.25 million objects (*one*), or 101 and 209 MiB in 0.83 and 1.65 million objects (*own*).

One case stayed open as ISSUE-125: thousands of different names in one copybook that thousands of others include. It is [corrected](#performance-of-large-projects) now.

We checked a fresh clone of `039f322`. The version, the samples, the format of the reports and all dependencies stayed the same.

| Check | Result |
|---|---|
| Default suite, Windows amd64 and 386 | 21 packages, 8,652 tests passed, 31 skipped, on each |
| Default suite, Linux amd64 | 21 packages, 8,644 tests passed, 9 skipped |
| `model`, `lexer`, `parser/rpgle`, `resolver` and `pipeline`, Linux 386 and Linux amd64 with the race detector | Passed, no data race |
| Integration tests of large projects, of the release tool and of the fuzz tool, Windows | Passed |
| Performance, Windows amd64 | 18 of 18 passed, with unchanged limits |
| Fuzzing of the five packages and the graph, at least 60 s for each target, Windows | 43 of 43 targets passed, 31,144,552 inputs |
| Coverage of `internal/model`, `parser/rpgle`, `resolver` and `pipeline` | 100 % of the statements |
| 138 reference reports | The same bytes and the same hash as before |
| Correctness audit | 182 of 182 scenarios without a difference |
| Explorer, Windows | Type check, 780 unit tests passed and 1 skipped, 27 stored files up to date. The explorer did not change |
| 116 deliberate defects in the corrected code | All found by the tests. The first rounds missed 19 of them, so tests were added |
| The new search and the one before, 678,550 random projects | The same verdict on every constant |

The archives in [Corrections before 0.1.0](#corrections-before-010) still belong to an older analyzer and must not be published.

## Performance of large projects

Three known defects made the resolver slow for unusual projects. The results were always correct.

| Issue | Priority | Problem | Correction |
|---|---|---|---|
| **ISSUE-125** | Medium | Thousands of [constants that can be calls](symbol-resolver.md#constants-that-can-be-calls) with different names in one copybook that thousands of others include. Each of them got a copy of the table with all names | [Shared tables](symbol-resolver.md#shared-tables): a file adds only what is new |
| **ISSUE-034** | Low | Thousands of copybooks that lead to the same large tree. Every procedure or program searched the whole tree | The [nearest file](symbol-resolver.md#performance-of-calls) with a name is found once for all files, also that there is none |
| **ISSUE-044** | Low | Hundreds of statements in one line with the same table without a schema. Every statement created the columns of all its tables again | A statement [adds only the tables](symbol-resolver.md#performance-of-tables-and-columns) that earlier ones in this line did not name |

### Measurements

All numbers come from one run on one computer with Windows amd64. The new times are means of five calls; the old ones for the largest sizes are single calls. All times are in milliseconds, all sizes are allocated memory in MiB. "Before" is commit `fa75ba3`.

ISSUE-125, constants and copybooks each:

| Number | 250 | 500 | 1,000 | 2,000 | 4,000 | 8,000 |
|---|---:|---:|---:|---:|---:|---:|
| `BuildEntities` before, time | 15 | 52 | 198 | 733 | 3,832 | |
| `BuildEntities` before, memory | 12 | 42 | 158 | 607 | 2,363 | |
| `BuildEntities`, time | 2.9 | 9.9 | 13 | 30 | 59 | 129 |
| `BuildEntities`, memory | 2.8 | 5.9 | 12 | 25 | 54 | 118 |
| `BuildEntities`, thousand objects | 23 | 48 | 100 | 207 | 429 | 891 |
| `ResolveIncludes`, time | 0.6 | 1.2 | 2.8 | 6.2 | 13 | 24 |
| `ResolveCalls`, time | 0.03 | 0.04 | 0.09 | 0.2 | 0.5 | 0.9 |
| `Resolve`, time | 10 | 9.5 | 19 | 42 | 80 | 179 |
| `Resolve`, memory | 4.0 | 8.4 | 18 | 38 | 80 | 172 |

The largest amount of memory in use at one time during `BuildEntities`, in MB, sampled every millisecond with `GOGC=20`:

| Number | 1,000 | 2,000 | 4,000 | 8,000 |
|---|---:|---:|---:|---:|
| Before | 82 | 324 | 1,290 | |
| Now | 3.5 | 7.5 | 17 | 36 |

ISSUE-034, procedures and copybooks in the tree each; the declaration is in the last one:

| Number | 500 | 1,000 | 2,000 | 4,000 | 8,000 | 16,000 |
|---|---:|---:|---:|---:|---:|---:|
| `ResolveCalls` before, time | 4.5 | 15 | 56 | 219 | 820 | 3,307 |
| `ResolveCalls`, time | 1.1 | 2.1 | 4.7 | 9.0 | 19 | 36 |
| `ResolveCalls`, memory | 0.9 | 2.0 | 4.1 | 8.2 | 17 | 36 |
| `ResolveCalls`, thousand objects | 5.6 | 11 | 22 | 44 | 88 | 177 |
| `ResolveIncludes`, time | 2.9 | 7.3 | 11 | 23 | 45 | 95 |
| `BuildEntities`, time | 2.4 | 4.2 | 7.4 | 14 | 32 | 65 |
| `Resolve`, time | 8.3 | 15 | 30 | 61 | 123 | 282 |
| `Resolve`, memory | 6.5 | 14 | 29 | 59 | 123 | 256 |

ISSUE-044, statements in one line and schemas each:

| Number | 125 | 250 | 500 | 1,000 | 2,000 | 4,000 |
|---|---:|---:|---:|---:|---:|---:|
| `ResolveDatabase` before, time | 7.7 | 34 | 122 | 486 | 2,161 | 10,220 |
| `ResolveDatabase` before, memory | 3.5 | 12 | 46 | 175 | 767 | 3,216 |
| `ResolveDatabase`, time | 0.8 | 2.5 | 4.8 | 10 | 19 | 37 |
| `ResolveDatabase`, memory | 0.9 | 1.7 | 3.7 | 8.2 | 18 | 38 |
| `ResolveDatabase`, thousand objects | 5.7 | 11 | 23 | 46 | 92 | 185 |
| `Resolve`, time | 1.3 | 2.6 | 6.2 | 13 | 24 | 54 |
| `Resolve`, memory | 1.0 | 2.0 | 4.1 | 9.1 | 20 | 41 |

In each table, the steps that are missing take less than 3 ms for every size. Small projects take as long as before: 46 shapes with 5 parts each need 5.2 to 5.6 ms together, and 5.0 to 5.4 ms at `fa75ba3`.

### Limits of the new algorithms

These numbers are from this correction. [Later ones](#limits-after-the-correction) replace them.

- **Some projects take longer than before.** With 4,000 copybooks that include random other ones, `ResolveCalls` takes about 175 ms instead of 27, and the constants take 326 ms instead of 195. With random groups of 60 copybooks that all declare the same 60 names, it is 87 instead of 11 ms, and 477 instead of 110 ms. Nearly every file sees another set of names there, so there is little to share.
- **Long chains cost more.** `BuildEntities` takes 10 to 45 % longer than before for the chains of `TestPerformanceConstantChains`, and up to 30 % more memory.
- **Circles.** If files that include each other declare a name several times, the answer depends on where the search starts, and the files are searched one after the other as before. With 4,000 files in one circle, this takes about 0.1 seconds.

### Checks

We checked a fresh clone of `341b3f3`. The version, the samples, the format of the reports and all results stayed the same.

| Check | Result |
|---|---|
| Default suite, Windows amd64 and 386 | 21 packages, 8,683 tests passed, 31 skipped, on each |
| Default suite, Linux amd64 | 21 packages, 8,675 tests passed, 9 skipped |
| `model`, `lexer`, `parser/rpgle`, `resolver` and `pipeline`, Linux 386 and Linux amd64 with the race detector | Passed, no data race |
| Integration tests of large projects, Windows | Passed |
| Performance, Windows amd64 | 19 of 19 passed, with unchanged limits |
| Fuzzing of the five packages and the graph, at least 60 s for each target, Windows | 44 of 44 targets passed, 26,676,541 inputs |
| Coverage of `internal/resolver` | 100 % of the statements |
| 138 reference reports | The same bytes and the same hash as before |
| Demo project, compared with the program built from `fa75ba3` | The same output for all 54 identifiers: 44 valid targets, and 10 source files of programs, which the command line rejects |
| Correctness audit | 182 of 182 scenarios without a difference |
| The new resolver and the one of `fa75ba3` on the same input | No difference in any entity, dependency, diagnostic or order: 10,000 random projects for each of the three corrections, all tests, and 12 fuzz targets with more than 900,000 runs |
| The new time and memory checks with the old code | They find all three defects |
| 55 deliberate defects in the new code | 53 found by the tests. The other two change no result and hardly any time. The first round missed six more, so tests were added or the code was simplified |
| Explorer, Windows | Type check, 780 unit tests passed and 1 skipped, 27 stored files up to date. The explorer did not change |

The archives in [Corrections before 0.1.0](#corrections-before-010) still belong to an older analyzer and must not be published.

## Names that few calls need

The review of the [last corrections](#performance-of-large-projects) found that the [shared tables](symbol-resolver.md#shared-tables) prepared far more than some projects need. The results were always correct.

| Issue | Priority | Problem | Correction |
|---|---|---|---|
| **ISSUE-126** | High | The answers for all procedures were prepared even if no call needed one of them. Many copybooks that each include two others with many procedures took up to 150 times as long in this step as before | Nothing is prepared for procedures [until a search needs it](symbol-resolver.md#two-ways-of-a-search) |
| **ISSUE-127** | High | A procedure that includes several copybooks joined the answers for all their names, also for a single call | A search walks through the files and prepares the common answers [in turns](symbol-resolver.md#two-ways-of-a-search), and ends with the first answer |
| **ISSUE-128** | High | The same for [constants that can be calls](symbol-resolver.md#constants-that-can-be-calls). We found it while we looked for more cases like the first two. The program before the shared tables treated names with the same meaning everywhere as one, and this was lost | Such names [share one entry](symbol-resolver.md#performance) again |

### Measurements after the correction

All projects have two groups of *k* copybooks with *k* names each, and *k* × *k* procedures or copybooks that include one of each group. Twice the *k* is four times the project. Times are in milliseconds and sizes in MB of allocated memory, as means of five calls in one run on Windows amd64. `fa75ba3` is the program before the shared tables, `06962b1` the one that was reviewed.

ISSUE-126, no calls at all:

| *k* | 16 | 32 | 64 | 96 | 128 |
|---|---:|---:|---:|---:|---:|
| `ResolveCalls`, time, at `fa75ba3` | 0.1 | 0.3 | 1.4 | 5.6 | 8.1 |
| `ResolveCalls`, time, at `06962b1` | 2.0 | 14 | 120 | 427 | 1,218 |
| `ResolveCalls`, time, now | 0.1 | 0.3 | 1.9 | 3.8 | 7.1 |
| `ResolveCalls`, memory, at `fa75ba3` | 0.1 | 0.2 | 0.8 | 2.2 | 3.4 |
| `ResolveCalls`, memory, at `06962b1` | 1.2 | 9.2 | 71 | 186 | 560 |
| `ResolveCalls`, memory, now | 0.1 | 0.1 | 0.5 | 1.3 | 1.9 |
| `ResolveCalls`, thousand objects, at `fa75ba3` | 0.6 | 1.8 | 5.9 | 12 | 20 |
| `ResolveCalls`, thousand objects, at `06962b1` | 12 | 82 | 600 | 1,967 | 4,543 |
| `ResolveCalls`, thousand objects, now | 0.5 | 1.6 | 5.4 | 11 | 19 |
| `Resolve`, time, at `fa75ba3` | 3.0 | 14 | 49 | 134 | 187 |
| `Resolve`, time, at `06962b1` | 5.1 | 28 | 166 | 538 | 1,377 |
| `Resolve`, time, now | 2.9 | 15 | 48 | 107 | 186 |
| `Resolve`, memory, at `fa75ba3` | 2.8 | 13 | 57 | 131 | 235 |
| `Resolve`, memory, at `06962b1` | 3.9 | 22 | 127 | 314 | 791 |
| `Resolve`, memory, now | 2.7 | 13 | 56 | 129 | 232 |

ISSUE-127, one call in each procedure:

| *k* | 16 | 32 | 64 | 96 | 128 |
|---|---:|---:|---:|---:|---:|
| `ResolveCalls`, time, at `fa75ba3` | 0.6 | 2.6 | 9.2 | 37 | 48 |
| `ResolveCalls`, time, at `06962b1` | 2.3 | 19 | 132 | 431 | 1,239 |
| `ResolveCalls`, time, now | 0.8 | 2.3 | 9.6 | 21 | 42 |
| `ResolveCalls`, memory, at `fa75ba3` | 0.5 | 2.0 | 8.4 | 18 | 37 |
| `ResolveCalls`, memory, at `06962b1` | 1.6 | 11 | 77 | 190 | 586 |
| `ResolveCalls`, memory, now | 0.5 | 1.9 | 7.8 | 17 | 34 |
| `ResolveCalls`, thousand objects, at `fa75ba3` | 2.8 | 11 | 42 | 94 | 166 |
| `ResolveCalls`, thousand objects, at `06962b1` | 13 | 86 | 612 | 1,994 | 4,592 |
| `ResolveCalls`, thousand objects, now | 2.6 | 9.7 | 38 | 84 | 150 |
| `Resolve`, time, at `fa75ba3` | 2.2 | 10 | 39 | 104 | 178 |
| `Resolve`, time, at `06962b1` | 3.9 | 28 | 158 | 502 | 1,374 |
| `Resolve`, time, now | 2.6 | 10 | 37 | 84 | 157 |
| `Resolve`, memory, at `fa75ba3` | 1.9 | 8.4 | 39 | 87 | 165 |
| `Resolve`, memory, at `06962b1` | 2.9 | 17 | 107 | 256 | 711 |
| `Resolve`, memory, now | 1.8 | 8.0 | 38 | 84 | 159 |

ISSUE-128, all names are constants in one group and prototypes in the other:

| *k* | 16 | 32 | 64 | 96 | 128 |
|---|---:|---:|---:|---:|---:|
| `BuildEntities`, time, at `fa75ba3` | 2.6 | 10 | 42 | 84 | 135 |
| `BuildEntities`, time, at `06962b1` | 5.8 | 26 | 186 | 582 | 1,497 |
| `BuildEntities`, time, now | 2.5 | 9.3 | 36 | 74 | 136 |
| `BuildEntities`, memory, at `fa75ba3` | 2.5 | 11 | 47 | 111 | 195 |
| `BuildEntities`, memory, at `06962b1` | 3.6 | 20 | 120 | 305 | 781 |
| `BuildEntities`, memory, now | 2.4 | 10 | 45 | 108 | 190 |
| `BuildEntities`, thousand objects, at `fa75ba3` | 17 | 66 | 258 | 574 | 1,019 |
| `BuildEntities`, thousand objects, at `06962b1` | 26 | 136 | 814 | 2,454 | 5,409 |
| `BuildEntities`, thousand objects, now | 16 | 64 | 256 | 591 | 1,050 |
| `Resolve`, time, at `fa75ba3` | 4.1 | 20 | 84 | 149 | 263 |
| `Resolve`, time, at `06962b1` | 7.3 | 34 | 205 | 754 | 1,620 |
| `Resolve`, time, now | 4.3 | 17 | 67 | 153 | 266 |

From 64 to 128, all new times and sizes grow by three to five times, those of `06962b1` in the same rows by six to ten.

The earlier corrections still hold:

| Project | `fa75ba3` | `06962b1` | Now |
|---|---:|---:|---:|
| ISSUE-034, `ResolveCalls` with 16,000 procedures and copybooks, time | 3,307 | 37 | 52 |
| The same, memory | not measured | 38 | 45 |
| ISSUE-044, `ResolveDatabase` with 4,000 statements, time | 10,220 | 37 | 37 |
| ISSUE-124, `ResolveCalls` for a chain of 16,000 copybooks with own prototypes, time | not measured | 226 | 87 |
| ISSUE-125, `BuildEntities` with 8,000 constants and copybooks, time | not measured | 133 | 131 |
| 82 small shapes with 5 parts each, `Resolve`, time for all | 9.6 | 12.7 | 9.4 |

### Limits after the correction

The [promise](symbol-resolver.md#what-this-promises-and-what-not) for calls is that the search takes at most about twice as many counted steps as the better one of two ways. It is not about time, and not that every project takes linear time. At `6670988`, large copybooks [broke this promise](#limit-of-the-common-answers). We know no algorithm that does this for every graph of includes. For the constants there is only one way, the shared tables, and no such promise.

| Project, times in milliseconds | `fa75ba3` | `06962b1` | Now |
|---|---:|---:|---:|
| Calls, 4,000 copybooks that include random other ones | 30 | 152 | 105 |
| Calls, 4,000 programs that include three of 60 copybooks with the same 60 names | 11 | 86 | 10 |
| Calls, 4,000 files in one circle that declare every name twice | 80 | 116 | 145 |
| Constants, 4,000 copybooks that include random other ones | 187 | 327 | 332 |
| Constants, 4,000 programs that include three of 60 copybooks with the same 60 names | 113 | 494 | 452 |
| Constants, 96 × 96 copybooks as for ISSUE-128, but each prototype is missing in another copybook | 316 | 653 | 669 |
| The same, and as many other constants whose prototypes are elsewhere | 489 | 2,083 | 2,403 |

In the last four, the names mean something else in different places, so they cannot share an entry. These projects are still two to five times slower than before the shared tables. They need hundreds of copybooks in which damaged constants and prototypes have the same names.

- **Common trees cost more than at `06962b1`.** The walk and the prepared answers are both paid for, so ISSUE-034 takes about 1.4 times as long. The time still grows like the project.
- **Long chains.** `BuildEntities` for the chains of `TestPerformanceConstantChains` takes about as long as at `06962b1`, and still up to 45 % longer than before the shared tables.

### Checks after the correction

We checked a fresh clone of `6670988`. The version, the samples, the format of the reports and all results stayed the same.

| Check | Result |
|---|---|
| Default suite, Windows amd64 and 386 | 21 packages, 8,692 tests passed, 31 skipped, on each |
| Default suite, Linux amd64 | 21 packages, 8,684 tests passed, 9 skipped |
| `model`, `lexer`, `parser/rpgle`, `resolver` and `pipeline`, Linux 386 and Linux amd64 with the race detector | Passed, no data race |
| Integration tests of large projects and of the fuzz tool, Windows | Passed |
| Performance, Windows amd64 | 19 of 19 passed, with unchanged limits |
| Fuzzing of the five packages and the graph, at least 60 s for each target, Windows | 44 of 44 targets passed, 31,043,425 inputs |
| Coverage of `internal/resolver` | 100 % of the statements |
| 138 reference reports | The same bytes and the same hash as before |
| Demo project, compared with the program built from `06962b1` | The same output for all 54 identifiers: 44 valid targets, and 10 source files of programs, which the command line rejects |
| Correctness audit | 182 of 182 scenarios without a difference |
| The new resolver and the one of `06962b1` on the same input | No difference in any entity, dependency, diagnostic or order: more than 60,000 random projects, 572 projects of the benchmarks, and 12 fuzz targets with more than a million runs |
| The new time and memory checks with the code of `06962b1` | They find all three defects |
| 35 deliberate defects in the new code | 31 found by the tests. The other four change no result: one is another way to write the same, one changes only an internal order, and two count some steps of a walk once instead of twice. The first round missed three more, so tests were added or the code was simplified |
| Explorer, Windows | Type check, 780 unit tests passed and 1 skipped, 27 stored files up to date. The explorer did not change |

The archives in [Corrections before 0.1.0](#corrections-before-010) still belong to an older analyzer and must not be published.

## Limit of the common answers

| Issue | Priority | Problem | Correction |
|---|---|---|---|
| **ISSUE-129** | Medium | The [preparation](symbol-resolver.md#two-ways-of-a-search) of common answers may only do as much as the walks. It checked this before each step, but one step entered all names of a file, or merged two whole tables. In projects with thousands of names in one copybook, it did up to 13 times as much as needed. The results were always correct | Each step enters one name or creates one node of a merge, and [goes on later](symbol-resolver.md#limit-of-the-preparation) where it stopped |

The first version of the correction repeated work: if several procedures were interrupted in the same merge, each of them made its own copy. A new test found this before the commit. Now they share the nodes that are not complete yet.

### Steps and time

The two projects come from the review. In A, *N* prototypes are in one copybook, and 3 × *N* procedures include it and call one of them. In B, the copybook has *N* procedures and includes *N* empty files, and 26 procedures call the first one through `extproc`. The limit is that of `TestShorterWay`: 9/4 of the better way and 500 more.

| Project | *N* | Steps, walk alone | Prepared answers alone | Both at `e08f0b5` | Both now | Limit |
|---|---:|---:|---:|---:|---:|---:|
| A | 32 | 287 | 2,252 | 287 | 287 | 1,145 |
| A | 128 | 1,151 | 10,924 | 10,409 | 2,347 | 3,089 |
| A | 1,024 | 9,215 | 111,660 | 107,562 | 18,438 | 21,233 |
| A | 4,096 | 36,863 | 512,044 | 495,658 | 73,825 | 83,441 |
| B | 32 | 909 | 2,620 | 3,231 | 1,793 | 2,545 |
| B | 128 | 3,405 | 12,156 | 14,687 | 6,690 | 8,161 |
| B | 1,024 | 26,701 | 120,956 | 141,407 | 52,452 | 60,577 |
| B | 4,096 | 106,573 | 548,988 | 630,879 | 209,095 | 240,289 |

The program of the review has no `OTHER.rpgle` and no second copybook in A, so its numbers differ slightly. With *N* = 32, this is enough to begin the preparation there, which exceeded the limit, too.

Time and allocated memory for all calls, with the start of the resolver, as means of 20 calls in one run on Windows amd64:

| Project | *N* | Walk alone | Both at `e08f0b5` | Both now | New nodes at `e08f0b5` | Now |
|---|---:|---:|---:|---:|---:|---:|
| A | 32 | 0.2 ms, 0.2 MB | 0.3 ms, 0.2 MB | 0.3 ms, 0.2 MB | 0 | 0 |
| A | 128 | 1.0 ms, 0.6 MB | 1.1 ms, 0.6 MB | 1.1 ms, 0.6 MB | 1,024 | 16 |
| A | 1,024 | 8.4 ms, 5.2 MB | 9.0 ms, 5.5 MB | 9.1 ms, 5.2 MB | 11,264 | 121 |
| A | 4,096 | 38 ms, 21.5 MB | 41 ms, 23.1 MB | 39 ms, 21.9 MB | 53,248 | 507 |
| A | 16,384 | 184 ms, 89.7 MB | 193 ms, 96.8 MB | 186 ms, 91.2 MB | 245,760 | 1,995 |
| B | 32 | 0.1 ms, 0.0 MB | 0.1 ms, 0.1 MB | 0.1 ms, 0.1 MB | 192 | 12 |
| B | 128 | 0.1 ms, 0.1 MB | 0.2 ms, 0.1 MB | 0.2 ms, 0.1 MB | 1,024 | 24 |
| B | 1,024 | 1.1 ms, 0.4 MB | 1.8 ms, 0.9 MB | 1.5 ms, 0.7 MB | 11,264 | 143 |
| B | 4,096 | 4.7 ms, 1.7 MB | 7.3 ms, 4.1 MB | 6.2 ms, 3.1 MB | 53,248 | 520 |
| B | 16,384 | 22 ms, 6.8 MB | 33 ms, 17.6 MB | 24 ms, 12.6 MB | 245,760 | 2,040 |

What is left between the walk and both ways is mostly the reading of all files and declarations before the first action.

The earlier corrections, as means of 5 to 10 calls:

| Project | `e08f0b5` | Now |
|---|---:|---:|
| ISSUE-034, `ResolveCalls` with 16,000 procedures and copybooks | 51 ms, 45 MB | 51 ms, 47 MB |
| ISSUE-044, `ResolveDatabase` with 4,000 statements | 53 ms, 39 MB | 47 ms, 39 MB |
| ISSUE-124, `Resolve` for a chain of 16,000 copybooks with own prototypes | 649 ms, 417 MB | 605 ms, 417 MB |
| ISSUE-125, `BuildEntities` with 4,000 constants and copybooks | 61 ms, 59 MB | 70 ms, 59 MB |
| ISSUE-126, `ResolveCalls` with *k* = 96 and 128 | 6.1 and 9.9 ms, 1.3 and 1.9 MB | 4.7 and 10 ms, 1.3 and 1.9 MB |
| ISSUE-127, `ResolveCalls` with *k* = 96 and 128 | 30 and 52 ms, 17 and 34 MB | 24 and 48 ms, 17 and 34 MB |
| ISSUE-128, `BuildEntities` with *k* = 96 and 128 | 93 and 171 ms, 108 and 190 MB | 87 and 149 ms, 108 and 190 MB |

Such differences between two runs are normal on this computer. For ISSUE-125, we alternated the programs four times with 8,000 constants: the medians were 154 and 154 ms.

### Checks of the limit

We checked a fresh clone of `af26c1f`. The version, the samples, the format of the reports and all results stayed the same.

| Check | Result |
|---|---|
| Default suite, Windows amd64 and 386 | 21 packages, 8,696 tests passed, 31 skipped, on each |
| Default suite, Linux amd64 | 21 packages, 8,688 tests passed, 9 skipped |
| `model`, `lexer`, `parser/rpgle`, `resolver` and `pipeline`, Linux 386 and Linux amd64 with the race detector | Passed, no data race |
| Integration tests of large projects, Windows | Passed |
| Performance, Windows amd64 | 19 of 19 passed, with unchanged limits |
| Fuzzing of `resolver`, `pipeline` and `graph`, at least 60 s for each target, Windows | 30 of 30 targets passed, 12,496,431 inputs |
| Coverage of `internal/resolver` | 100 % of the statements |
| 138 reference reports | The same bytes and the same hash as before |
| Demo project, compared with the program built from `6670988` | The same output for all 54 identifiers |
| Correctness audit | 182 of 182 scenarios without a difference |
| Walks alone, prepared answers alone and both ways | The same calls, diagnostics and order for all shapes and 600 random projects, half of them with up to 400 names in a file |
| The new resolver and the one of `e08f0b5` on the same input | No difference in any entity, dependency, diagnostic or order: more than 30,000 random projects, many of them with hundreds of names in a file, 572 projects of the benchmarks, and 12 fuzz targets with 950,000 runs |
| The test of the review and the new checks of the limit | They fail with the code of `e08f0b5` and pass now |
| 32 deliberate defects in the limit, the interruptions and the merges | All found by the tests. The first round missed four: two showed conditions that were not needed, and for the others a check was added |
| Explorer, Windows | Type check, 780 unit tests passed and 1 skipped, 27 stored files up to date. The explorer did not change |

### ISSUE-130: A test does not notice an early preparation

**Corrected.** Priority: low. This was a defect of a test, not of the analyzer. `TestLimitOfPreparation` went on to the next project if the preparation had begun too early, so a wrong start passed. It also allowed one level more than the tables have if the number of lists is a power of two.

Now an early start is an error, and the [exact bound](symbol-resolver.md#limit-of-the-preparation) is checked. `TestStartOfPreparation` checks 13 sizes from 0 to 4,097 lists. All 15 deliberate mistakes in these limits are found.

## Libraries and licenses

This inventory describes the files reviewed during the audit. It does not provide legal advice.

**Command line.** `go.mod` requires no module, and the program contains only packages of LegacyScope and of the Go library. That library is under the license BSD-3-Clause. Its text is in every archive as `LICENSE-Go`, see [Release](release.md#license-of-go).

**Explorer.** `package-lock.json` contains 121 packages: 8 direct and 20 indirect ones for production, and 93 for the development, 8 of them direct. All come from `registry.npmjs.org` and have a checksum. The build writes the libraries that it really uses to `licenses.md`:

| Library | Version | Purpose | License | In the build | Text in `licenses.md` |
|---|---|---|---|---|---|
| **`@fontsource-variable/inter`** | 6.0.1 | Font of the interface | OFL-1.1 | Yes | Yes |
| **`@fontsource-variable/jetbrains-mono`** | 6.0.1 | Font for names and code | OFL-1.1 | Yes | Yes |
| **`@xyflow/react`** | 13.1.0 | React Flow: the interactive graph | MIT | Yes | Yes |
| **`elkjs`** | 0.12.2 | Layout of the graph | EPL-2.0 or GPL-3.0-or-later. The explorer uses EPL-2.0 | Yes, in a file of its own | Yes, with the place of the source code |
| **`lucide-react`** | 1.96.0 | Icons | ISC | Yes | Yes |
| **`react`** | 19.3.1 | Interface | MIT | Yes | Yes |
| **`react-dom`** | 19.3.1 | Interface | MIT | Yes | Yes |
| **`zod`** | 4.6.7 | Format of reports | MIT | Yes | Yes |
| `@xyflow/system` | 1.0.2 | Used by React Flow | MIT | Yes | Yes |
| `classcat` | 5.0.5 | Used by React Flow | MIT | Yes | Yes |
| `react-compiler-runtime` | 1.0.0 | Used by React Flow | MIT | Yes | Yes, from a copy in this repository |
| `zustand` | 5.1.1 | Used by React Flow | MIT | Yes | Yes |
| `d3-color` | 3.1.1 | Moving and zooming, used by React Flow | ISC | Yes | Yes |
| `d3-dispatch` | 3.0.2 | The same | ISC | Yes | Yes |
| `d3-drag` | 3.0.1 | The same | ISC | Yes | Yes |
| `d3-ease` | 3.0.2 | The same | BSD-3-Clause | Yes | Yes |
| `d3-interpolate` | 3.0.2 | The same | ISC | Yes | Yes |
| `d3-selection` | 3.0.1 | The same | ISC | Yes | Yes |
| `d3-timer` | 3.0.2 | The same | ISC | Yes | Yes |
| `d3-transition` | 3.0.2 | The same | ISC | Yes | Yes |
| `d3-zoom` | 3.0.1 | The same | ISC | Yes | Yes |
| `scheduler` | 0.28.0 | Used by React | MIT | Yes | Yes |
| `@types/d3-*`, 6 packages | 3.0.4 to 3.1.3 | Types for the compiler | MIT | No | Not necessary |

Bold entries are direct dependencies. Versions and licenses come from the installed packages.

- **Fonts.** The OFL allows them as a part of an application if its text stays with them. Neither font reserves its name.
- **ELK.js and `react-compiler-runtime`:** the build [completes and checks](../frontend/README.md#licenses-of-the-libraries) their notices.
- **Code inside of ELK.js:** GWT, Guava, EMF for GWT and Xbase, see [Third-party notices](third-party-notices.md).

## New defects

### ISSUE-093: Screenshots show the version

**Corrected.** Priority: low. All six screenshots in `docs/images/` showed `LegacyScope 0.1.0-dev` in the footer. No test detects a stale screenshot, so the [release procedure](release.md#screenshots) includes a manual refresh.

They were taken again with version `0.1.0`. A trial with `0.1.0-dev` first reproduced the old images pixel for pixel. The new ones differ from them only in the version.

### ISSUE-094: Incomplete license notices in the built explorer

**Corrected.** Priority: medium. `licenses.md` in the built explorer had two gaps:

- `react-compiler-runtime` had only a heading, because its package contains no license file. The MIT license requires the copyright notice and the text.
- ELK.js had its text, but no statement where its source code is. Section 3.1 of the EPL-2.0 requires one from everybody who distributes the program in another form.

Now `npm run build` adds both and fails if a notice is not complete; see [Explorer](../frontend/README.md#licenses-of-the-libraries).

### ISSUE-095: The archives contain no license of Go

**Corrected.** Priority: high. The programs contain the Go library. Its license requires that its copyright notice, conditions and disclaimer are reproduced "in the documentation and/or other materials provided with the distribution". An archive contained only the program, the license of LegacyScope and a guide:

```bash
tar -xzf legacyscope_0.1.0-dev_linux_amd64.tar.gz
grep -c "The Go Authors" LICENSE README.md     # 0 in both
```

Every archive now includes `LICENSE-Go` from the active Go installation. A missing or empty license stops the build before compilation.

### ISSUE-096: The check of the archives accepts damaged ones

**Corrected.** Priority: medium. `TestArtifacts` accepted archives with a wrong text in `LICENSE`, with two entries `LICENSE`, and with the permissions 666 instead of 644, if `checksums.txt` matched them. It had put the entries into a map, where a repeated name replaces the first one, and kept only whether a file can be executed. The archives themselves were correct.

Now it compares the entries as they are stored. `TestMalformedArchives` damages archives in 18 ways, each as ZIP and as TAR.GZ, and all of them are rejected; see [Release](release.md#checking-the-archives).

### ISSUE-097: Code of others inside of ELK.js

**Corrected.** Priority: medium. ELK.js is generated from Java, and its worker also contains parts of GWT and Guava (Apache License 2.0), EMF for GWT (EPL-1.0) and Xbase (EPL-2.0). Two of them contain code of Apache Harmony, Android and Apache Xerces in turn. Neither the package `elkjs` nor its worker names them, so `licenses.md` did not either.

Now the section of ELK.js names them, with their versions, source code, licenses and notices. [Third-party notices](third-party-notices.md) lists where every statement comes from. The list belongs to exactly one worker: the build stops for any other one.

What [remains uncertain](third-party-notices.md#uncertainties) are the versions, which only the build file of ELK.js names, the version of Apache Harmony that GWT took over, and fragments that tools such as Browserify write into the files.

### ISSUE-098: Damaged license texts are accepted

**Corrected.** Priority: medium. The build looked only at the beginning and the end of the stored license of React. It accepted a missing paragraph, a changed character, `shall be excluded` instead of `shall be included`, another middle, and invalid UTF-8.

The build verifies each stored license text against an approved SHA-256. See [stored texts](../frontend/README.md#stored-texts).

### ISSUE-099: The check of the layout worker accepts another file

**Corrected.** Priority: low. The build looked for the approved worker of ELK.js among all files that it creates. If the approved file was also there under another name, a changed worker was accepted.

The build now follows the worker import and verifies that the generated code references exactly one matching asset.

### ISSUE-100: No notices for the code of build tools

**Corrected.** Priority: low. The built explorer contains code of `browser-pack`, `umd`, Babel, Rolldown and Vite. Their licenses, all MIT, were not in `licenses.md`. The check of the origin added two more names: esbuild, from which Rolldown took its functions, and es-module-shims, from which Vite took the code that loads modules in advance.

Now `licenses.md` names all of them; see [Third-party notices](third-party-notices.md#code-of-build-tools).

### ISSUE-101: A project named "Loading…" stops a test

**Corrected, low priority.** The tests used to wait for "Loading…" to disappear from the entire page. A project or file with that name kept the tests waiting even after the report had loaded. Tests now check the loading indicator next to the report controls, including when reloading the demo.

### ISSUE-102: An unknown module is taken for a known build tool

**Corrected.** Priority: low. The build of the explorer accepted any module that a tool had added if its code contained a text of a known one, such as `MODULE_NOT_FOUND`. Code without a checked license could have got into the page. The page never contained such code.

Now only the [exact identifier](third-party-notices.md#code-of-build-tools) proves where an added module comes from. The texts are used only for ordinary files. The 23 built files, including `licenses.md`, stayed the same.

### ISSUE-103: One damaged package stops all fuzzing

**Corrected.** Priority: medium. The weekly workflow tests its fuzz tool before it uses it. This test also looked for the targets of the whole repository, so an error in any package ended the job before the first target. The job was red, but the results of all other targets were missing.

Now the test of the tool uses only projects of its own. The tool compares the targets with the source files itself, tests all that it knows, and fails at the end.

### ISSUE-104: Fuzz results overwrite each other

**Corrected.** Priority: medium. The results of the packages `a/b` and `a_b` had the same name, so the second failure replaced the first one. The results of a target in the root of the module began with a dot, and GitHub does not upload such files. No package of this repository was concerned.

Now every target has a [place of its own](continuous-integration.md#results-of-a-run).

### ISSUE-105: The check of the list of fuzz targets has gaps

**Corrected.** Priority: medium. The check compared the list of Go with a search by a regular expression. It did not see a target if `testing` was imported under another name, so a target behind a build tag could be missing without an error. It also rejected correct targets in the root of the module.

Now the files are read with the parser of Go, and the fuzz tool makes the comparison in every run. All 47 targets were on the list before and are on it now.

### ISSUE-106: The output of a package is taken for a fuzz target

**Corrected.** Priority: medium. The tool took every line of `go test -list` that begins with `Fuzz` for a target. If a package printed `FuzzStatus` when it started, the tool tested a target that does not exist. `Fuzz:` was not possible as the name of a file on Windows, so the run ended without a summary. A text without an end of the line, such as `loading `, hid a real target. No package of this repository prints anything there.

Now the names come only from the source files; see [Fuzzing](continuous-integration.md#fuzzing).

### ISSUE-107: A release accepts incomplete results of the checks

**Corrected.** Priority: medium. The summary of a release only looked for results other than `success`. It did not know which jobs exist, so `browser=success` alone was enough for the whole CI, and so were unknown, repeated and empty names. The workflow has always named all eleven jobs, but a line that is deleted by mistake would not have been noticed.

The release check now requires every expected job exactly once. A test compares the list with both workflows.

### ISSUE-108: An example in the changelog is taken for a section

**Corrected.** Priority: medium. The check of the changelog read every line for itself. A section in a block of code or in a comment was therefore accepted, although a reader sees none, and a comment was enough as a description.

The check skips fenced examples, HTML comments and indented code. It handles a subset of Markdown. See [changelog examples](continuous-integration.md#examples-in-the-changelog) for the limits.

### ISSUE-109: A build is compared with itself

**Corrected.** Priority: medium. `go run ./tools/release compare` accepted the same directory twice, and reported the same bytes in all files. The workflow has always named two directories, but a mistake there would have made the comparison useless.

The comparison rejects paths that resolve to the same directory. Before downloading either build, the workflow checks that GitHub assigned distinct artifact IDs.

### ISSUE-110: Examples in list items of the changelog

**Corrected.** Priority: medium. After ISSUE-108, a block of code directly behind the mark of a list item (`- ` and then the three characters) was still not recognized. A section inside of it was accepted, and its last line was taken for the beginning of another block, so a real section after it was refused.

Now such blocks are recognized, with the place where their item ends. The expected results of the test were compared with another parser of Markdown, the one that belongs to the source code of Go.

### ISSUE-111: The test of the release workflow does not see its steps

**Corrected.** Priority: low. The test for ISSUE-109 read how the steps are defined, but not where they are used. It did not notice a job without the check of the numbers, or one that loaded the same files twice. The workflow itself was correct.

The test now checks file handling in all three jobs and detects 28 kinds of mistakes.

### ISSUE-112: Damaged text in this report

**Corrected.** Priority: low. An edit on 29 December 2026 dropped the paragraph on copyright and Git history, along with two table rows. It repeated two introductions and merged the text that followed into the tables. A later change saved a dash and two ellipses in the wrong encoding.

The missing content is back, and the characters are correct. No other tracked text file contained such characters.

### ISSUE-113: Unit tests of the explorer time out on a busy computer

**Corrected.** Priority: low. 22 tests ran the script that creates reports, and each of them started two to six processes one after the other. Windows needs about 0.1 seconds for the start of Node.js, but several seconds while other programs use all processors. The tests then exceeded the five seconds that Vitest allows. The results of the script were correct.

The commands of the script are functions now, and most checks [need no process](../frontend/README.md#tests-of-the-report-scripts). Twelve tests still start real processes, eleven of them with the script itself. They and two other files that start programs have a limit that follows from the measurements. The script itself now ends a program that hangs.

### ISSUE-114: Installation continues after a failed checksum

**Corrected.** Priority: medium. The installation examples in the README were separate commands. After a wrong or missing checksum, a pasted example went on to extract and start the program. The PowerShell example did not compare the checksums at all. On Linux, `sha256sum --ignore-missing` could report success for another archive.

Each example is now one block that stops at the first error and leaves the terminal open. It needs exactly one entry with the right SHA-256, and does not use an existing `legacyscope` directory. We passed the examples, unchanged from the README, to running shells, with intact, damaged and missing files: Bash and zsh on Linux, and PowerShell 5.1 and 7 on Windows. The macOS example ran on Linux with a stand-in for the program. It has yet to run on macOS.

## Open limitations

| Problem | Effect | What users are told | Priority | Blocks 0.1.0 |
|---|---|---|---|---|
| **Notices of ELK.js:** a few facts are [not certain](third-party-notices.md#uncertainties) | A notice could name a wrong version or miss a small fragment | [Third-party notices](third-party-notices.md) | Low | No |
| Whether two release runs, or two attempts of one run, can mix their files was not tried. Release CI has run once | A summary could describe files of another attempt. A proof for another archive is refused | [Continuous integration](continuous-integration.md#what-was-checked-and-what-was-not) | Low | No |
| Copybooks that include random selections of each other, or the same names in dozens of copybooks in changing order | The result is correct. The analysis can take [several times as long](#limits-after-the-correction) as for ordinary projects of this size | [Symbol resolver](symbol-resolver.md#shared-tables) | Low | No |
| `helper (1);` in the line after a damaged `dcl-c`, without a visible procedure or prototype `HELPER` | The line is [taken for a constant](rpgle-parser.md#constants-with-a-value-in-parentheses). This one call gets no `UNKNOWN_SYMBOL`; later calls do | [RPGLE parser](rpgle-parser.md#constants-with-a-value-in-parentheses) | Low | No |
| Values that pass through variables, logical files and views, tables with several names | Missing dependencies **without a diagnostic**, also with `complete: true` | README, changelog, MVP scope | High | No, but it must stay visible |
| No check with a compiler of IBM i | Valid code can be reported as damaged, and the other way round | README, changelog, audit | High | No |
| No check with production projects | The numbers of the audit say nothing about real code | README, changelog, audit | High | No |
| Programs are not signed | Windows and macOS warn or refuse to start them | Changelog, guide in the archive, [Release](release.md#platforms) | Medium | No |
| Only Chromium was tested | Errors in Firefox and Safari | Changelog, [Explorer](../frontend/README.md#quick-start) | Medium | No |
| Git Bash changes a project name such as `/Northstar` | The report has another name; its results are correct | [Visual impact analysis](visual-impact-analysis.md#reports-of-users) | Low | No |

## Continuous integration

The [workflow definitions](continuous-integration.md) cover three groups of checks. All of them have [passed on GitHub](#checks-on-github).

| Group | When | Purpose |
|---|---|---|
| CI | Pull requests targeting `main` and pushes to `main` | Check each change before merging |
| Extended CI | Weekly and on demand | Check concurrency, large projects, fuzz targets and performance |
| Release CI | On demand or when a version tag is pushed | Verify the full matrix and release archives. Publication is manual |

### Long

[Extended checks](continuous-integration.md#extended-checks) cover the race detector, large projects on Linux and Windows, the explorer, all 56 fuzz targets and performance regressions. Browser automation currently covers Chromium.

### Release

[Release CI](continuous-integration.md#release-checks) verifies the version, tag, changelog and stored reports. It runs both other workflows, compares archives built on Linux and Windows byte for byte, then runs the binaries on Windows, Linux and macOS on amd64 and arm64. The maintainer reviews the verified bundle before [publishing](release.md#publishing).

The rehearsal started the four programs that we could only inspect locally.

### Rules

- Actions of others are fixed to a commit, and jobs can only read the repository. No job needs a secret.
- The versions of Go and Node.js are fixed, because the bytes of the archives depend on Go.
- A test is never repeated until it passes.

## Verdict

[LegacyScope 0.1.0](https://github.com/gagharutyunyan1993/LegacyScope/releases/tag/v0.1.0) was released under MIT with the [known limitations](#open-limitations).

The [initial CI run](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52910430536) passed after one retry of the Windows job. The Go runtime had stopped during a nil pointer test with a stack error consistent with [Go issue 81238](https://github.com/golang/go/issues/81238).

Both the [candidate](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52912238946) and [tag](https://github.com/gagharutyunyan1993/LegacyScope/actions/runs/52921194972) passed all 22 jobs on their first attempts. Each run started the six binaries on their target platforms and tested all 56 fuzz targets. The six archives and `checksums.txt` matched the [local build](#archives) byte for byte. The published files have the same SHA-256 checksums.
