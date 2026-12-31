# Release

The release archives contain the CLI. A version change also affects the [explorer](../frontend/README.md), since its stored reports include the CLI version.

The local build writes archives to `dist/`, which Git ignores. [Release CI](continuous-integration.md#release-checks) runs the checks, compares two independent builds and tests the binaries on six platforms. Publication is a [separate manual step](#publishing).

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
| `LICENSE` | 644 | The project notice and the Mozilla Public License 2.0, see [License of the project](#license-of-the-project) |
| `LICENSE-Go` | 644 | The [license of the Go library](#license-of-go), which is a part of the program |
| `README.md` | 644 | A short guide with commands that work as they are. Its source is `backend/tools/release/archive/README.md` |

### License of the project

| File in the repository | Contents |
|---|---|
| `LICENSE` | Only the standard text of the MPL 2.0. GitHub and other tools compare the whole file with this text, so any addition can prevent them from recognizing the license |
| `NOTICE` | The copyright notice, what it applies to, and the notice from Exhibit A of the MPL |

The build joins `NOTICE`, an empty line and `LICENSE` into the `LICENSE` of the archives, so an archive needs no fifth file. A missing or empty file stops the build before compilation. `LICENSE-Go` has [another source](#license-of-go).

Tools also read the License section of `README.md`. The license of version 0.1.0 therefore has its own heading there.

### License of Go

Each executable includes parts of the Go standard library. Its BSD-3-Clause license requires distributors to include the copyright notice, conditions and disclaimer.

The build copies `LICENSE` from the active Go installation (`go env GOROOT`) without accessing the network. A missing or empty file stops the build before compilation. If your Linux distribution packages licenses separately, use the official Go distribution.

`backend/tools/release/testdata/go-license.txt` is a copy for the tests only. If a new version of Go has another text, `TestDocuments` fails: compare the two, and replace the copy.

### Platforms

| System | amd64 | arm64 | Archive |
|---|---|---|---|
| Windows | Started | Started | ZIP |
| Linux | Started | Started | TAR.GZ |
| macOS | Started | Started | TAR.GZ |

The table shows the [Release CI run for the v0.1.0 tag](release-readiness.md#verdict) on 31 December 2026. It unpacked each archive on its own platform and [ran the program](continuous-integration.md#starting-the-programs). Every release candidate repeats this. The default test suite also runs with `GOARCH=386`. We ship no 32-bit archives.

The executables have no publisher signature. The Go linker adds the ad hoc signature required on Apple silicon, which does not identify a registered developer. Windows and macOS may warn users or block execution, as the bundled README explains.

## Development and stable versions

`Application` in `backend/internal/version/version.go` is the only place with the version of the program. The program, its reports and the archives take it from there. [Stored reports](#reports-of-the-explorer) and [screenshots](#screenshots) contain it as well, but do not change by themselves:

| | `0.2.0-dev` | `0.2.0` |
|---|---|---|
| Meaning | Any state between two versions | Exactly one commit |
| `legacyscope --version` | `LegacyScope 0.2.0-dev` | `LegacyScope 0.2.0` |
| `analyzerVersion` in reports | `0.2.0-dev` | `0.2.0` |
| Bottom line of the explorer, from the report | `LegacyScope 0.2.0-dev` | `LegacyScope 0.2.0` |
| Names of the archives, title of the guide | `0.2.0-dev` | `0.2.0` |
| For users | No | Yes |

Both versions follow the same build and test process. For the same input, only `analyzerVersion` differs in the reports.

## Preparing a version

1. Set `Application` to the stable version, without `-dev`.
2. Create the [reports of the explorer](#reports-of-the-explorer) again.
3. Take the [screenshots](#screenshots) again.
4. In `CHANGELOG.md`, rename `[Unreleased]` to the version with the date of the release, in exactly this form: `## [0.2.0] - 2027-01-15`.
5. Look for the old version in the documents with `git grep -n -e -dev -- '*.md'`, and change what describes the current state.
6. Review the [release readiness verdict](release-readiness.md#verdict) and update it with the remaining release checks.
7. Commit all of this together, and do everything below with exactly that commit.
8. After the release, set the next version with `-dev`, repeat step 2, and add a new section `[Unreleased]`. The screenshots keep the version of the release.

### Reports of the explorer

The explorer stores 15 CLI reports with an `analyzerVersion` field and 12 impact files with the CRC-32 of the corresponding report. A version bump changes one line in each file. With Go installed, run the following commands in `frontend/`.

```bash
npm ci
npm run generate:demo
npm run generate:fixtures
npm run check:reports        # 27 files are up to date
npm run typecheck
npm run build
npm test
```

Check the diff. Each of the 27 files should have one line removed and one added.

```bash
git diff --numstat -- public/demo tests/fixtures tests/impacts   # 27 lines that begin with "1 1"
git diff -U0 -- public/demo tests/fixtures | grep '^+ '          # 15 times the new version
```

Investigate any other changes before proceeding.

`npm test` catches stale versions even without Go. To rehearse the upgrade, run `npm run test:versions`. In a temporary copy it switches to the stable version and back, verifying that only the 15 version fields and 12 checksums change. All 171 impact results must stay identical.

### Screenshots

The bottom right of each screenshot in `docs/images/` shows the report version. No test reads it, so check all six images. Build and serve the explorer with `npm run build` and `npm run preview`, then follow the [walkthrough](demo-walkthrough.md) in Chromium. Capture the 1440 × 900 viewport without the browser frame. In the same environment, the new images differ from the previous ones only in the version. Find the reason for any other difference.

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
git clone https://github.com/gagharutyunyan1993/LegacyScope.git release
cd release/backend
go run ./tools/release
```

The build takes about a minute and prints the Go version and checksums. **Record the Go version** so you can reproduce the archives.

### Same sources, same files

Two independent builds of the same commit with Go 1.27.5 produced identical bytes on Windows and Linux amd64. The build fixes the settings and archive metadata that could otherwise vary between machines.

- The settings are fixed: `CGO_ENABLED=0`, `-trimpath`, `-buildvcs=false`, and the default processor level of Go. The variables of Go in the environment and in `go env -w` are ignored, except those that name directories.
- Files in the archives have a fixed order and time (1980-01-01 00:00 UTC), no owners, and fixed [permissions](#files-of-a-release).
- `checksums.txt` is sorted by name and does not contain itself.

To verify reproducibility, build in two clones and compare their output. Give the second build an empty cache so it cannot reuse the first build.

```bash
GOCACHE=$(mktemp -d) go run ./tools/release
diff -r ../dist /path/to/the/other/clone/dist
```

The test `TestArtifacts` does the same. `go run ./tools/release compare <directory> <directory>` also checks that both are complete and undamaged.

### Safety

- The tool builds the entire set in `build/release-*` before replacing `dist/`. A failed build cannot mix files from different runs.
- The build starts only if `dist/` is absent, empty or contains a complete, intact set for the same version. Move any other files to a safe location first.
- A valid set contains exactly seven regular files. `checksums.txt` must match the manifest the tool computes from the six expected archives, byte for byte. The tool uses its own list of filenames when opening files. Links, directories, extra files and malformed or duplicate entries all fail validation.
- The tool rechecks the seven SHA-256 hashes before replacement, after moving the old set to `build/release-*/previous` and before deletion. If it detects a change before installing the new set, it keeps or restores the old set in `dist/`. If restoration fails or the change appears later, the error message gives the location of the preserved files.
- Once the new set is in place, the tool removes the old files individually by name.

#### Limits

Concurrent changes can still interfere with replacement.

- A file can change between a check and the next operation, including the final deletion.
- Anyone can create a matching manifest. Checksums alone cannot establish who built the archives.
- `dist/` is briefly absent between the two renames.

## Checking the archives

`TestArtifacts` also accepts finished archives. It checks:

- The list of files and the checksums.
- The entries of all archives as they are stored, before anything is unpacked: exactly four, with these names and in this order, none of them repeated, only regular files, with exactly these permissions, and with the fixed time.
- The complete text of both licenses, and of the guide for this version.
- The format and the settings of all programs.

`TestMalformedArchives` in the default suite proves that these checks work. It damages an archive in 18 ways, each as ZIP and as TAR.GZ, and corrects `checksums.txt` every time.

`TestArtifacts` then unpacks the native executable and checks its version, help, README commands, `analyze`, `impact`, exit codes 1 and 2, and protection of existing reports and analyzed sources. It verifies stdout byte for byte, including empty stdout with `--output`.

```bash
LEGACYSCOPE_DIST=/absolute/path/to/dist go test -tags=integration -count=1 -run TestArtifacts ./tools/release
```

In PowerShell, set the variable first: `$env:LEGACYSCOPE_DIST = 'C:\path\to\dist'`.

If the target machine has no Go installation, compile the test elsewhere. Run it from `backend/tools/release` in a checkout of the same revision so it can compare the documents and [reference reports](../samples/rpgle/README.md).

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

These commands check a complete set. For a single archive, use the examples in the [README](../README.md#download-the-cli). `sha256sum --ignore-missing` is not enough: it also succeeds if `checksums.txt` has no entry for the archive but another file matches.

## Publishing

The maintainer creates the tag and publishes the release manually. Version 0.1.0 shipped under MIT. Build it only from the [original tag](https://github.com/gagharutyunyan1993/LegacyScope/tree/v0.1.0). Assign a new version before distributing any MPL-licensed build.

1. Run [Release CI](continuous-integration.md#release-checks) in `Rehearsal` mode early, while the version still ends in `-dev`. **Never publish rehearsal artifacts**, even from a stable version. The README of a development build refers its recipients to whoever provided it. If you give such a build to somebody, keep its exact source code and provide it on request, as section 3.2 of the MPL requires.
2. [Prepare the version](#preparing-a-version) and push the commit.
3. Run Release CI manually in `Release candidate` mode for that commit. This catches failures before anyone sees a public tag.
4. Check that the date in `CHANGELOG.md` is still right. A correction is a new commit, so return to step 3. Once the candidate passes, tag the exact commit and push only that tag. This triggers a second Release CI run.

   ```bash
   git tag -a v0.2.0 -m "LegacyScope 0.2.0" <commit>
   git push origin v0.2.0
   ```

5. Compare the summaries of both runs: the commit and all checksums must be the same.
6. Download `legacyscope-release-0.2.0` from the tag run. Extract the ZIP and confirm it contains exactly the [seven expected files](#files-of-a-release). Verify the archives against [`checksums.txt`](#sha-256), then compare the hash of `checksums.txt` with the last checksum in the run summary.
7. Check that the source link in the bundled README points to the exact tag being published. Keep that source available with the release.
8. List any platforms marked `Inspected only` in the release notes.
9. Create a GitHub release for the tag. Attach the seven files and include the changelog entry.

GitHub retains the run artifacts for 30 days. If the tag run fails before publication, delete the unpublished tag, fix the cause in a new commit and resume at step 3. Once published, keep the tag and files intact and issue a new version for any correction.

## If the build fails

The tool prints the cause and exits with code 1. If replacement has already started, check the error message for the location of any preserved files before retrying.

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

Fix the cause and rebuild the full set. Never edit an archive by hand.
