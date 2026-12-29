# Third-Party Notices

Vite generates `licenses.md` for the libraries in the explorer build. We supplement it with notices for [components embedded in ELK.js](#components-in-the-worker) and [runtime code added by build tools](#code-of-build-tools).

ELK.js lays out the graph in a worker, `elk-worker.min.js`. Compiling the worker from Java to JavaScript embedded parts of several libraries. Neither the worker nor the `elkjs` package lists these components. The tables below identify them and explain which notices we include.

This inventory covers ELK.js 0.12.2. It documents the files we inspected and does not provide legal advice. The [explorer README](../frontend/README.md#licenses-of-the-libraries) explains how the build checks notices and [how to review an ELK.js update](../frontend/README.md#updating-elkjs).

## How the contents were determined

- **Classes.** GWT registers most classes by package name, even in minified output. We matched each package to a library and checked the unminified `elk-worker.js` for classes containing only static methods.
- **Versions.** We used the versions in the [ELK.js 0.12.2 build file](https://github.com/kieler/elkjs/blob/0.12.2/build.gradle). The worker contains no version numbers.
- **Licenses.** For each class outside ELK, we checked the source header in the matching Maven Central source archive against the license in the source repository and the Maven metadata.

The worker in the explorer build matches the file we inspected byte for byte. Its SHA-256 is `217396b27499391bf3a44890a9c54946ce9e1449fec5c2e195ad1df7f8aa7443`.

## Components in the worker

| Component | Version | In the worker, for example | License |
|---|---|---|---|
| Eclipse Layout Kernel (ELK), with the adapter of ELK.js | 0.12.2 | `org.eclipse.elk.*` | EPL-2.0 or GPL-3.0-or-later |
| GWT: library, emulation of the Java runtime, code of the compiler | 2.13.0 | `JavaScriptExceptionBase`, `JSONObject`, `java.util.TreeMap` | Apache-2.0 |
| Guava, as `guava-gwt` | 31.1-jre | `Optional`, `ArrayListMultimap` | Apache-2.0 |
| EMF for GWT, `emf-common` and `emf-ecore` of `com.genmymodel.emf.gwt` | 2.12.4 | `BasicEList`, `EObject`, `EcorePackageImpl` | EPL-1.0 |
| Xtext Xbase library, `org.eclipse.xtext.xbase.lib` | 2.36.0 | `ExclusiveRange`, the only class | EPL-2.0 |

Two of these components embed code from other projects.

| Origin | Inside of | In the worker | License |
|---|---|---|---|
| Apache Harmony | GWT | `java.math` (`BigInteger`, `BigDecimal` and helpers), `java.util.Random` | Apache-2.0 |
| Android, with a header of the Apache Software Foundation | GWT | `java.io.OutputStream`, `java.io.FilterOutputStream` | Apache-2.0 |
| Apache Xerces | EMF for GWT | `RegEx` and `DataValue` in `org.eclipse.emf.ecore.xml.type.internal` | Apache Software License 1.1, in addition to EPL-1.0 |
| Red-black tree of Julienne Walker | GWT | `java.util.TreeMap` | Public domain, as the source file says |

All other package names in the worker begin with `java.` or `javaemul.` and belong to the emulation of the Java runtime in GWT.

## Licenses and notices

| Component | Where the license was read | `NOTICE` | Source code |
|---|---|---|---|
| GWT | Headers of the files; `COPYING` in `gwt-user.jar`; [`COPYING` of the distribution](https://github.com/gwtproject/gwt/blob/2.13.0/distro-source/core/src/COPYING) | None. `COPYING` lists other software, but only tools of the compiler, which are not in the worker | [Tag 2.13.0](https://github.com/gwtproject/gwt/tree/2.13.0) |
| Guava | Headers; [`COPYING`](https://github.com/google/guava/blob/v31.1/COPYING) | None | [Tag v31.1](https://github.com/google/guava/tree/v31.1) |
| EMF for GWT | Headers; [`LICENSE`](https://github.com/Axellience/emfgwt/blob/maven-central/LICENSE); Maven metadata | None. The archives contain no license file | [`emf-common`](https://repo1.maven.org/maven2/com/genmymodel/emf/gwt/emf-common/2.12.4/emf-common-2.12.4-sources.jar) and [`emf-ecore`](https://repo1.maven.org/maven2/com/genmymodel/emf/gwt/emf-ecore/2.12.4/emf-ecore-2.12.4-sources.jar). The [repository](https://github.com/Axellience/emfgwt/tree/maven-central) has no tag for 2.12.4 |
| Xbase | Header; `about.html` in the archive; [`LICENSE`](https://github.com/eclipse-xtext/xtext/blob/v2.36.0/LICENSE) | [`NOTICE.md`](https://github.com/eclipse-xtext/xtext/blob/v2.36.0/NOTICE.md) describes the project and names libraries that are not in the worker. It asks for no further notice | [Tag v2.36.0](https://github.com/eclipse-xtext/xtext/tree/v2.36.0) |
| ELK | Headers; [`LICENSE.md`](https://github.com/eclipse-elk/elk/blob/v0.12.2/LICENSE.md) | [`NOTICE.md`](https://github.com/eclipse-elk/elk/blob/v0.12.2/NOTICE.md), the same. libavoid (LGPL), which it names, is not in the worker | [Release v0.12.2](https://github.com/eclipse-elk/elk/releases/tag/v0.12.2) |

In addition to the ELK.js license and source links, the ELK.js section of `licenses.md` includes the following notices.

- **Apache License 2.0.** Section 4 requires a copy of the license. One copy is enough for GWT, Guava, Harmony and Android, if their names stand next to it.
- **Eclipse Public License 1.0.** Section 3 requires a statement that the source code is available, and how to obtain it. The text is different from version 2.0.
- **Eclipse Public License 2.0** for Xbase. It is the text of ELK.js itself. The source code has to be named.
- **Apache Software License 1.1** with the copyright of the Apache Software Foundation. Its second condition requires both for binary forms, the third an acknowledgment. The text comes from the header of `RegEx.java`. The header of `DataValue.java` differs in one sentence, which is quoted.
- **`NOTICE` of Apache Harmony.** The headers of the files refer to a `NOTICE`, but GWT does not include it. The part that can concern the files in the worker is included; the parts about the module TEXT and about Derby are not.
- **Copyright notices** from the headers. The compiler removes all comments.

## Only used to build

The following build dependencies are absent from both the worker and the explorer bundle.

- of the build of ELK.js: the compiler of GWT (`gwt-dev`) with its tools, the generator of the ELK metadata (`melk`), Xtext and Xtend. The Xtend library is on the class path, but no class of it is in the worker;
- of the explorer: the development packages in `package-lock.json`, except for the [code that Vite and Rolldown write](#code-of-build-tools) into the built files.

## Code of build tools

Some build tools insert their own runtime code into generated files. We compared an unminified explorer build with the source of each tool. The section "Runtime code included by build tools" in `licenses.md` lists the individual copyright notices followed by the shared MIT license text.

| Tool | In the built explorer | Origin and evidence | Notice |
|---|---|---|---|
| `browser-pack`, a part of Browserify | The loader for the two modules inside of `elk-api.js` | Equal to `_prelude.js` of `browser-pack` 6.1.0, character by character | The license names no copyright holder, so `licenses.md` says this and names the author in `package.json` |
| `umd` | The wrapper around `elk-api.js` | Equal to the template in `index.js` of `umd` 3.0.3, with the name `ELK` | Forbes Lindesay |
| Babel | `_typeof`, `_classCallCheck`, `_createClass` and their helpers in `elk-api.js`; the helpers `typeof`, `toPrimitive`, `toPropertyKey` and `defineProperty` in `@xyflow/react` and `@xyflow/system` | The helper `typeof` contains the text `@babel/helpers - typeof`. The others are in the package `@babel/helpers` | Sebastian McKenzie and other contributors. The second notice, of Facebook, is only for the helpers `regenerator*`, which are not there |
| Rolldown | `rolldown/runtime.js`: `__commonJSMin`, `__copyProps`, `__toESM`, `__require` | [`runtime-base.js`](https://github.com/rolldown/rolldown/blob/v1.6.0/crates/rolldown/src/runtime/runtime-base.js) and [`runtime-tail.js`](https://github.com/rolldown/rolldown/blob/v1.6.0/crates/rolldown/src/runtime/runtime-tail.js) | VoidZero Inc. & Contributors |
| esbuild | The same functions | They have the names and almost the same code as in [`runtime.go`](https://github.com/evanw/esbuild/blob/v0.25.0/internal/runtime/runtime.go) of esbuild. The comment at `__require` was taken over with the numbers of the issues of esbuild. `THIRD-PARTY-LICENSE` of Rolldown contains its license | Evan Wallace |
| Vite | `vite/modulepreload-polyfill.js` | Vite 8 takes this file from [Rolldown](https://github.com/rolldown/rolldown/tree/v1.6.0/crates/rolldown_plugin_vite_module_preload_polyfill); earlier versions of Vite contained it themselves | VoidZero Inc. and Vite contributors |
| es-module-shims | The same code | The README of that directory says that it is based on es-module-shims, and contains the license | Guy Bedford |

We found no separate runtime code from two other tools.

- **Browserify.** The bundle includes only its `browser-pack` and `umd` output. Browserify can also inject Node.js module replacements under a separate license. `elk-api.js` contains only two modules, both from ELK.js.
- **Rollup.** Rolldown lists Rollup in `THIRD-PARTY-LICENSE`, but its runtime and the built files contain no Rollup helpers.

Neither tool contributed runtime code to the worker.

The notices omit version numbers. `package-lock.json` pins our Vite and Rolldown versions. For prebuilt libraries we could identify the source versions listed in the table for comparison, but could not confirm which tools built the published files.

The build recognizes this code in two ways, which it never mixes:

- **Modules that a tool adds** are recognized only by their complete identifier. `\0rolldown/runtime.js` and `\0vite/modulepreload-polyfill.js` are known. Any other module whose identifier contains `\0` or is no complete path fails the build, whatever its code looks like. Different letters, a query or a longer name make it another module.
- **Code inside of a library** has no identifier of its own. It is recognized by characteristic snippets in ordinary files.

Modules without any code in the built files are not checked. Vite adds `\0vite/preload-helper.js` as soon as the page loads code with `import(...)`. The explorer does not do that, so nobody has checked this module, and the build would fail.

## Uncertainties

- **Component versions.** The inventory relies on the build file. We have not independently rebuilt the ELK.js worker.
- **Apache Harmony.** GWT does not identify the Harmony version it used. We used the [last NOTICE in the Harmony repository](https://github.com/apache/harmony/blob/02970cb7227a335edd2c8457ebdde0195a735733/classlib/NOTICE).
- **Class coverage.** The compiler can move methods between classes and remove unused methods. We found registered classes for each listed library, but individual classes may have lost their names.
- **Runtime detection.** Code embedded in a prebuilt library may lack the snippets we search for. Review the [build tool code](#code-of-build-tools) after each update.
