# LegacyScope

An open, local-first analyzer for understanding and modernizing legacy enterprise codebases.

> **Status:** early development. The repository currently contains the project structure, design documents and reference samples; none of the features below are implemented yet.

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

## Documentation

- [Architecture](docs/architecture.md): principles, components and their contracts
- [Data model](docs/data-model.md): entities, identifiers and JSON report format
- [Analysis pipeline](docs/analysis-pipeline.md): stages of an analysis run and special cases
- [MVP scope](docs/mvp-scope.md): what the first version supports
- [Reference samples](samples/rpgle/README.md): RPGLE projects with expected analysis results

## Repository layout

| Path | Purpose |
|---|---|
| `backend/app/` | API, parsers, analyzers, models and services |
| `backend/tests/` | Backend tests and expected analysis results |
| `frontend/` | Web interface |
| `samples/` | Sample RPGLE, COBOL and SQL sources |
| `docs/` | Project documentation |

## License

[MIT](LICENSE)
