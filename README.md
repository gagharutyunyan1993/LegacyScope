# LegacyScope

An open, local-first analyzer for understanding and modernizing legacy enterprise codebases.

> **Status:** early development. The command line analyzes [a defined subset of RPGLE](docs/mvp-scope.md) and writes a JSON report with programs, procedures, tables, their dependencies and the impact of a change. A [web application](frontend/README.md) shows this report as an interactive graph and explains the impact of a change.

## What it does

Point LegacyScope at a directory with RPGLE sources and get a JSON report with:

- programs, procedures, variables, database tables and columns
- their dependencies: calls, included files and access to tables
- **impact analysis**: what is affected if you change a given field, table or program
- diagnostics about detected problems and unsupported constructs

```bash
legacyscope analyze ./project --name ERP --output analysis.json
legacyscope impact ./project --target column:CUSTOMERS.CUSTOMER_ID --output impact.json
```

The options, exit codes and messages are described in [Command line](docs/cli.md).

## Explore the graph

The [explorer](frontend/README.md) shows a report as a graph. Select an arrow to see the lines of code behind it, or choose **Impact** to see what a change can affect and why. It runs in your browser, and reports never leave your computer. You need Node.js 22.12 or later:

```bash
cd frontend
npm ci
npm run dev
```

It starts with the demo project [Northstar Parts](demos/northstar-parts/README.md).

## What it will do

- generated documentation and business-rule explanations
- modernization recommendations
- answers to questions about the code

COBOL is planned for later.

## Principles

- **Verifiable results.** Every reported dependency points to a specific file and line of code.
- **Local-first.** The product can run entirely inside your infrastructure, so source code does not have to leave it. AI providers are pluggable, including local models.

## Building

The command line needs [Go](https://go.dev/dl/) 1.27 or later. There are no other dependencies.

```bash
cd backend
go test ./...
go build ./cmd/legacyscope
```

This creates the executable `legacyscope` (`legacyscope.exe` on Windows) in `backend/`. It runs on its own and can be copied to computers without Go. Try it with a sample project:

```bash
./legacyscope --help
./legacyscope analyze ../samples/rpgle/11-order-demo --name order-demo
./legacyscope impact ../samples/rpgle/11-order-demo --target column:CUSTOMERS.CUSTOMER_ID
```

The performance checks run separately:

```bash
go test -tags=performance -p 1 -count=1 -run '^TestPerformance' ./...
```

So do the tests of large projects with the compiled program, and of the release archives:

```bash
go test -tags=integration -count=1 ./tests/integration ./tools/release
```

[Testing](docs/testing.md) describes all kinds of checks. `go run ./tools/release` builds archives for Windows, Linux and macOS; see [Release](docs/release.md).

## Documentation

- [Command line](docs/cli.md): commands, arguments, exit codes, messages and examples
- [Architecture](docs/architecture.md): principles, components and their contracts
- [Data model](docs/data-model.md): entities, identifiers and JSON report format
- [Analysis pipeline](docs/analysis-pipeline.md): stages of an analysis run and special cases
- [Lexer](docs/lexer.md): tokens, positions and error recovery
- [RPGLE parser](docs/rpgle-parser.md): statements, declarations, scopes and recovery after syntax errors
- [SQL parser](docs/sql-parser.md): tables and columns in embedded SQL statements
- [Symbol resolver](docs/symbol-resolver.md): included files, roles of files, programs, procedures, variables, the symbol table, calls, tables and the resolved project
- [Dependency graph](docs/dependency-graph.md): nodes, edges, ownership, queries and checks
- [Impact analysis](docs/impact-analysis.md): targets, reverse search, choice of the path and completeness
- [JSON report](docs/json-report.md): canonical format, errors, and safe replacement of report files
- [Explorer](frontend/README.md): the web application, its commands and structure
- [Graph projection](docs/graph-projection.md): how a report becomes a graph, with control numbers
- [Visual impact analysis](docs/visual-impact-analysis.md): how the explorer shows affected entities and their paths, and where its results come from
- [Testing](docs/testing.md): functional, memory and performance checks, fuzzing, race detector and rules for new tests
- [Correctness audit](docs/correctness-audit.md): how many dependencies are found, missed and invented, with known defects
- [Integration testing](docs/integration-testing.md): generated large projects, their control numbers and changes between runs
- [Release](docs/release.md): preparing a version, building and checking the archives
- [Changelog](CHANGELOG.md): what the versions contain, with known limitations
- [MVP scope](docs/mvp-scope.md): what the first version supports
- [Architecture decisions](docs/adr/): why the project is built the way it is
- [Northstar Parts](demos/northstar-parts/README.md): a demo project that shows what a change of one column affects
- [Reference samples](samples/rpgle/README.md): RPGLE projects with expected analysis results

## Repository layout

| Path | Purpose |
|---|---|
| `backend/cmd/` | Entry point of the command-line tool |
| `backend/internal/` | Analysis core |
| `backend/tests/` | Expected analysis results, the correctness audit and integration tests |
| `backend/tools/` | The tool that builds the release archives |
| `frontend/` | Explorer: the web application that shows reports |
| `demos/` | Demo project with a business scenario |
| `samples/` | Sample RPGLE, COBOL and SQL sources |
| `docs/` | Project documentation |

## License

[MIT](LICENSE)
