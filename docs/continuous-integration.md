# Continuous Integration

GitHub Actions checks every change with [`.github/workflows/ci.yml`](../.github/workflows/ci.yml). The workflow only reads the repository. It publishes nothing, creates no release and needs no secret.

## When it runs

- for every push to `main`;
- for every pull request to `main`. A new commit cancels the run of the one before;
- by hand, with "Run workflow" on the page of the workflow.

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
| Test, in Browser | Load `playwright-traces` from the page of the run and open a file with `npx playwright show-trace trace.zip`. It contains pictures, the page and the network at every step |

The traces are kept for seven days, and only after a failure. They show only the page and the reports of this repository.

**Never repeat a test until it passes.** No job does it by itself. A test that fails sometimes has a defect, or has found one: look for the reason. To make a race visible, repeat the test many times (`npx playwright test --project=explorer -g "name" --repeat-each=20`), or make the step slower that it does not wait for.

## Actions of others

All actions are fixed to the full SHA of a commit, because a tag can be moved to other code. The comment behind it names the version.

| Action | Version | Commit |
|---|---|---|
| [`actions/checkout`](https://github.com/actions/checkout/releases/tag/v7.0.1) | v7.0.1 | `3d3c42e5aac5ba805825da76410c181273ba90b1` |
| [`actions/setup-go`](https://github.com/actions/setup-go/releases/tag/v7.1.0) | v7.1.0 | `d8cbb8045d7f43706b9177cceb36c1f91a6644d5` |
| [`actions/setup-node`](https://github.com/actions/setup-node/releases/tag/v7.2.0) | v7.2.0 | `8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce` |
| [`actions/upload-artifact`](https://github.com/actions/upload-artifact/releases/tag/v7.0.2) | v7.0.2 | `cf430e030ddbb5b0abf93d22962f4752f3646cd9` |

For every one of them was checked: the tag of the release in the repository of GitHub points to this commit, the commit is signed, and it is a part of the branch `main`. The last point matters, because GitHub also finds commits of forks under the address of the original.

To update an action:

1. Read the notes of all releases in between, above all changes of the inputs that the workflow uses.
2. Get the commit of the tag. If there is a second line with `^{}`, it is the right one:

   ```bash
   git ls-remote https://github.com/actions/checkout "refs/tags/v7.0.1" "refs/tags/v7.0.1^{}"
   ```

3. Open `https://github.com/actions/checkout/commit/<SHA>`. The page must show the signature "Verified", and no warning that the commit belongs to no branch of the repository.
4. Change the SHA and the comment in the workflow, and the table above. Every action is written only once: `&checkout` names the step, and `*checkout` repeats it.
5. Run [actionlint](https://github.com/rhysd/actionlint).

To update Go or Node.js, change the number at the top of the workflow and the table of versions. A new Go also changes the archives of a [release](release.md#license-of-go).

## Not a part of this workflow

These checks take longer, or need a computer without other work. They are [run by hand](testing.md) until they get workflows of their own: the race detector, new inputs for fuzzing, performance, large generated projects, the release archives, and other browsers.

## What was checked, and what was not

The repository is not published yet, so **GitHub has never run this workflow**. The first run will be the first permitted push. Until then this was checked:

- `actionlint` 1.7.12 with `shellcheck` 0.12.0: no errors.
- The commands of every job were taken from the workflow and run with `bash -eo pipefail`, as a runner does, in fresh clones: the job for Windows on Windows 11, the others on Ubuntu 22.04 with exactly these versions of Go and Node.js. All passed, after two races in the browser tests [were corrected](release-readiness.md#changes-after-the-audit).
- Ten damaged copies, one for each kind of error: format, `go vet`, a failing Go test, an overflow on 386, types, a unit test, a changed report, a report of an old version, a license, a browser test. The expected step failed in all of them. The overflow was found only by the job for 386, as intended.
- Every action was compared with the tag of its release, as described above.

Only the first run can show:

- whether the actions themselves work, and the installation of Chromium with `--with-deps`, which needs rights of an administrator. Locally the two missing libraries were unpacked by hand;
- the behavior of Ubuntu 24.04 and Windows Server 2025;
- **links on Windows.** The runner has the right to create symbolic links, and the computer of the development has not. About 20 tests that were always skipped on Windows will run there for the first time. A failure would be a finding, not a defect of the workflow;
- the real duration. The limits of the jobs are several times the local times.
