# ADR-002: A Local Web Application That Reads JSON Reports

## Status

Accepted, December 2026.

## Context

A JSON report answers every question about the dependencies of a project, but people cannot read it. The explorer shows the report as a graph. The [principles](../architecture.md#principles) of the core apply to it as well:

- **Local-first.** Names of programs and tables can be confidential. A report must not leave the computer.
- **Evidence-based.** Everything on the screen must lead to the lines of code that prove it. Grouping must not lose a dependency.
- **Deterministic.** Two people with the same report should see the same picture.

The command line is useful without the explorer and must stay independent of it.

## Decision

The explorer is a static web application in `frontend/`. Its only connection to the core is the [JSON format](../data-model.md#json-format).

```mermaid
flowchart LR
    SRC[/RPGLE project/] --> CLI[LegacyScope CLI]
    CLI --> JSON[/analysis.json/]
    JSON --> LOAD[Local loader]
    LOAD --> CHECK[Validation]
    CHECK --> PROJECT[Graph projection]
    PROJECT --> LAYOUT[Layout]
    LAYOUT --> UI[Interactive graph]
```

- **No server.** The browser reads the file that the user chooses. There is no database, no account and no request with content of a report.
- **The report never changes.** The [projection](../graph-projection.md) is a pure function from a report and a view to objects and connections. The model, the projection, the layout and the state of the application do not know React, so they are tested without a browser.
- **Strict validation.** The explorer accepts exactly version `1.0`. It checks the format and then the references, because a wrong graph is worse than an error message.
- **Security by the platform.** The built page has a content security policy that only allows its own files. Fonts are a part of the application.

| Purpose | Library |
|---|---|
| Language, interface, build | TypeScript (strict), React, Vite |
| Drawing, moving and zooming the graph | React Flow (`@xyflow/react`) |
| Layout | ELK.js, in a web worker |
| Format of the report | Zod |
| Icons and fonts | Lucide, Inter, JetBrains Mono |
| Styles | CSS Modules and CSS variables |
| Tests | Vitest, Playwright |

All versions are exact in `package.json`, and `package-lock.json` fixes the indirect ones.

## Alternatives Considered

| Alternative | Why not |
|---|---|
| A web server in the Go program | It would add a port, a protocol and a life cycle to the command line, only to pass on a file that the browser can read itself |
| A desktop application | Installers and updates for three platforms, without an advantage for the first version |
| Cytoscape.js or Sigma.js | They draw on a canvas. That is faster for thousands of objects, but nobody can read these at once, and cards, keyboard access and tests are easier with HTML |
| Dagre | Smaller than ELK.js, but it does not lead lines around objects |
| A general state library | One reducer is enough |

## Consequences

Advantages:

- The files of the build can be copied to an isolated network. Any static web server is enough.
- The explorer works with reports from other computers and with old reports of the same format version.
- The core did not change.

Limitations and how to handle them:

- **Two definitions of the format.** `src/model/schema.ts` repeats `docs/data-model.md`. Reports of all reference samples, made by the real program, are part of the tests, and `npm run check:reports` finds differences.
- **No source text.** The report only contains positions, so the explorer shows a file and lines, but no code.
- **A web server is necessary.** Browsers do not start modules and workers from `file://`.
- **Large graphs.** Above 150 objects or 400 connections, the explorer shows only a [neighborhood](../graph-projection.md#large-graphs).
- **License of ELK.js.** It has the license EPL-2.0 (or GPL-3.0-or-later), all other libraries have permissive ones. It is used without changes, in a file of its own. The build writes the licenses of all libraries and fonts to `licenses.md`, which must stay with the application. Its worker contains [other libraries](../third-party-notices.md) with licenses of their own.
