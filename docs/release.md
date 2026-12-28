# Release

This document describes how to prepare a version of LegacyScope and how to build and check its archives. The tool only creates files in `dist/`, which Git ignores. It publishes nothing.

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

Each archive contains exactly three files, without a directory around them:

| File | Contents |
|---|---|
| `legacyscope`, on Windows `legacyscope.exe` | The program. It needs no other files |
| `LICENSE` | The license of the repository |
| `README.md` | A short guide with commands that work as they are. Its source is `backend/tools/release/archive/README.md` |

### Platforms

| System | amd64 | arm64 | Archive |
|---|---|---|---|
| Windows | Started | Checked without starting it | ZIP |
| Linux | Started | Checked without starting it | TAR.GZ |
| macOS | Checked without starting it | Checked without starting it | TAR.GZ |

"Checked without starting it" means the format of the file, the architecture, the settings of the build and the contents of the archive. The default suite also runs with `GOARCH=386`, but there is no archive for 32-bit systems.

The programs are not signed. For macOS on arm64, the Go linker adds the signature without a certificate that the system requires; it does not replace the one of a registered developer. Windows and macOS can therefore warn users or refuse to start a downloaded program. The guide in the archive says so.

## Development and stable versions

`Application` in `backend/internal/version/version.go` is the only place with the version of the program. Everything else is derived from it:

| | `0.1.0-dev` | `0.1.0` |
|---|---|---|
| Meaning | Any state between two versions | Exactly one commit |
| `legacyscope --version` | `LegacyScope 0.1.0-dev` | `LegacyScope 0.1.0` |
| `analyzerVersion` in reports | `0.1.0-dev` | `0.1.0` |
| Names of the archives, title of the guide | `0.1.0-dev` | `0.1.0` |
| For users | No | Yes |

Nothing else is different: both are built in the same way and pass the same tests. Reports of the two differ in `analyzerVersion` only.

## Preparing a version

1. Set `Application` to the stable version, without `-dev`.
2. In `CHANGELOG.md`, rename `[Unreleased]` to the version with the date of the release.
3. Look for the old version in the documents with `git grep -n -e -dev -- docs README.md`, and change what describes the current state.
4. Make sure that `LICENSE` names the right holder.
5. Commit this, and do everything below with exactly that commit.
6. After the release, set the next version with `-dev` and add a new section `[Unreleased]`.

## Required checks

Run them in `backend/`. All of them must pass; [Testing](testing.md) explains them.

```bash
go vet ./...
gofmt -l .                                  # must print nothing
go test -count=1 ./...                      # includes the correctness audit
GOARCH=386 go test -count=1 ./...
go test -tags=integration -count=1 ./tests/integration ./tools/release
go test -tags=performance -p 1 -count=1 -run '^TestPerformance' ./...   # nothing else at the same time
```

- Run the default suite on Windows and on Linux, and there also with the [race detector](testing.md#race-detector).
- The [correctness audit](correctness-audit.md) must show no differences except the known ones.

## Building

Build from a fresh clone, so that no local change gets into the archives:

```bash
git clone <repository> release
cd release/backend
go run ./tools/release
```

This takes about one minute and prints the version of Go and the checksums. **Note the version of Go**, because the files depend on it.

### Same sources, same files

The same commit and the same version of Go give the same bytes, in any directory and on any day. Builds on Windows and on Linux, both amd64 with Go 1.27.5, were equal, too:

- The settings are fixed: `CGO_ENABLED=0`, `-trimpath`, `-buildvcs=false`, and the default processor level of Go. The variables of Go in the environment and in `go env -w` are ignored, except those that name directories.
- Files in the archives have a fixed order and time (1980-01-01 00:00 UTC), no owners, and the permissions 755 for the program and 644 for the others.
- `checksums.txt` is sorted by name and does not contain itself.

To check it, build in two clones and compare. The second build needs an empty cache; otherwise Go would only copy the result of the first one:

```bash
GOCACHE=$(mktemp -d) go run ./tools/release
diff -r ../dist /path/to/the/other/clone/dist
```

The test `TestArtifacts` does the same.

### Safety

- All files are created in a new directory `build/release-*`. Only when everything has succeeded, this directory takes the place of `dist/` as a whole. `dist/` never contains files of two builds.
- `dist/` may contain only the files of the same version. If there is anything else, such as your own notes, another version, or a link in place of the directory, the tool stops before it builds anything. It never deletes such files: move or delete them yourself.
- The old files are deleted by their names, after the new ones are in place.

## Checking the archives

`TestArtifacts` also accepts finished archives. It checks the list of files, the checksums, all archives and programs, and it unpacks and runs the program for the current computer: version, help, the commands of the guide, `analyze`, `impact`, the exit codes 1 and 2, and the protection of reports and sources.

```bash
LEGACYSCOPE_DIST=/absolute/path/to/dist go test -tags=integration -count=1 -run TestArtifacts ./tools/release
```

In PowerShell, set the variable first: `$env:LEGACYSCOPE_DIST = 'C:\path\to\dist'`.

On a computer without Go, build the test elsewhere and run it in `backend/tools/release` of a copy of the repository, because it compares the reports with the [expected ones](../samples/rpgle/README.md):

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go test -tags=integration -c -o release.test ./tools/release
LEGACYSCOPE_DIST=/absolute/path/to/dist ./release.test -test.run TestArtifacts
```

### SHA-256

In the directory with the archives:

| System | Command |
|---|---|
| Linux | `sha256sum -c checksums.txt` |
| macOS | `shasum -a 256 -c checksums.txt` |
| Windows PowerShell | `Get-FileHash *.zip, *.tar.gz` and compare with `checksums.txt` |

A user who has downloaded only one archive adds `--ignore-missing` on Linux.

## If the build fails

The tool prints the reason and ends with the exit code 1. The previous files in `dist/` are unchanged, and the temporary files are deleted.

| Message or situation | What to do |
|---|---|
| `windows/arm64: go build: ...` | Correct the error of the compiler that follows |
| `... contains "notes.txt", which is no file of version ...` | Move or delete this file. The same applies to archives of another version |
| `cannot replace the previous files`, `cannot publish the new files` | Another program uses `dist/`, for example a window with this directory. Close it and try again |
| `the previous files are in ...` | The new files could not be published, and the old ones could not return. Rename the directory in the message to `dist` |
| `warning: some previous files are still in ...` | The release is complete. Look into the directory in the message; it can contain a file that somebody has added in the meantime |
| The computer or the process was stopped | `dist/` is unchanged, or, if this happened between the two renames, it is missing and `build/release-*/previous` contains the old files: rename that directory to `dist`. Then `build/release-*` can be deleted |

Never repair an archive by hand: correct the cause and build all of them again.
