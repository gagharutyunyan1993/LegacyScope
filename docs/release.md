# Release

This document describes how to prepare a version of LegacyScope, and how to build and check its archives. A version concerns the whole repository, although the archives contain only the command line: the [explorer](../frontend/README.md) stores reports, and they name the version, too.

The tool that builds the archives only creates files in `dist/`, which Git ignores. It publishes nothing. The workflow [Release CI](continuous-integration.md#release-checks) runs all checks of this page, builds the archives on two systems and starts them on six platforms. It publishes nothing either.

## Files of a release

```text
dist/
    checksums.txt
    legacyscope_<version>_darwin_amd64.tar.gz
    legacyscope_<version>_darwin_arm64.tar.gz
    legacyscope_<version>_linux_amd64.tar.gz
    legacyscope_<version>_linux_arm64.tar.gz
    legacyscope_<version>_windows_amd64.zip
    legacyscope_<version>_windows_arm64.zip
```

Each archive contains exactly four files in this order, without a directory around them:

| File | Permissions | Contents |
|---|---|---|
| `legacyscope`, on Windows `legacyscope.exe` | 755 | The program. It needs no other files |
| `LICENSE` | 644 | The license of the repository |
| `LICENSE-Go` | 644 | The [license of the Go library](#license-of-go), which is a part of the program |
| `README.md` | 644 | A short guide with commands that work as they are. Its source is `backend/tools/release/archive/README.md` |

### License of Go

The compiler puts parts of the Go library into every program. Its license, BSD-3-Clause, requires that its copyright notice, conditions and disclaimer go along with the program.

The tool copies the complete file `LICENSE` from the directory of the Go that compiles the programs (`go env GOROOT`), so the text always belongs to that version. This needs no network. If the file is missing or empty, the tool stops before it builds anything. This can happen with a package of a Linux distribution that keeps licenses elsewhere; use the official download of Go then.

`backend/tools/release/testdata/go-license.txt` is a copy for the tests only. If a new version of Go has another text, `TestDocuments` fails: compare the two, and replace the copy.

### Platforms

| System | amd64 | arm64 | Archive |
|---|---|---|---|
| Windows | Started | Checked without starting it | ZIP |
| Linux | Started | Checked without starting it | TAR.GZ |
| macOS | Checked without starting it | Checked without starting it | TAR.GZ |

This is the state of the checks by hand. [Release CI](continuous-integration.md#starting-the-programs) starts the programs of all six platforms, but GitHub has not run it yet. "Checked without starting it" means the format of the file, the architecture, the settings of the build and the contents of the archive. The default suite also runs with `GOARCH=386`, but there is no archive for 32-bit systems.

The programs are not signed. For macOS on arm64, the Go linker adds the signature without a certificate that the system requires; it does not replace the one of a registered developer. Windows and macOS can therefore warn users or refuse to start a downloaded program. The guide in the archive says so.

## Development and stable versions

`Application` in `backend/internal/version/version.go` is the only place with the version of the program. The program, its reports and the archives take it from there. [Stored reports](#reports-of-the-explorer) and [screenshots](#screenshots) contain it as well, but do not change by themselves:

| | `0.1.0-dev` | `0.1.0` |
|---|---|---|
| Meaning | Any state between two versions | Exactly one commit |
| `legacyscope --version` | `LegacyScope 0.1.0-dev` | `LegacyScope 0.1.0` |
| `analyzerVersion` in reports | `0.1.0-dev` | `0.1.0` |
| Bottom line of the explorer, from the report | `LegacyScope 0.1.0-dev` | `LegacyScope 0.1.0` |
| Names of the archives, title of the guide | `0.1.0-dev` | `0.1.0` |
| For users | No | Yes |

Nothing else is different: both are built in the same way and pass the same tests. Reports of the two differ in `analyzerVersion` only.

## Preparing a version

1. Set `Application` to the stable version, without `-dev`.
2. Create the [reports of the explorer](#reports-of-the-explorer) again.
3. Take the [screenshots](#screenshots) again.
4. In `CHANGELOG.md`, rename `[Unreleased]` to the version with the date of the release, in exactly this form: `## [0.1.0] - 2027-01-15`.
5. Look for the old version in the documents with `git grep -n -e -dev -- '*.md'`, and change what describes the current state.
6. Settle what [Release readiness](release-readiness.md#verdict) lists as open, for example the holder in `LICENSE`, and update that document.
7. Commit all of this together, and do everything below with exactly that commit.
8. After the release, set the next version with `-dev`, repeat step 2, and add a new section `[Unreleased]`. The screenshots keep the version of the release.

### Reports of the explorer

The explorer stores 27 files that the command line has created: 15 reports with `analyzerVersion`, and 12 files with impact results, which contain the CRC-32 of the report that they belong to. A new version changes one line in each of them. In `frontend/`, with Go installed:

```bash
npm ci
npm run generate:demo
npm run generate:fixtures
npm run check:reports        # 27 files are up to date
npm run typecheck
npm run build
npm test
```

Then look at the changes. Every file must have exactly one added and one removed line:

```bash
git diff --numstat -- public/demo tests/fixtures tests/impacts   # 27 lines that begin with "1 1"
git diff -U0 -- public/demo tests/fixtures | grep '^+ '          # 15 times the new version
```

More changes mean that the analysis itself gives other results. Find the reason before you go on.

If this step is forgotten, `npm test` fails, also without Go. `npm run test:versions` tries the change in advance: it creates all files with the stable instead of the development version and back, in a copy, and makes sure that nothing but 15 versions and 12 checksums is different. The 171 impact results stay the same.

### Screenshots

The six images in `docs/images/` show the version in the bottom line on the right. No test notices that they are old. Take them with Chromium, the built page (`npm run build`, `npm run preview`) and a window of 1440 × 900 pixels, without the frame of the browser. The [walkthrough](demo-walkthrough.md) leads to each of them:

| Image | Place in the walkthrough |
|---|---|
| `dependency-overview.png` | Scenario A, at the beginning |
| `dependency-evidence.png` | Scenario A, `CREDITCHK` in the list and then the arrow to `CUSTOMERS` selected |
| `impact-credit-limit.png` | Scenario B, after **Analyze impact** |
| `impact-ediimport-path.png` | Scenario B, `EDIIMPORT` selected |
| `empty-impact.png` | Scenario C, target `EDIIMPORT` |
| `incomplete-analysis.png` | Scenario D, `LOADRATES` selected and the issues open |

## Required checks

[Release CI](continuous-integration.md#release-checks) runs all of them. This is the list for a check by hand. All of them must pass; [Testing](testing.md) explains those of the command line, and [Explorer](../frontend/README.md#commands) its own.

In `backend/`:

```bash
go vet ./...
gofmt -l .                                  # must print nothing
go test -count=1 ./...                      # includes the correctness audit
GOARCH=386 go test -count=1 ./...
go test -tags=integration -count=1 ./tests/integration ./tools/release
go test -tags=performance -p 1 -count=1 -run '^TestPerformance' ./...   # nothing else at the same time
```

In `frontend/`, after `npm ci` and once `npx playwright install chromium`:

```bash
npm run typecheck
npm run build
npm test
npm run check:reports
npm run test:versions
npm run test:browser
npm run test:large                          # nothing else at the same time, as for the next one
npm run test:performance
```

- Run the default suite of the command line on Windows and on Linux, and there also with the [race detector](testing.md#race-detector).
- `npm run build` and `npm test` also check the [licenses of the libraries](../frontend/README.md#licenses-of-the-libraries) in the built explorer. After an update of a library, a person has to look at its license first. An update of ELK.js needs [more steps](../frontend/README.md#updating-elkjs), because its worker contains other libraries.
- The [correctness audit](correctness-audit.md) must show no differences except the known ones.

## Building

[Release CI](continuous-integration.md#release-checks) builds the files that are published. To build them by hand, use a fresh clone, so that no local change gets into the archives:

```bash
git clone <repository> release
cd release/backend
go run ./tools/release
```

This takes about one minute and prints the version of Go and the checksums. **Note the version of Go**, because the files depend on it.

### Same sources, same files

The same commit and the same version of Go give the same bytes, in any directory and on any day. Builds on Windows and on Linux, both amd64 with Go 1.27.5, were equal, too:

- The settings are fixed: `CGO_ENABLED=0`, `-trimpath`, `-buildvcs=false`, and the default processor level of Go. The variables of Go in the environment and in `go env -w` are ignored, except those that name directories.
- Files in the archives have a fixed order and time (1980-01-01 00:00 UTC), no owners, and fixed [permissions](#files-of-a-release).
- `checksums.txt` is sorted by name and does not contain itself.

To check it, build in two clones and compare. The second build needs an empty cache; otherwise Go would only copy the result of the first one:

```bash
GOCACHE=$(mktemp -d) go run ./tools/release
diff -r ../dist /path/to/the/other/clone/dist
```

The test `TestArtifacts` does the same. `go run ./tools/release compare <directory> <directory>` also checks that both are complete and undamaged.

### Safety

- All files are created in a new directory `build/release-*`. Only when everything has succeeded, this directory takes the place of `dist/` as a whole. `dist/` never contains files of two builds.
- `dist/` is replaced only if it is missing, empty, or contains a complete and undamaged release of the same version. Otherwise the tool stops before it builds anything and changes nothing: move or delete the files yourself.
- A release is complete and undamaged if the directory contains exactly the seven expected regular files, and `checksums.txt` is, byte for byte, the list that the tool would write for the six archives. A missing archive, a changed file, a repeated or unknown line, another version, an additional file, a directory or a link are therefore reasons to stop. The names in `checksums.txt` are never used to open files.
- The tool remembers the SHA-256 of all seven files and compares them again directly before the replacement, after the old files were moved to `build/release-*/previous`, and before they are deleted. If anything is different before the new files are in place, the old ones stay in `dist/` or return to it. If the difference appears later, or if they cannot return, they are kept, and the message says where they are.
- The old files are deleted one by one by their names, after the new ones are in place.

#### Limits

These rules protect against mistakes, not against a program that changes the files on purpose at the same time:

- Between a comparison and the next step there is a short moment in which a change is not noticed. This includes a file that is changed between the last comparison and its deletion.
- Anybody can create a directory with seven files that follow these rules. The checksums prove that the files belong together, not who has created them.
- Between the two renames, `dist/` does not exist for a moment.

## Checking the archives

`TestArtifacts` also accepts finished archives. It checks:

- The list of files and the checksums.
- The entries of all archives as they are stored, before anything is unpacked: exactly four, with these names and in this order, none of them repeated, only regular files, with exactly these permissions, and with the fixed time.
- The complete text of both licenses, and of the guide for this version.
- The format and the settings of all programs.

`TestMalformedArchives` in the default suite proves that these checks work. It damages an archive in 18 ways, each as ZIP and as TAR.GZ, and corrects `checksums.txt` every time.

Then `TestArtifacts` unpacks and runs the program for the current computer: version, help, the commands of the guide, `analyze`, `impact`, the exit codes 1 and 2, and the protection of existing reports and analyzed sources. Standard output must match exactly in every case; with `--output` it must be empty.

```bash
LEGACYSCOPE_DIST=/absolute/path/to/dist go test -tags=integration -count=1 -run TestArtifacts ./tools/release
```

In PowerShell, set the variable first: `$env:LEGACYSCOPE_DIST = 'C:\path\to\dist'`.

On a computer without Go, build the test elsewhere and run it in `backend/tools/release` of a copy of the repository, because it compares the reports with the [expected ones](../samples/rpgle/README.md), and the texts with those of the repository:

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -tags=integration -c -o release.test ./tools/release
LEGACYSCOPE_DIST=/absolute/path/to/dist ./release.test -test.run TestArtifacts
```

`TestArtifacts` starts only a program that belongs to the computer, and says nothing if there is none. To be sure that it was started, name the platform and use `TestNativeArtifact`, which fails on any other:

```bash
LEGACYSCOPE_NATIVE=darwin/arm64 LEGACYSCOPE_DIST=/absolute/path/to/dist go test -tags=integration -count=1 -v -run '^TestNativeArtifact$' ./tools/release
```

### SHA-256

In the directory with the archives:

| System | Command |
|---|---|
| Linux | `sha256sum -c checksums.txt` |
| macOS | `shasum -a 256 -c checksums.txt` |
| Windows PowerShell | `Get-FileHash *.zip, *.tar.gz` and compare with `checksums.txt` |

A user who has downloaded only one archive adds `--ignore-missing` on Linux.

## Publishing

A person does all of this. No workflow creates a tag or a release.

1. Long before the release, start [Release CI](continuous-integration.md#release-checks) by hand with the mode `Rehearsal`. It works with a development version and shows problems early. **Never publish its files**, also not if the version is stable.
2. [Prepare the version](#preparing-a-version) and push the commit.
3. Start Release CI by hand for this commit with the mode `Release candidate`. This is before the tag, because a tag that others have seen should not be moved.
4. After a success, create the tag for exactly this commit and push it alone. It starts Release CI again:

   ```bash
   git tag -a v0.1.0 -m "LegacyScope 0.1.0" <commit>
   git push origin v0.1.0
   ```

5. Compare the summaries of both runs: the commit and all checksums must be the same.
6. Download `legacyscope-release-0.1.0` from the run of the tag. GitHub packs it into a ZIP file; unpack it. It must contain exactly the [seven files](#files-of-a-release). Check them with [`checksums.txt`](#sha-256), and compare `checksums.txt` itself with the last line of the checksums in the summary.
7. Look at the platforms in the summary. If one of them is `Inspected only`, say so in the notes of the release.
8. Create the release for the tag on GitHub by hand, with the seven files and the section of the changelog.

GitHub keeps the files of the run for 30 days. If a run for a tag fails and nothing was published, delete the tag, correct the cause with a new commit and begin again with step 3. If the version was published, never change the tag or the files: publish a new version.

## If the build fails

The tool prints the reason and ends with the exit code 1. The previous files in `dist/` are unchanged, and the temporary files are deleted.

| Message or situation | What to do |
|---|---|
| `windows/arm64: go build: ...` | Correct the error of the compiler that follows |
| `license of Go: ...` | The Go of this computer has no file `LICENSE`, or an empty one. See [License of Go](#license-of-go) |
| `... it contains "notes.txt", which is no file of version ...` | Move or delete this file. The same applies to archives of another version |
| `... it is no complete release`, `... it is no undamaged release` | `dist/` contains files that the tool has not created, or that were changed later. Look at them, then move or delete them |
| `... has changed while the release was built` | Somebody has changed `dist/` in the meantime. The files are in `dist/`; the new ones were discarded. Look at them and start again |
| `cannot replace the previous files`, `cannot publish the new files` | Another program uses `dist/`, for example a window with this directory. Close it and try again |
| `the previous files are in ...` | The new files could not be published, and the old ones could not return. Rename the directory in the message to `dist` |
| `warning: the previous files are still in ...` | The new release is complete. The old files were changed at the last moment or could not be deleted. Look into the directory in the message before you delete it |
| The computer or the process was stopped | `dist/` is unchanged, or, if this happened between the two renames, it is missing and `build/release-*/previous` contains the old files: rename that directory to `dist`. Then `build/release-*` can be deleted |

Never repair an archive by hand: correct the cause and build all of them again.
