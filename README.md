# LegacyScope

[![CI](https://github.com/gagharutyunyan1993/LegacyScope/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/gagharutyunyan1993/LegacyScope/actions/workflows/ci.yml?query=branch%3Amain)
[![License: MPL 2.0](https://img.shields.io/badge/license-MPL_2.0-blue)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/gagharutyunyan1993/LegacyScope?filename=backend%2Fgo.mod)](backend/go.mod)

**Trace dependencies and the impact of changes in RPGLE applications.**

LegacyScope analyzes fully free RPGLE and embedded SQL. It identifies dependencies between programs, procedures, copybooks, tables and columns, then shows which parts of an application a change could affect. Every dependency has a source file and line numbers.

The command-line analyzer runs locally without connecting to IBM i. Its companion web explorer reads reports in your browser.

![LegacyScope shows the impact of a change of CUSTOMERS.CREDIT_LIMIT: nine affected entities in four levels. The path to the program EDIIMPORT is highlighted, and a panel lists its four dependencies with files and line numbers.](docs/images/impact-ediimport-path.png)

> Development version `0.2.0-dev`. The [latest stable release](https://github.com/gagharutyunyan1993/LegacyScope/releases/tag/v0.1.0) is `0.1.0`. LegacyScope supports a [documented subset of RPGLE and embedded SQL](#supported-source-code). The analyzer has yet to be validated on a production project, and its sample sources have yet to be compiled on IBM i.

## Why LegacyScope?

When you change a database column, a text search can find direct references. You still need to trace callers and other dependencies to decide what to review and regression-test. LegacyScope builds those paths from the source code.

## See it in action

> Which programs should we review if we change the credit limit column?

[Northstar Parts](demos/northstar-parts/README.md) is an order-processing demo for a fictional distributor. Its analysis contains the following entities and dependencies.

| Source files | Programs | Procedures | Copybooks | Tables | Columns | Dependencies |
|---:|---:|---:|---:|---:|---:|---:|
| 12 | 10 | 5 | 2 | 5 | 22 | 78 |

Two programs mention `CREDIT_LIMIT`. The dependency graph for `CUSTOMERS.CREDIT_LIMIT` identifies nine potentially affected entities.

| Affected entities | Programs | Procedures | Direct | Indirect | Maximum depth | Complete |
|---:|---:|---:|---:|---:|---:|---|
| 9 | 8 | 1 | 3 | 6 | 4 | `true` |

One of them is `EDIIMPORT`, which starts the electronic order import. The path from the column to the import program has four steps.

| Step | Dependency | Evidence |
|---:|---|---|
| 1 | `LOADLIMIT`, a procedure of `CREDITCHK`, reads `CREDIT_LIMIT` | [CREDITCHK.sqlrpgle:45–49](demos/northstar-parts/src/CREDITCHK.sqlrpgle#L45-L49) |
| 2 | `BOOKORDER` calls `CREDITCHK` | [BOOKORDER.sqlrpgle:57](demos/northstar-parts/src/BOOKORDER.sqlrpgle#L57) |
| 3 | `EDI850` calls `BOOKORDER` | [EDI850.sqlrpgle:51–52](demos/northstar-parts/src/EDI850.sqlrpgle#L51-L52) |
| 4 | `EDIIMPORT` calls `EDI850` | [EDIIMPORT.rpgle:17](demos/northstar-parts/src/EDIIMPORT.rpgle#L17) |

Use the affected entities as candidates for code review and regression testing. The [three-minute walkthrough](docs/demo-walkthrough.md) follows this path in the explorer.

## Quick start

| Goal | Start with | You need |
|---|---|---|
| Analyze RPGLE sources from the command line | [Download the CLI](#download-the-cli) | Nothing else |
| Explore dependency and impact graphs | [Clone the repository](#clone-the-repository) | Node.js |
| Build the CLI from source | [Clone the repository](#clone-the-repository) | Go |

### Download the CLI

These instructions use the [0.1.0 release](https://github.com/gagharutyunyan1993/LegacyScope/releases/tag/v0.1.0) under MIT. Download the CLI for your platform. If the version you need is unavailable, [build it from source](#analyze-your-own-project).

| System | amd64 (x64) | arm64 |
|---|---|---|
| Windows | `legacyscope_0.1.0_windows_amd64.zip` | `legacyscope_0.1.0_windows_arm64.zip` |
| Linux | `legacyscope_0.1.0_linux_amd64.tar.gz` | `legacyscope_0.1.0_linux_arm64.tar.gz` |
| macOS | `legacyscope_0.1.0_darwin_amd64.tar.gz` | `legacyscope_0.1.0_darwin_arm64.tar.gz` |

Save the archive and `checksums.txt` in one directory that has no `legacyscope` directory yet. Open a terminal there and paste the whole example for your system. For the other architecture, change the name of the archive.

<details>
<summary>Linux amd64</summary>

```bash
(
  set -e
  archive=legacyscope_0.1.0_linux_amd64.tar.gz
  actual=$(sha256sum "$archive")
  entries=$(grep -F "$archive" checksums.txt) || true
  if [ "$entries" != "$actual" ]; then
    echo "Checksum verification failed." >&2
    exit 1
  fi
  mkdir legacyscope
  tar -xzf "$archive" -C legacyscope
  ./legacyscope/legacyscope --version
)
```

</details>

<details>
<summary>macOS arm64 (Apple silicon)</summary>

```bash
(
  set -e
  archive=legacyscope_0.1.0_darwin_arm64.tar.gz
  actual=$(shasum -a 256 "$archive")
  entries=$(grep -F "$archive" checksums.txt) || true
  if [ "$entries" != "$actual" ]; then
    echo "Checksum verification failed." >&2
    exit 1
  fi
  mkdir legacyscope
  tar -xzf "$archive" -C legacyscope
  ./legacyscope/legacyscope --version
)
```

</details>

<details>
<summary>Windows amd64, PowerShell</summary>

```powershell
& {
  $ErrorActionPreference = 'Stop'
  $archive = 'legacyscope_0.1.0_windows_amd64.zip'
  $actual = (Get-FileHash -LiteralPath $archive -ErrorAction Stop).Hash + "  $archive"
  $entries = @(Get-Content checksums.txt | Where-Object { $_.Contains($archive) })
  if ($entries.Count -ne 1 -or $entries[0] -ne $actual) { throw 'Checksum verification failed.' }
  New-Item -ItemType Directory legacyscope | Out-Null
  Expand-Archive -LiteralPath $archive -DestinationPath legacyscope -ErrorAction Stop
  .\legacyscope\legacyscope.exe --version
}
```

</details>

Each example requires exactly one entry for the archive in `checksums.txt`, with the right SHA-256. It stops at the first error, before it extracts or starts anything unverified. If the extraction fails, delete the `legacyscope` directory before you try again.

The executables have no publisher signature, so Windows and macOS may warn you or block them. The `README.md` in the archive contains a short example to try.

### Clone the repository

```bash
git clone https://github.com/gagharutyunyan1993/LegacyScope.git
cd LegacyScope
```

### Explore the demo

Use [Node.js](https://nodejs.org/) 22.12 or later. The demo reports are included.

```bash
cd frontend
npm ci
npm run dev
```

1. Open the local address that the command prints.
2. Select **Impact**.
3. Select **EDIIMPORT** in the list on the left.
4. Follow the four dependency steps on the right.

### Analyze your own project

Open a terminal at the repository root. Build the CLI with [Go](https://go.dev/dl/) 1.27 or later. It produces a standalone executable.

```bash
cd backend
go build ./cmd/legacyscope
```

Try both commands on the demo sources. The first produces the project report and the second adds the impact of changing a column.

```bash
./legacyscope analyze ../demos/northstar-parts/src \
  --name "Northstar Parts" \
  --output analysis.json

./legacyscope impact ../demos/northstar-parts/src \
  --name "Northstar Parts" \
  --target column:CUSTOMERS.CREDIT_LIMIT \
  --output impact.json
```

<details>
<summary>The same in Windows PowerShell</summary>

```powershell
cd backend
go build ./cmd/legacyscope

.\legacyscope.exe analyze ..\demos\northstar-parts\src `
  --name "Northstar Parts" `
  --output analysis.json

.\legacyscope.exe impact ..\demos\northstar-parts\src `
  --name "Northstar Parts" `
  --target column:CUSTOMERS.CREDIT_LIMIT `
  --output impact.json
```

</details>

Start the explorer from `frontend/`, select **Open report** and choose either file. An `analyze` report opens in the dependency view, and an `impact` report opens in the impact view.

For your project, change the directory and name in the command. To find a target identifier, select an entity in the dependency explorer and choose **Analyze impact**. The explorer generates the CLI command for that entity.

Add `--overwrite` to replace an existing report. See [Command line](docs/cli.md) for options and exit codes.

## Features

- Project-wide dependency graph with overview and detailed views
- Impact analysis with a shortest path to each affected entity
- Interactive search, filters and source locations for dependency evidence
- Diagnostics for analysis gaps
- JSON reports in a [documented format](docs/json-report.md)

Select an arrow to inspect the dependencies it represents.

![The dependency graph of Northstar Parts. The arrow from the program CREDITCHK to the table CUSTOMERS is selected, and the inspector lists its four dependencies with the file CREDITCHK.sqlrpgle, lines 45 to 49.](docs/images/dependency-evidence.png)

## How it works

1. **Parse** RPGLE files and embedded SQL without running or compiling the source.
2. **Resolve** references across the project. Report multiple possible targets as `AMBIGUOUS`.
3. **Trace** dependencies in reverse from an impact target, including indirect dependencies.
4. **Report** the graph, diagnostics and any impact result as JSON.

The CLI needs no network access or AI service. The explorer loads reports locally. Each reported dependency includes its source file and lines, and detected analysis gaps produce diagnostics.

### Quality of the analysis

The [correctness audit](docs/correctness-audit.md) compares the analyzer with manually derived expectations.

| Metric | Result |
|---|---:|
| Audit scenarios | 182 |
| Expected dependencies found | 947 of 947 |
| Unexpected dependencies | 0 |
| Expected affected entities found | 380 of 380 |

The scenarios are synthetic and based on IBM documentation. Their sources have yet to be compiled on IBM i, and the analyzer has yet to be tested on a production project. All defects that the audit found are [corrected](docs/correctness-audit.md#corrected-defects). Other code can still reveal new ones.

## Supported source code

| Source | Status |
|---|---|
| Fully free RPGLE (`**FREE`) | Available, [documented subset](docs/mvp-scope.md#supported-constructs) |
| Embedded SQL | Available, [documented subset](docs/mvp-scope.md#supported-constructs) |
| Column-limited copybooks | Free-form declarations only |
| Native files (`dcl-f`) | Table references only. Record operations such as `READ` and `CHAIN` are unsupported |
| Fixed-format RPG | Not supported |
| SQL DDL | Planned |
| COBOL | Planned |

Source files must be UTF-8 and available in a local directory.

## Limitations

- `complete: true` means the analyzer detected no issue that could hide a dependency. Data flow through variables, logical files, views and aliases can escape detection.
- Dynamic calls, SQL and file names produce diagnostics. A detected gap makes impact results incomplete for the entire project.
- SQL subqueries, common table expressions and `UNION` produce diagnostics and are outside the supported subset.
- Empty impact results describe the analyzed sources. Job schedulers, CL programs and other systems may still depend on the target.

See the full list in [MVP scope](docs/mvp-scope.md#known-limitations).

## Roadmap

- **SQL DDL analysis** to discover columns from `CREATE TABLE`
- **COBOL analysis**
- **Optional AI explanations** of code and business rules, with the source evidence retained
- **Modernization recommendations**

## Documentation

- [Demo walkthrough](docs/demo-walkthrough.md): LegacyScope in three minutes
- [Northstar Parts](demos/northstar-parts/README.md): the demo project, its business scenario and its expected results
- [Command line](docs/cli.md): commands, arguments, exit codes, messages and examples
- [Explorer](frontend/README.md): the web application, its commands and structure
- [MVP scope](docs/mvp-scope.md): supported language constructs and limitations
- [Changelog](CHANGELOG.md): changes and known limitations

<details>
<summary>Technical documentation</summary>

- [Architecture](docs/architecture.md): principles, components and their contracts
- [Architecture decisions](docs/adr/): technology and design decisions
- [Data model](docs/data-model.md): entities, identifiers and JSON report format
- [Analysis pipeline](docs/analysis-pipeline.md): stages of an analysis run and special cases
- [Lexer](docs/lexer.md): tokens, positions and error recovery
- [RPGLE parser](docs/rpgle-parser.md): statements, declarations, scopes and recovery after syntax errors
- [SQL parser](docs/sql-parser.md): tables and columns in embedded SQL statements
- [Symbol resolver](docs/symbol-resolver.md): includes, symbol resolution, calls and database references
- [Dependency graph](docs/dependency-graph.md): nodes, edges, ownership, queries and checks
- [Impact analysis](docs/impact-analysis.md): targets, reverse search, choice of the path and completeness
- [JSON report](docs/json-report.md): canonical format, errors, and safe replacement of report files
- [Graph projection](docs/graph-projection.md): graph construction and expected counts
- [Visual impact analysis](docs/visual-impact-analysis.md): impact projection, paths and result sources
- [Third-party notices](docs/third-party-notices.md): embedded libraries, generated runtime code and licenses
- [Testing](docs/testing.md): functional, memory and performance checks, fuzzing, race detector and rules for new tests
- [Continuous integration](docs/continuous-integration.md): CI workflows and local equivalents
- [Correctness audit](docs/correctness-audit.md): measured precision, recall and known defects
- [Integration testing](docs/integration-testing.md): generated large projects, their control numbers and changes between runs
- [Release](docs/release.md): preparing a version, building and checking the archives
- [Release readiness](docs/release-readiness.md): pre-release checks and open limitations
- [Reference samples](samples/rpgle/README.md): RPGLE projects with expected analysis results

</details>

## Development

The CLI uses only the Go standard library. From `backend/`, run

```bash
go test ./...
```

The explorer uses React, React Flow and ELK.js. From `frontend/`, run

```bash
npm test
```

The [CI workflows](docs/continuous-integration.md) cover routine checks, extended testing and release verification. See [Testing](docs/testing.md) and the [explorer commands](frontend/README.md#commands) for local equivalents. To build the release archives for Windows, Linux and macOS, run `go run ./tools/release` in `backend/`. See [Release](docs/release.md).

| Path | Purpose |
|---|---|
| `.github/workflows/` | CI, extended testing and release workflows |
| `backend/cmd/` | Entry point of the command-line tool |
| `backend/internal/` | Analysis core |
| `backend/tests/` | Correctness audit, reference results and integration tests |
| `backend/tools/` | Release and fuzzing tools |
| `frontend/` | Interactive report explorer |
| `demos/` | Demo project with a business scenario |
| `samples/` | Reference RPGLE projects with documented results |
| `docs/` | Project documentation |

## License

The [Mozilla Public License 2.0](LICENSE) covers LegacyScope. You can use it in a proprietary product. If you distribute it, tell recipients where to get the source of the covered files under the MPL. If you changed these files, that includes your changes. Separate files containing only your own code can keep their own license. [`NOTICE`](NOTICE) contains the copyright notice.

### Version 0.1.0

[Version 0.1.0](https://github.com/gagharutyunyan1993/LegacyScope/tree/v0.1.0) remains available under [MIT](https://github.com/gagharutyunyan1993/LegacyScope/blob/v0.1.0/LICENSE).
