# LegacyScope Explorer

A web application that shows a [JSON report](../docs/json-report.md) of LegacyScope as an interactive graph: which programs use which tables, what a change can affect, and which lines of code prove it.

Reports are read in the browser. They are not uploaded, not stored, and there is no server to send them to.

## Quick start

You need [Node.js](https://nodejs.org/) 22.12 or later. Go is not necessary.

```bash
cd frontend
npm ci
npm run dev
```

Open the address that the command prints. The explorer starts with the demo project [Northstar Parts](../demos/northstar-parts/README.md). It is tested with Chromium; other browsers have not been checked yet.

To see your own project, create a report and open it with **Open report**, or drop the file on the page:

```bash
legacyscope analyze ./project --name ERP --output analysis.json
```

Reports of `analyze` and `impact` with the schema version `1.0` are accepted. A report must follow the [data model](../docs/data-model.md) and must not [contradict itself](../docs/dependency-graph.md#errors). If a file cannot be read, the page says why, and the current project stays open.

## What you see

- **Overview** shows programs and tables. Procedures belong to their programs and columns to their tables. An arrow leads from the code to what it uses, and its number says how many dependencies it stands for.
- **Detailed** shows procedures and columns as objects of their own.
- **Impact** shows what a change can affect, see [below](#impact-of-a-change).
- **Explorer** lists all objects. The search finds names and identifiers, for example `creditchk`, `CUSTOMERS.ID` or `dep:4`, and switches the view if the object is hidden.
- **Inspector** shows the relations of the selected object, or every dependency behind the selected arrow with its file and lines. A dependency that is chosen in the search is marked there, and long lists begin near it. Reports contain no source text, so the explorer cannot show code.
- **Issues** lists the diagnostics. The page warns if one of them can hide dependencies.

`Escape` resets the selection. Objects can be moved, and **Reset** puts them back. [Graph projection](../docs/graph-projection.md) defines all rules.

## Impact of a change

In the demo project, choose **Impact**, or select an object and press **Analyze impact**. The list on the left groups the affected entities by distance. Select one to see its path in the graph and every step with its file and lines.

The results come from the command line; the explorer never calculates them:

- The **demo project** has stored results for all its targets.
- **Your own report** contains the result for one target if `legacyscope impact` created it. For any other target, the page shows the command with a button to copy it. Run it and open the new file:

```bash
legacyscope impact ./project --name ERP --target column:CUSTOMERS.CREDIT_LIMIT --output impact.json
```

[Visual impact analysis](../docs/visual-impact-analysis.md) defines the view and its limits.

## Commands

| Command | Purpose |
|---|---|
| `npm run dev` | Development server |
| `npm run build` | Checks the types and creates `dist/` |
| `npm run preview` | Serves `dist/` |
| `npm test` | Unit tests. Those that run the command for a missing result need Bash and Go, and are skipped without them |
| `npm run test:browser` | Browser tests with the built files. Once before: `npx playwright install chromium` |
| `npm run test:versions` | Creates the stored reports with another version of the command line and back, in a copy, and checks that only the version and the checksums change. Needs Go |
| `npm run test:performance` | Checks that the time for lists grows with the size of the report and not with its square. Nothing else should run at the same time |
| `npm run test:large` | Creates a project with 1,002 files and measures how the explorer opens it and shows an impact. Needs Go |
| `npm run check:reports` | Checks that all stored reports are what LegacyScope reports now. Needs Go |
| `npm run generate:demo` | Creates the demo report and its impact results again. Needs Go |
| `npm run generate:fixtures` | Creates the reports and impact results for the tests again. Needs Go |

The stored reports are never edited by hand. If the analyzer, its [version](../docs/release.md#reports-of-the-explorer) or a sample changes, run `check:reports`, generate the reports and look at the difference. Old reports are only replaced after all new ones are complete and checked, so they survive a failure. The environment variable `LEGACYSCOPE_BINARY` can name a compiled program instead of Go.

## Publishing the files

`npm run build` creates everything in `dist/`, including the fonts and the [licenses of the libraries](#licenses-of-the-libraries). Publish the directory as a whole, so that `licenses.md` stays with the application. Any static web server can serve it from any path. Opening `index.html` directly does not work, because browsers do not load modules from `file://`.

## Licenses of the libraries

Vite writes the license of every library in the built files to `dist/licenses.md`. `scripts/licenses.ts` adds two things that Vite cannot know:

- **`react-compiler-runtime`** contains no license file. Its notice comes from `scripts/licenses/react.txt`, a copy of the [license of React](https://github.com/facebook/react/blob/v19.3.1/LICENSE), whose repository contains this package.
- **ELK.js** is distributed under the EPL-2.0, which requires a statement where its source code is. The notice names ELK.js and the Java project ELK, from which it is generated.

The page never loads these addresses; they are only text in `licenses.md`. The build needs no network for them.

`npm run build` fails and leaves no `licenses.md` if a library has no license, if one of the two libraries has a version that nobody has checked, or if a notice is missing, repeated or changed. `npm test` builds the explorer in a temporary directory and compares the file with the installed packages and with a list of all 22 libraries.

After an update or a new library:

1. Run `npm test`. It names every library, version or license that is not in the list of `tests/unit/licenses.test.ts`.
2. Look at the license in the new package: is it still the same one, and may the library be distributed with the explorer? Then correct the list.
3. For another version of `react-compiler-runtime`: if the package now contains a license file, the build uses it, and the entry and the copy in `scripts/` can be deleted. Otherwise compare the copy with the license in the repository of React, and change the version in `scripts/licenses.ts`.
4. For another version of ELK.js: its [release](https://github.com/kieler/elkjs/releases) says which version of ELK it contains. The two numbers can be different. Open both addresses, and change the versions and addresses in `scripts/licenses.ts` and in the test.
5. Read the difference of `dist/licenses.md` before and after the update.

## Structure

| Path | Contents |
|---|---|
| `src/model/` | Format and validation of reports, index of entities, search, relations, steps of an impact. No React |
| `src/graph/` | Projection, graph of an impact, layout and neighborhood. Only `useGraph.ts` knows React |
| `src/app/` | State, page and measurement of times |
| `src/features/report/` | Opening and dropping files |
| `src/components/` | Graph, explorer, inspector, impact and issues |
| `scripts/reports.mjs` | Creates and checks reports with the real command line |
| `scripts/licenses.ts` | Completes and checks the licenses of the built files |
| `public/demo/` | Report of the demo project and its impact results |
| `tests/unit/`, `tests/e2e/`, `tests/performance/` | Unit tests, browser tests and measurements |
| `tests/versions/` | Stored reports after a change of the version |
| `tests/synthetic.ts` | Reports of any size for tests of long lists |
| `tests/fixtures/` | Reports of the [reference samples](../samples/rpgle/README.md) |
| `tests/impacts/` | Impact results for all targets of these samples |

## Privacy

The built page has a content security policy: it can load only its own files and cannot connect to other servers. There are no trackers, cookies or stored data. Names, messages and paths of a report are always shown as text. The browser tests check all of this, and every browser test fails if the page sends anything but `GET` requests to its own server.

The page contains one link to another site: the name of React Flow in the corner of the graph.

## Performance

The four steps from a file to a picture are recorded as `legacyscope:load`, `projection`, `layout` and `render`, and the graph of an impact as `impact`; the developer tools of the browser show them. `npm run test:large` prints them for a project with 1,002 files and 5,000 dependencies and fails if one takes many times as long as usual. It first waits until the demo project is painted, so its times never count for the large one.

ELK.js works in a web worker, so the page stays usable during the layout.

[ADR-002](../docs/adr/002-frontend-architecture.md) explains the architecture and the choice of the libraries.
