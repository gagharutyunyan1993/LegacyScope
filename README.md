# LegacyScope

An open, local-first analyzer for understanding and modernizing legacy enterprise codebases.

> **Status:** early development. The command line exists, and so do all parts of the analysis: they find and parse the RPGLE sources of a project, resolve them into entities and dependencies, build the dependency graph, analyze the impact of a change and write the JSON report without risk for the analyzed files. The first steps, up to the parsed sources, are connected; the others and the command line are not yet.

## What it will do

Point LegacyScope at a legacy codebase and get:

- an interactive map of programs, database tables and their dependencies
- **impact analysis**: what is affected if you change a given field, table or program
- generated documentation and business-rule explanations
- modernization recommendations
- answers to questions about the code

The first version will support a defined subset of RPGLE. COBOL is planned for later.

## Principles

- **Verifiable results.** Every reported dependency points to a specific file and line of code.
- **Local-first.** The product can run entirely inside your infrastructure, so source code does not have to leave it. AI providers are pluggable, including local models.

## Building

You need [Go](https://go.dev/dl/) 1.27 or later. There are no other dependencies.

```bash
cd backend
go test ./...
go build ./cmd/legacyscope
```

This creates the executable `legacyscope` (`legacyscope.exe` on Windows) in `backend/`. Run it with `--help` to see the commands:

```bash
./legacyscope --help
```

`analyze` and `impact` currently only check their arguments.

## Documentation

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
- [MVP scope](docs/mvp-scope.md): what the first version supports
- [Architecture decisions](docs/adr/): why the project is built the way it is
- [Reference samples](samples/rpgle/README.md): RPGLE projects with expected analysis results

## Repository layout

| Path | Purpose |
|---|---|
| `backend/cmd/` | Entry point of the command-line tool |
| `backend/internal/` | Analysis core |
| `backend/tests/` | Expected analysis results |
| `frontend/` | Web interface |
| `samples/` | Sample RPGLE, COBOL and SQL sources |
| `docs/` | Project documentation |

## License

[MIT](LICENSE)
