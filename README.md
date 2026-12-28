# LegacyScope

**Understand RPGLE dependencies and trace the impact of changes.**

LegacyScope analyzes fully free RPGLE source code with embedded SQL, builds an interactive dependency graph, and shows which programs and procedures may be affected by a change. Every dependency points back to a source file and line numbers.

It is made for people who maintain or modernize applications on IBM i: RPGLE developers, architects and technical leads.

![LegacyScope shows the impact of a change of CUSTOMERS.CREDIT_LIMIT: nine affected entities in four levels. The path to the program EDIIMPORT is highlighted, and a panel lists its four dependencies with files and line numbers.](docs/images/impact-ediimport-path.png)

> **Status:** early development, version `0.1.0-dev`. LegacyScope reads [a defined subset of RPGLE](#supported-source-code) and has not been tested with production code yet.

## Why LegacyScope?

An order system has run for many years. Its documentation is outdated, and most of the people who wrote it have left. Now one column of a table must change.

A text search finds the programs that name the column. It does not find the programs that call them, or the callers of those. But these are the questions before the change:

- Which programs may be affected, also indirectly?
- Why exactly, and in which lines of code?
- What belongs in the regression test?

LegacyScope answers them from the source code. Analysis runs locally, requires no IBM i connection, and does not upload your source code or reports.

## See it in action

> What breaks if we change a customer's credit limit?

[Northstar Parts](demos/northstar-parts/README.md) is a demo project: the order processing of an invented distributor. LegacyScope finds this in its sources:

| Source files | Programs | Procedures | Copybooks | Tables | Columns | Dependencies |
|---:|---:|---:|---:|---:|---:|---:|
| 12 | 10 | 5 | 2 | 5 | 22 | 78 |

Two programs contain the name `CREDIT_LIMIT`. A change of the column `CUSTOMERS.CREDIT_LIMIT` may affect nine programs and procedures:

| Affected entities | Programs | Procedures | Direct | Indirect | Maximum depth | Complete |
|---:|---:|---:|---:|---:|---:|---|
| 9 | 8 | 1 | 3 | 6 | 4 | `true` |

One of them is `EDIIMPORT`, which starts the import of electronic orders. It never mentions a credit limit, but it depends on one through four statements in four programs:

| Step | Dependency | Evidence |
|---:|---|---|
| 1 | `LOADLIMIT`, a procedure of `CREDITCHK`, reads `CREDIT_LIMIT` | [CREDITCHK.sqlrpgle:45–49](demos/northstar-parts/src/CREDITCHK.sqlrpgle#L45-L49) |
| 2 | `BOOKORDER` calls `CREDITCHK` | [BOOKORDER.sqlrpgle:57](demos/northstar-parts/src/BOOKORDER.sqlrpgle#L57) |
| 3 | `EDI850` calls `BOOKORDER` | [EDI850.sqlrpgle:51–52](demos/northstar-parts/src/EDI850.sqlrpgle#L51-L52) |
| 4 | `EDIIMPORT` calls `EDI850` | [EDIIMPORT.rpgle:17](demos/northstar-parts/src/EDIIMPORT.rpgle#L17) |

"Affected" does not mean "broken". The result shows the code that *may* be affected, so you know what to read and what to test. The [guided walkthrough](docs/demo-walkthrough.md) shows more in about three minutes.

## Quick start

Both ways begin in a copy of this repository.

### Explore the demo

You need [Node.js](https://nodejs.org/) 22.12 or later. Go is not necessary.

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

The command line needs [Go](https://go.dev/dl/) 1.27 or later, and only to build it. The result is one executable file.

```bash
cd backend
go build ./cmd/legacyscope
```

Try it with the sources of the demo. The first command describes the project, and the second one also calculates the impact of a change:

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

Then start the explorer as above, press **Open report** and choose one of the files. A report of `analyze` opens as a dependency graph, and a report of `impact` opens with the affected entities.

For your own project, replace the directory and the name. To find a target, open the report of `analyze`, select an object and press **Analyze impact**: the page shows the command for it. It never calculates an impact itself.

LegacyScope does not replace existing files. If you run a command again with the same `--output`, it stops with an error. Add `--overwrite` if you want to replace the old report. [Command line](docs/cli.md) describes all options and exit codes.

## Features

| Feature | Status |
|---|---|
| Dependency graph of programs, procedures, copybooks, tables and columns | Available |
| Impact analysis with the path to every affected entity | Available |
| Interactive explorer with an overview, a detailed view and an impact view | Available |
| Evidence for every dependency: file and line numbers | Available |
| Diagnostics for code that could not be analyzed | Available |
| JSON reports in a [documented format](docs/json-report.md) | Available |

Select an arrow in the graph to see every dependency behind it:

![The dependency graph of Northstar Parts. The arrow from the program CREDITCHK to the table CUSTOMERS is selected, and the inspector lists its four dependencies with the file CREDITCHK.sqlrpgle, lines 45 to 49.](docs/images/dependency-evidence.png)

## How it works

1. **Parse.** The command line reads the RPGLE sources and the SQL statements in them. It does not run or compile anything.
2. **Resolve.** It finds out which program, procedure, copybook, table or column each name means. If several are possible, it reports all of them as `AMBIGUOUS`.
3. **Trace.** For an impact analysis, it follows the dependencies from the target back to everything that uses it, over any number of steps.
4. **Report.** The result is one JSON file. The explorer shows it in your browser.

**Local.** Analysis runs locally and requires no AI service. The command line uses no network, and the explorer reads reports in the browser without uploading them.

**Verifiable.** Every dependency names its file and lines, so you can check it. If the analysis detects something that it cannot follow, for example a program name that is known only at run time, it reports a diagnostic, and the result says that it may be incomplete.

### Quality of the analysis

The [correctness audit](docs/correctness-audit.md) compares LegacyScope with results that were worked out by hand:

| Metric | Result |
|---|---:|
| Audit scenarios | 182 |
| Expected dependencies found | 947 of 947 |
| Unexpected dependencies | 0 |
| Expected affected entities found | 380 of 380 |

Please read these numbers with care:

- The scenarios are synthetic. They were written by the authors of LegacyScope from the documentation of IBM.
- No compiler of IBM i has checked their sources.
- No production project has been evaluated yet.
- One known defect is open: [ISSUE-066](docs/correctness-audit.md#issue-066-subfields-in-a-copybook-are-taken-for-calls). A copybook that contains only subfields can make a result look incomplete although nothing is missing.

## Supported source code

| Source | Status |
|---|---|
| Fully free RPGLE (`**FREE`) | Available, [documented subset](docs/mvp-scope.md#supported-constructs) |
| Embedded SQL | Available, [documented subset](docs/mvp-scope.md#supported-constructs) |
| Column-limited copybooks | Partial: free-form declarations only |
| Native files (`dcl-f`) | Partial: the table is known, record operations such as `READ` and `CHAIN` are not analyzed |
| Fixed-format RPG | Not supported |
| SQL DDL | Planned |
| COBOL | Planned |

Sources must be files in UTF-8 in a directory. LegacyScope does not connect to IBM i.

## Limitations

- **A complete result is not a guarantee.** `complete: true` means that the analysis detected nothing that could hide a dependency. It does not cover what it cannot detect: values that pass through variables, logical files and views, and tables with several names.
- **Names that are known only at run time are not resolved.** Dynamic calls, dynamic SQL and run-time file names get a diagnostic, and the impact of every target in the project counts as incomplete.
- **Subqueries, common table expressions and `UNION`** in SQL statements are reported, but not analyzed.
- **An empty result does not guarantee a safe change.** It says that nothing in the analyzed sources depends on the target. A job scheduler, a CL program or another system still can.

[MVP scope](docs/mvp-scope.md#known-limitations) has the complete list.

## Roadmap

These are plans without dates:

- **SQL DDL analysis**, so that the columns of tables are known from `CREATE TABLE`
- **COBOL analysis**
- **AI explanations** of code and business rules. They will be optional, and they will not replace the evidence in the code
- **Modernization recommendations**

## Documentation

Start here:

- [Demo walkthrough](docs/demo-walkthrough.md): LegacyScope in three minutes
- [Northstar Parts](demos/northstar-parts/README.md): the demo project, its business scenario and its expected results
- [Command line](docs/cli.md): commands, arguments, exit codes, messages and examples
- [Explorer](frontend/README.md): the web application, its commands and structure
- [MVP scope](docs/mvp-scope.md): what the first version supports, and what it does not
- [Changelog](CHANGELOG.md): what the versions contain, with known limitations

<details>
<summary>Technical documentation</summary>

- [Architecture](docs/architecture.md): principles, components and their contracts
- [Architecture decisions](docs/adr/): why the project is built the way it is
- [Data model](docs/data-model.md): entities, identifiers and JSON report format
- [Analysis pipeline](docs/analysis-pipeline.md): stages of an analysis run and special cases
- [Lexer](docs/lexer.md): tokens, positions and error recovery
- [RPGLE parser](docs/rpgle-parser.md): statements, declarations, scopes and recovery after syntax errors
- [SQL parser](docs/sql-parser.md): tables and columns in embedded SQL statements
- [Symbol resolver](docs/symbol-resolver.md): included files, roles of files, programs, procedures, variables, the symbol table, calls, tables and the resolved project
- [Dependency graph](docs/dependency-graph.md): nodes, edges, ownership, queries and checks
- [Impact analysis](docs/impact-analysis.md): targets, reverse search, choice of the path and completeness
- [JSON report](docs/json-report.md): canonical format, errors, and safe replacement of report files
- [Graph projection](docs/graph-projection.md): how a report becomes a graph, with control numbers
- [Visual impact analysis](docs/visual-impact-analysis.md): how the explorer shows affected entities and their paths, and where its results come from
- [Third-party notices](docs/third-party-notices.md): the libraries inside of ELK.js, the code of build tools, and their licenses
- [Testing](docs/testing.md): functional, memory and performance checks, fuzzing, race detector and rules for new tests
- [Continuous integration](docs/continuous-integration.md): the checks of every change, and how to run them yourself
- [Correctness audit](docs/correctness-audit.md): how many dependencies are found, missed and invented, with known defects
- [Integration testing](docs/integration-testing.md): generated large projects, their control numbers and changes between runs
- [Release](docs/release.md): preparing a version, building and checking the archives
- [Release readiness](docs/release-readiness.md): what was checked before the first version, what was not, and what is still missing
- [Reference samples](samples/rpgle/README.md): RPGLE projects with expected analysis results

</details>

## Development

The command line uses only the standard library of Go. Run its tests in `backend/`:

```bash
go test ./...
```

The explorer uses React, React Flow and ELK.js. Run its tests in `frontend/`:

```bash
npm test
```

GitHub Actions runs these tests for [every change](docs/continuous-integration.md), and once a week the race detector, fuzzing, large projects and performance checks. A third workflow builds and checks the archives of a release, and publishes nothing. [Testing](docs/testing.md) describes all other checks, for example of performance and of large projects, and [Explorer](frontend/README.md#commands) lists those of the web application. `go run ./tools/release` builds archives of the command line for Windows, Linux and macOS; see [Release](docs/release.md).

| Path | Purpose |
|---|---|
| `.github/workflows/` | The checks of every change, the longer ones of every week, and those of a release |
| `backend/cmd/` | Entry point of the command-line tool |
| `backend/internal/` | Analysis core |
| `backend/tests/` | Expected analysis results, the correctness audit and integration tests |
| `backend/tools/` | The tool that builds the release archives |
| `frontend/` | Explorer: the web application that shows reports |
| `demos/` | Demo project with a business scenario |
| `samples/` | Reference RPGLE projects with documented results |
| `docs/` | Project documentation |

## License

[MIT](LICENSE)
