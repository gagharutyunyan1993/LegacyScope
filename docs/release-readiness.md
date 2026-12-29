# Release Readiness of 0.1.0

This document answers one question: can LegacyScope be published as version 0.1.0? It records what was checked on 28 December 2026, what was not checked, and what has to happen first. The [verdict](#verdict) is at the end.

All checks used the commit `a8d7fdb` with the version `0.1.0-dev`, in fresh clones. Afterwards only the release tool, the licenses in the built explorer, tests and documents were changed; [Changes after the audit](#changes-after-the-audit) lists what was checked again.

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

Only files in Git count, so libraries, caches, programs and results of builds are left out. Lines are all lines, with comments and empty ones.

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

All 1,745 versions of files in the whole history were searched, not only the current ones. The only files that were ever deleted are 14 empty `.gitkeep` files, so the history hides nothing in deleted files.

| Looked for | Result |
|---|---|
| Private keys, tokens of known services, passwords, addresses with a password | None. One test contains an invented value in an assignment, to prove that messages do not repeat it: `backend/internal/pipeline/notice_test.go` |
| `.env`, local configuration, files of editors, instructions for tools | None |
| Absolute paths of a developer | None. Two tests contain invented paths: `notice_test.go` and `backend/cmd/legacyscope/protect_test.go` |
| Personal data in files | None. One audit scenario contains an address at `example.com` |
| Sources of a company or a person | None. All RPGLE sources were written for this project |
| Temporary files, programs, archives | None. The only files that are no text are the six images in `docs/images/` and `BROKEN.rpgle`, a test file that is damaged on purpose |
| Generated reports | Only the 27 stored reports of the explorer |

The metadata of Git is public as well after a publication. Every commit contains the name and the email address of its author, the same ones in the whole history. The author has to decide whether they may become public **before** the first push, because the history can hardly be changed afterwards.

A search with patterns finds usual formats only. It is no proof that there is no secret.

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

The builds of the explorer are equal because `package-lock.json` fixes all libraries. This is an observation and no promise: other systems and versions of Node.js were not compared.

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

On Windows, tests of symbolic links and permissions are skipped, because they need special rights; on Linux they pass. On Linux, two tests are skipped that need Go; on Windows they pass. In both, `TestExportReport` is skipped, because it is the generator for `test:large`, and eight seeds of fuzz targets do not apply.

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

A separate copy was changed to `0.1.0` with the [release procedure](release.md#preparing-a-version). Before the stored reports were created again, `npm test` failed with 15 errors, as it should. Afterwards exactly 27 files were different, each in one line: 15 versions and 12 checksums. All 171 impact results were the same, and so were all entities, dependencies, diagnostics and evidence. The default suite of Go, the unit tests and the build of the explorer passed. The way back to `0.1.0-dev` gives the original bytes.

### Not checked

- The programs for macOS (amd64, arm64), Linux arm64 and Windows arm64 were **never started**. Their format, architecture, settings and archives were checked.
- Windows and Linux other than the two systems above, and all tests on macOS.
- Firefox, Safari and Edge, and the browser tests on Linux. Linux was [checked later](#changes-after-the-audit).
- New inputs for the 47 fuzz targets. Their stored seeds are a part of the default suite.
- Known vulnerabilities of the Go library, with a tool such as `govulncheck`. For the explorer, `npm ci` reported none.
- The README on GitHub itself. It was only rendered locally with the styles of GitHub.

### Changes after the audit

ISSUE-094 to ISSUE-101 and ISSUE-103 to ISSUE-111 were corrected afterwards. The analyzer, the source code of the explorer, the samples, the libraries and the version are the same. The tables above still show the state of `a8d7fdb`.

**Release archives.** The commit `354a589` was checked again, as far as the change concerns it:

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

**Licenses of the explorer.** The commit `60e73fc` was checked again:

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

**Libraries inside of ELK.js, and stored license texts.** The commit `cf4f300` was checked again:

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

**Browser tests on Linux.** They ran there for the first time while the [workflow](continuous-integration.md) was written. One of 145 failed in some runs, and another one failed once on Windows. The explorer was correct, and the tests read it too early:

- After opening a report, 24 tests did not wait until the page showed it. If the file was read 400 ms later, they used the report before. Now opening a report in a test waits for the end of the loading.
- After a change of the filters, React Flow measures the objects in the next picture and only then draws the connections. A test could read the page in between, when a user cannot see it. Now it waits for the picture.

With the commit `ef917d2`, all 145 passed in two complete runs on Linux and two on Windows. If the graph is made empty on purpose during a change, the corrected tests still fail.

**Worker of ELK.js, code of build tools, and opening a report in a test.** The commit `dd06506` was checked again:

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

The first complete run on Windows found another test that did not wait: after "Load demo", three tests could press a button of the project before. With a file that is read 400 ms later, all three failed. They wait now, and the runs above are later.

## Libraries and licenses

This section lists facts about the licenses and is no legal advice.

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

The direct libraries are bold. Versions and licenses are those of the installed packages.

- **Fonts.** The OFL allows them as a part of an application if its text stays with them. Neither font reserves its name.
- **ELK.js and `react-compiler-runtime`:** the build [completes and checks](../frontend/README.md#licenses-of-the-libraries) their notices.
- **Code inside of ELK.js:** GWT, Guava, EMF for GWT and Xbase, see [Third-party notices](third-party-notices.md).

## New defects

### ISSUE-093: Screenshots show the version

Priority: low. The bottom line of the explorer contains the version of the report, so all six images in `docs/images/` show `LegacyScope 0.1.0-dev`. No test can notice that they are old. The [release procedure](release.md#screenshots) now contains this step.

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

Now every archive contains the text as `LICENSE-Go`. It comes from the Go that compiles the programs; without it, the tool builds nothing.

### ISSUE-096: The check of the archives accepts damaged ones

**Corrected.** Priority: medium. `TestArtifacts` accepted archives with a wrong text in `LICENSE`, with two entries `LICENSE`, and with the permissions 666 instead of 644, if `checksums.txt` matched them. It had put the entries into a map, where a repeated name replaces the first one, and kept only whether a file can be executed. The archives themselves were correct.

Now it compares the entries as they are stored. `TestMalformedArchives` damages archives in 18 ways, each as ZIP and as TAR.GZ, and all of them are rejected; see [Release](release.md#checking-the-archives).

### ISSUE-097: Code of others inside of ELK.js

**Corrected.** Priority: medium. ELK.js is generated from Java, and its worker also contains parts of GWT and Guava (Apache License 2.0), EMF for GWT (EPL-1.0) and Xbase (EPL-2.0). Two of them contain code of Apache Harmony, Android and Apache Xerces in turn. Neither the package `elkjs` nor its worker names them, so `licenses.md` did not either.

Now the section of ELK.js names them, with their versions, source code, licenses and notices. [Third-party notices](third-party-notices.md) lists where every statement comes from. The list belongs to exactly one worker: the build stops for any other one.

What [remains uncertain](third-party-notices.md#uncertainties) are the versions, which only the build file of ELK.js names, the version of Apache Harmony that GWT took over, and fragments that tools such as Browserify write into the files.

### ISSUE-098: Damaged license texts are accepted

**Corrected.** Priority: medium. The build looked only at the beginning and the end of the stored license of React. It accepted a missing paragraph, a changed character, `shall be excluded` instead of `shall be included`, another middle, and invalid UTF-8.

Now every stored text must have an approved SHA-256; see [Explorer](../frontend/README.md#stored-texts).

### ISSUE-099: The check of the layout worker accepts another file

**Corrected.** Priority: low. The build looked for the approved worker of ELK.js among all files that it creates. If the approved file was also there under another name, a changed worker was accepted.

Now the build checks the file that comes from the import of the worker, and that the code uses it. No such file, or more than one, is an error.

### ISSUE-100: No notices for the code of build tools

**Corrected.** Priority: low. The built explorer contains code of `browser-pack`, `umd`, Babel, Rolldown and Vite. Their licenses, all MIT, were not in `licenses.md`. The check of the origin added two more names: esbuild, from which Rolldown took its functions, and es-module-shims, from which Vite took the code that loads modules in advance.

Now `licenses.md` names all of them; see [Third-party notices](third-party-notices.md#code-of-build-tools).

### ISSUE-101: A project named "Loading…" stops a test

**Corrected.** Priority: low. The browser tests waited until the text "Loading…" was nowhere on the page. A report of a project or a file with this name therefore failed. The explorer itself was correct. Now the tests look only next to the buttons that open a report, and wait in the same way when the demo project is loaded again.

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

Now every expected job must be there exactly once. A test compares the list with both workflows.

### ISSUE-108: An example in the changelog is taken for a section

**Corrected.** Priority: medium. The check of the changelog read every line for itself. A section in a block of code or in a comment was therefore accepted, although a reader sees none, and a comment was enough as a description.

Now blocks of code, comments and indented code are recognized. This is no complete parser of Markdown: it knows what a changelog needs.

### ISSUE-109: A build is compared with itself

**Corrected.** Priority: medium. `go run ./tools/release compare` accepted the same directory twice, and reported the same bytes in all files. The workflow has always named two directories, but a mistake there would have made the comparison useless.

Now two paths to one directory are an error, however they are written, and the workflow makes sure that GitHub has given two different numbers to the files of the builds.

### ISSUE-110: Examples in list items of the changelog

**Corrected.** Priority: medium. After ISSUE-108, a block of code directly behind the mark of a list item (`- ` and then the three characters) was still not recognized. A section inside of it was accepted, and its last line was taken for the beginning of another block, so a real section after it was refused.

Now such blocks are recognized, with the place where their item ends. The expected results of the test were compared with another parser of Markdown, the one that belongs to the source code of Go.

### ISSUE-111: The test of the release workflow does not see its steps

**Corrected.** Priority: low. The test for ISSUE-109 read how the steps are defined, but not where they are used. It did not notice a job without the check of the numbers, or one that loaded the same files twice. The workflow itself was correct.

Now the test describes the steps of the three jobs that use the files, and finds 28 kinds of mistakes there.

## Open limitations

| Problem | Effect | What users are told | Priority | Blocks 0.1.0 |
|---|---|---|---|---|
| **Holder in `LICENSE`** is the placeholder "LegacyScope contributors" | It is not decided who gives the license | Nothing | High | **Yes**, a decision |
| Name and email address of the author in the metadata of Git | Public forever after the first push | Nothing | High | **Yes**, a decision |
| **ISSUE-093:** version in the screenshots | Images show an old version | Nothing | Low | No, a step of the release |
| **Notices of ELK.js:** a few facts are [not certain](third-party-notices.md#uncertainties) | A notice could name a wrong version or miss a small fragment | [Third-party notices](third-party-notices.md) | Low | No |
| **ISSUE-102:** the build of the explorer accepts an unknown virtual module as a known tool if its code contains one of the known texts (`frontend/scripts/licenses.ts`) | Code of a new build tool could get into the page without its license. The present build contains no unknown module | Nothing | Low | No, but it must be corrected before the explorer is hosted publicly. Virtual modules must be recognized only by their identifier |
| Whether two release runs, or two attempts of one run, can mix their files was not tried | A summary could describe files of another attempt. A proof for another archive is refused | [Continuous integration](continuous-integration.md#what-was-checked-and-what-was-not) | Low | No, but it must be tried with the first rehearsals |
| The workflows of GitHub have never run | The first run can fail for reasons that no local check shows | [Continuous integration](continuous-integration.md#what-was-checked-and-what-was-not) | Medium | No, but it should pass before a release |
| **ISSUE-066:** a copybook with only subfields | Wrong `UNKNOWN_SYMBOL`, and `complete` is `false` although nothing is missing | README, changelog, [MVP scope](mvp-scope.md#known-limitations), [audit](correctness-audit.md#known-defects) | Medium | No, the error is on the safe side |
| **ISSUE-034:** thousands of different copybooks that lead to the same large tree | Calls are resolved in quadratic time; the result is correct | [MVP scope](mvp-scope.md#planned-for-v020) | Low | No |
| **ISSUE-038:** `x char(` and `end-ds;` on the next line | A second `SYNTAX_ERROR` for damaged code | MVP scope | Low | No |
| **ISSUE-040:** two `dcl-f` with one name in one scope | Both create dependencies, although the second one is invalid | MVP scope | Low | No |
| **ISSUE-044:** hundreds of statements in one line with the same table and many schemas | Quadratic time; the result is correct | MVP scope | Low | No |
| `dcl-c` with the name and `(1)` on the next line | The constant is taken for a call | MVP scope | Low | No |
| Values that pass through variables, logical files and views, tables with several names | Missing dependencies **without a diagnostic**, also with `complete: true` | README, changelog, MVP scope | High | No, but it must stay visible |
| No check with a compiler of IBM i | Valid code can be reported as damaged, and the other way round | README, changelog, audit | High | No |
| No check with production projects | The numbers of the audit say nothing about real code | README, changelog, audit | High | No |
| Programs are not signed | Windows and macOS warn or refuse to start them | Changelog, guide in the archive, [Release](release.md#platforms) | Medium | No |
| macOS, Linux arm64 and Windows arm64: never started | Errors that only appear on these systems | Changelog, [Release](release.md#platforms) | Medium | No, but the [release checks](continuous-integration.md#release-checks) start them, and must pass before a release |
| Only Chromium was tested | Errors in Firefox and Safari | Changelog, [Explorer](../frontend/README.md#quick-start) | Medium | No |
| Git Bash changes a project name such as `/Northstar` | The report has another name; its results are correct | [Visual impact analysis](visual-impact-analysis.md#reports-of-users) | Low | No |

## Continuous integration

All three groups exist as [workflows](continuous-integration.md) that GitHub has not run yet.

| Group | When | Purpose |
|---|---|---|
| Fast, exists | Every pull request and every push to `main` | Is the change correct? Must pass before a merge |
| Long, exists | Once a week, and by hand | Rare inputs and the time. A failure creates work, but blocks nothing |
| Release, exists | By hand or for a tag | The complete matrix and the archives. It publishes nothing by itself |

### Long

The [extended checks](continuous-integration.md#extended-checks): the race detector, large projects on Linux and Windows and in the explorer, all 47 fuzz targets, and all performance checks. The browser tests with Firefox and WebKit can be added as soon as these browsers are supported.

### Release

The [release checks](continuous-integration.md#release-checks) make sure that the version, the tag, the changelog and the stored reports agree, run both groups above, build the archives on Linux and Windows, compare all bytes, and start the programs on Windows, Linux and macOS, each on amd64 and arm64. The files are kept only if everything has passed. A person looks at them and [publishes them](release.md#publishing).

The first rehearsal will close the largest gap of today: the programs that were never started.

### Rules

- Actions of others are fixed to a commit, and jobs can only read the repository. No job needs a secret.
- The versions of Go and Node.js are fixed, because the bytes of the archives depend on Go.
- A test is never repeated until it passes.

## Verdict

**NOT READY** to publish today, because two decisions are open. Neither of them concerns the analysis.

What speaks for a release: every check of the matrix passed on Windows and Linux, all control numbers are as expected, both builds are reproducible, a search of the whole history found no secret, the archives contain the license of Go, and the known defects make results more careful, not less.

What prevents it:

1. The holder in `LICENSE` must be decided.
2. The author must decide whether the name and the email address in the history of Git may become public.

As soon as both are settled, and the [release procedure](release.md#preparing-a-version) was carried out, the verdict is **READY WITH KNOWN LIMITATIONS**. The most important limitations are that no compiler of IBM i and no production project has confirmed the results, and that four of six programs were never started. The release must continue to say so.
