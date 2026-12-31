# LegacyScope Explorer

The explorer visualizes [LegacyScope JSON reports](../docs/json-report.md) as interactive dependency and impact graphs with source evidence. It reads reports locally in the browser without uploads or persistent storage.

## Quick start

From the repository root, use [Node.js](https://nodejs.org/) 22.12 or later. The bundled demo requires only Node.js.

```bash
cd frontend
npm ci
npm run dev
```

Open the address printed by the development server. The default project is [Northstar Parts](../demos/northstar-parts/README.md). Browser testing currently covers Chromium.

To view your own project, generate a report with the [CLI](../docs/cli.md). Choose **Open report** in the explorer or drag the file onto the page.

```bash
legacyscope analyze ./project --name ERP --output analysis.json
```

The explorer accepts `analyze` and `impact` reports with schema version `1.0`. Validation checks the [data model](../docs/data-model.md) and [graph invariants](../docs/dependency-graph.md#errors). An invalid report displays an error and leaves the current project open.

## What you see

- **Overview** shows programs and tables. Procedures belong to their programs and columns to their tables. Arrows run from code to its dependencies. Labels show the number of grouped dependencies.
- **Detailed** shows individual procedures and columns.
- **Impact** shows affected entities and their [dependency paths](#impact-of-a-change).
- **Explorer** lists all objects. The search finds names and identifiers, including `creditchk`, `CUSTOMERS.ID` and `dep:4`. It switches views when necessary to reveal an entity.
- **Inspector** shows relationships for a selected entity, or all dependencies behind a selected arrow, with file and line numbers. Search highlights a matching dependency and opens the relevant section of long lists. Source text is outside the report.
- **Issues** lists diagnostics and highlights issues that can hide dependencies.

Press `Escape` to clear the selection. Drag nodes to reposition them and use **Reset** to restore the layout. [Graph projection](../docs/graph-projection.md) defines all rules.

## Impact of a change

In the demo project, choose **Impact**, or select an object and press **Analyze impact**. The list on the left groups the affected entities by distance. Select one to see its path in the graph and every step with its file and lines.

The CLI computes impact results. The explorer loads them from the report.

- The **demo project** includes precomputed results for all its targets.
- **Your own report** contains the result for one target when created with `legacyscope impact`. For another target, copy the generated command, run it and open the new report.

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
| `npm test` | Unit tests. CLI command tests require Bash and Go and skip when those are unavailable |
| `npm run test:browser` | Browser tests against the built app. First run `npx playwright install chromium` |
| `npm run test:versions` | Regenerates reports with a different CLI version and restores them in a temporary copy. Verifies that only versions and checksums change. Requires Go |
| `npm run test:performance` | Checks list processing for quadratic performance regressions. Run in isolation |
| `npm run test:large` | Generates a project with 1,002 files and measures report loading and impact rendering. Requires Go |
| `npm run check:reports` | Compares stored reports with current CLI output. Requires Go |
| `npm run generate:demo` | Regenerates the demo report and impact results. Requires Go |
| `npm run generate:fixtures` | Regenerates test reports and impact results. Requires Go |

Regenerate and review the stored reports whenever the analyzer, its [version](../docs/release.md#reports-of-the-explorer) or a sample changes. Use `check:reports` to verify them. Generation replaces old reports only after validating all new ones. Set `LEGACYSCOPE_BINARY` to use an existing executable.

## Publishing the files

`npm run build` creates everything in `dist/`, including the fonts and the [licenses of the libraries](#licenses-of-the-libraries). Publish the entire directory, including `licenses.md`. Keep the [MPL 2.0 notice](../LICENSE) and make the corresponding source available to users. `licenses.md` names the tag of a stable version. For a development build it refers users to whoever provided the build, so be ready to give them its exact source code. If you publish a modified explorer, change `sourceNotice` in `scripts/licenses.ts` so that it leads to your source code. Use a static web server at any path. Browsers block module loading through `file://`.

## Licenses of the libraries

Vite creates `dist/licenses.md` and `scripts/licenses.ts` adds the notices that the package metadata omits.

- **`react-compiler-runtime`** contains no license file. Its notice comes from `scripts/licenses/react.txt`, a copy of the [license of React](https://github.com/facebook/react/blob/v19.3.1/LICENSE), whose repository contains this package.
- **ELK.js** is distributed under the EPL-2.0, which requires source code availability information. The notice points to ELK.js and its Java source project, ELK.
- **The worker of ELK.js** contains parts of GWT, Guava, EMF for GWT and Xbase, which the package does not mention. The ELK.js section lists their versions, licenses, source links and copyright notices. [Third-party notices](../docs/third-party-notices.md) explains where this list comes from and what is uncertain.
- **Build tools** write parts of their own code into the files. The section "Runtime code included by build tools" names them; see [Code of build tools](../docs/third-party-notices.md#code-of-build-tools).

Source links are text in `licenses.md`. Generating these notices requires no network access.

`npm run build` fails and leaves no `licenses.md` when any of these checks fails.

- a library has no license,
- the ELK.js version or actual worker asset has not been verified,
- the build cannot identify which worker the page starts,
- a build tool adds a module that is not one of the [known ones](../docs/third-party-notices.md#code-of-build-tools). Look at its code and its license first, then add its exact identifier and its notices to `TOOLS` in `scripts/licenses.ts`,
- `react-compiler-runtime` has an unverified version and no license file (the build uses a license included in the package when present),
- a text in `scripts/licenses/` is missing, damaged or changed,
- a notice in `licenses.md` is missing, repeated or changed.

`npm test` builds the explorer in a temporary directory and checks the notices against the installed packages and the expected lists of 22 libraries, build tools and worker components.

### Stored texts

`scripts/licenses/` holds the texts that no package contains. `APPROVED` in `scripts/licenses.ts` holds the SHA-256 of each file. The build verifies each stored license against its approved hash.

| File | Source |
|---|---|
| `react.txt` | [React 19.3.1](https://github.com/facebook/react/blob/v19.3.1/LICENSE) |
| `apache-2.0.txt` | [Apache Software Foundation](https://www.apache.org/licenses/LICENSE-2.0.txt), the same file as in Guava 31.1 |
| `epl-1.0.txt` | [EMF for GWT](https://github.com/Axellience/emfgwt/blob/maven-central/LICENSE). The words are those of the [Eclipse Foundation](https://www.eclipse.org/legal/epl-v10.html) |
| `apache-1.1-xerces.txt` | Header of `RegEx.java` in the [source code of `emf-ecore` 2.12.4](https://repo1.maven.org/maven2/com/genmymodel/emf/gwt/emf-ecore/2.12.4/emf-ecore-2.12.4-sources.jar), without the characters of the comment |
| `mit.txt` | The license of [Vite](https://github.com/vitejs/vite/blob/v8.4.6/LICENSE) without the heading and the copyright notice. The words are the same for all build tools |
| `harmony-notice.txt` | The first three paragraphs of the [`NOTICE` of Apache Harmony](https://github.com/apache/harmony/blob/02970cb7227a335edd2c8457ebdde0195a735733/classlib/NOTICE) |

Restore a damaged license with Git. Before intentionally updating or adding one, review it against the source and commit the verified text together with its checksum (`sha256sum scripts/licenses/*`).

### After an update or a new library

1. Run `npm test`. It names every library, version or license that is not in the list of `tests/unit/licenses.test.ts`.
2. Review the new package license and redistribution terms, then update the expected list.
3. For another version of `react-compiler-runtime`: if the package now contains a license file, the build uses it, and the entry and the copy in `scripts/` can be deleted. Otherwise compare the copy with the license in the repository of React, and change the version in `scripts/licenses.ts`.
4. For another version of ELK.js: follow [Updating ELK.js](#updating-elkjs).
5. For another version of Vite, or if the build finds code of an unknown tool: look at the code and its origin as in [Code of build tools](../docs/third-party-notices.md#code-of-build-tools), and update that table, `TOOLS` in `scripts/licenses.ts` and the list in `tests/unit/licenses.test.ts`.
6. Review the diff of `dist/licenses.md`.

### Updating ELK.js

The generated worker lacks a component inventory in the package. Review every new ELK.js version, including patches.

1. Open the [release](https://github.com/kieler/elkjs/releases) of ELK.js. It says which version of ELK it contains; the two numbers can be different. Open both addresses.
2. Compare `build.gradle` of the old and the new version. It names the versions of GWT, Guava, EMF for GWT and Xbase, and any new library.
3. Run `npm test`. "the worker contains no library that is not in the list" names every new package. It cannot notice another version of a known library: that is only in `build.gradle`.
4. For every component with another version, and for every new one: read the license, the `NOTICE` and the headers of the files in the source code of exactly this version, as in [Third-party notices](../docs/third-party-notices.md#how-the-contents-were-determined). Look for code of others, such as that of Apache Harmony and Apache Xerces.
5. Update that document, the notices, versions and addresses in `scripts/licenses.ts`, and the lists in `tests/unit/licenses.test.ts`.
6. After the review, record the SHA-256 of `node_modules/elkjs/lib/elk-worker.min.js` in `scripts/licenses.ts` and the documentation.

## Structure

| Path | Contents |
|---|---|
| `src/model/` | Format and validation of reports, index of entities, search, relations, steps of an impact. No React |
| `src/graph/` | Projection, graph of an impact, layout and neighborhood. Only `useGraph.ts` knows React |
| `src/app/` | State, page and measurement of times |
| `src/features/report/` | Opening and dropping files |
| `src/components/` | Graph, explorer, inspector, impact and issues |
| `scripts/reports.mjs`, `scripts/reportCommands.mjs` | Creates and checks reports with the real command line |
| `scripts/licenses.ts`, `scripts/licenses/` | Completes and checks the licenses of the built files; the texts that no package contains |
| `public/demo/` | Report of the demo project and its impact results |
| `tests/unit/`, `tests/e2e/`, `tests/performance/` | Unit tests, browser tests and measurements |
| `tests/versions/` | Stored reports after a change of the version |
| `tests/synthetic.ts` | Reports of any size for tests of long lists |
| `tests/fixtures/` | Reports of the [reference samples](../samples/rpgle/README.md) |
| `tests/impacts/` | Impact results for all targets of these samples |

## Tests of the report scripts

`scripts/reports.mjs` only passes the system on to `runCommand` in `scripts/reportCommands.mjs`. A test can therefore pass a function in place of Go and the command line.

- `tests/unit/reportCommands.test.ts` checks what the commands do with good, damaged and missing reports. It starts no process.
- `tests/unit/reportScript.test.ts` runs the real script with Node.js in place of Go. It checks exit codes, output, slow and hanging programs, and commands that run at the same time.

Windows can need seconds to start a process while other programs use all processors. Tests that start one therefore use `tests/unit/processes.ts`: the process is ended after 90 seconds, and the test after 120. All other tests keep the limit of Vitest. Set `LEGACYSCOPE_TEST_DELAY` to a number of milliseconds to make every stand-in slower.

`scripts/reports.mjs` ends a program that takes longer than 15 minutes, and keeps the old reports. `go test` ends itself after 10 minutes.

## Privacy

The built page has a content security policy: it can load only its own files and cannot connect to other servers. There are no trackers, cookies or stored data. Names, messages and paths of a report are always shown as text. The browser tests check all of this, and every browser test fails if the page sends anything but `GET` requests to its own server.

The page contains one link to another site: the name of React Flow in the corner of the graph.

## Performance

Browser developer tools display timings for `legacyscope:load`, `projection`, `layout`, `render` and `impact`. `npm run test:large` prints them for a project with 1,002 files and 5,000 dependencies and fails if one takes many times as long as usual. It waits for the initial demo to render before measuring the large project.

ELK.js works in a web worker, so the page stays usable during the layout.

[ADR-002](../docs/adr/002-frontend-architecture.md) explains the architecture and the choice of the libraries.
