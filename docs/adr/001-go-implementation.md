# ADR-001: Go as the Primary Implementation Language

## Status

Accepted, December 2026. Replaces the preliminary choice of Python with FastAPI.

## Context

The analysis core is a command-line tool that reads a directory of source files and writes a JSON report. Its [principles](../architecture.md#principles) set the requirements for the language:

- **Local-first.** Companies run the tool inside their own infrastructure, often on machines without internet access and with strict rules about installed software. Installation should be as simple as possible.
- **Deterministic.** The same input must give byte-identical reports on Windows, Linux and macOS.
- **Fault-tolerant.** A failure while parsing one file must not stop the analysis.
- **Scale.** Legacy systems can have thousands of source files.

The lexer, parser and resolver are written by hand, and the only graph algorithm needed is breadth-first search. The core therefore depends little on third-party libraries.

No code had been implemented when the decision was made, so changing languages required only documentation updates.

## Decision

The analysis core and the CLI are written in Go. The module is named `legacyscope` and its root is `backend/`.

- Only the standard library is used for now. Adding a dependency needs a reason that is worth the extra cost of review and updates.
- Packages are placed under `internal/`, so there is no public Go API to keep stable. The public interfaces are the CLI and the JSON report.
- Tests use the standard `testing` package.

The web interface has a separate architecture decision.

## Alternatives Considered

| Language | For | Against |
|---|---|---|
| Python | Fastest to prototype; NetworkX; the largest AI ecosystem | Users need an interpreter and packages, or a bundled runtime; slow for a hand-written parser; types are checked only by separate tools |
| TypeScript | One language for the core and the web interface | Users need Node.js or a bundled runtime; parsing on several cores needs worker threads |
| Rust | Single binary; best performance; enums with exhaustive matching suit parsers well | Slower development and a steeper learning curve; the performance advantage over Go is not needed for this workload |

Python's main advantages matter least here: the core must work [without language models](../architecture.md#principles), and its graph needs are small.

## Consequences

Advantages:

- One executable file without a runtime. It can be built for all target platforms on one machine and copied to an isolated network.
- Static types and fast builds.
- Files can later be parsed in parallel with goroutines, without changing the architecture.
- The standard library covers file access, hashing, JSON and testing.

Limitations and how to handle them:

- **No exhaustive matching.** The compiler does not report a missing case for a new enum value. Tests must cover every value.
- **Map iteration order is random.** Report data must never depend on it. Lists are sorted before they are written.
- **`encoding/json` cannot produce the [canonical format](../data-model.md#json-format).** It always escapes U+2028 and U+2029, which the format requires to be written as they are, writes `nil` lists as `null` and replaces invalid UTF-8 without an error. The `report` package therefore uses `encoding/json/v2`, which is part of the standard library since Go 1.27; see [JSON Report](../json-report.md#implementation). It is not available in a build with `GOEXPERIMENT=nojsonv2`.
- **Panics.** An unexpected failure in a parser is a panic. The pipeline must recover from it for each file and report `PARSER_FAILURE`. A panic in another goroutine cannot be recovered from outside, so parallel parsing must recover inside each goroutine.
- **Smaller AI ecosystem.** AI features can use the JSON report from a separate process in any language.
