# Third-Party Notices of ELK.js

The layout of the explorer comes from ELK.js. Its worker, `elk-worker.min.js`, was translated from Java to JavaScript and contains parts of further libraries. Neither the package `elkjs` nor the worker names them. This document lists what is inside, under which license, and which notices follow from that.

It describes ELK.js 0.12.2 and states facts about files. It is no legal advice. The build adds the notices to `licenses.md` and checks them; the [README of the explorer](../frontend/README.md#licenses-of-the-libraries) describes how, and what to do [after an update of ELK.js](../frontend/README.md#updating-elkjs).

## How the contents were determined

- **Classes.** The compiler of GWT registers most classes with the name of their package, also in the minified file. All package names of the worker were extracted and assigned to a library. `elk-worker.js` of the same package, which is not minified, also shows classes with static functions only.
- **Versions.** The [build file of ELK.js 0.12.2](https://github.com/kieler/elkjs/blob/0.12.2/build.gradle) names them. The worker itself contains no version numbers.
- **Licenses.** For every class outside of ELK, the header of its source file was read, in the source archives of exactly these versions on Maven Central. The licenses in the source repositories and in the Maven metadata were compared with it.

The worker that was examined has the SHA-256 `217396b27499391bf3a44890a9c54946ce9e1449fec5c2e195ad1df7f8aa7443`. The built explorer contains the same bytes.

## Components in the worker

| Component | Version | In the worker, for example | License |
|---|---|---|---|
| Eclipse Layout Kernel (ELK), with the adapter of ELK.js | 0.12.2 | `org.eclipse.elk.*` | EPL-2.0 or GPL-3.0-or-later |
| GWT: library, emulation of the Java runtime, code of the compiler | 2.13.0 | `JavaScriptExceptionBase`, `JSONObject`, `java.util.TreeMap` | Apache-2.0 |
| Guava, as `guava-gwt` | 31.1-jre | `Optional`, `ArrayListMultimap` | Apache-2.0 |
| EMF for GWT, `emf-common` and `emf-ecore` of `com.genmymodel.emf.gwt` | 2.12.4 | `BasicEList`, `EObject`, `EcorePackageImpl` | EPL-1.0 |
| Xtext Xbase library, `org.eclipse.xtext.xbase.lib` | 2.36.0 | `ExclusiveRange`, the only class | EPL-2.0 |

Two of them contain code of others in turn:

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

What the section of ELK.js in `licenses.md` therefore contains, in addition to the license of ELK.js and the place of its source code:

- **Apache License 2.0.** Section 4 requires a copy of the license. One copy is enough for GWT, Guava, Harmony and Android, if their names stand next to it.
- **Eclipse Public License 1.0.** Section 3 requires a statement that the source code is available, and how to obtain it. The text is different from version 2.0.
- **Eclipse Public License 2.0** for Xbase. It is the text of ELK.js itself. The source code has to be named.
- **Apache Software License 1.1** with the copyright of the Apache Software Foundation. Its second condition requires both for binary forms, the third an acknowledgment. The text comes from the header of `RegEx.java`. The header of `DataValue.java` differs in one sentence, which is quoted.
- **`NOTICE` of Apache Harmony.** The headers of the files refer to a `NOTICE`, but GWT does not include it. The part that can concern the files in the worker is included; the parts about the module TEXT and about Derby are not.
- **Copyright notices** from the headers. The compiler removes all comments.

## Only used to build

These are not in the worker or in the built explorer, and need no notice there:

- of the build of ELK.js: the compiler of GWT (`gwt-dev`) with its tools, the generator of the ELK metadata (`melk`), Xtext and Xtend. The Xtend library is on the class path, but no class of it is in the worker;
- of the explorer: all development packages in `package-lock.json`.

## Uncertainties

- **The versions come from the build file**, not from the worker. Nobody has built ELK.js again to compare the result.
- **The version of Harmony is unknown.** GWT does not say which one it took over. The `NOTICE` is the [last one of the project](https://github.com/apache/harmony/blob/02970cb7227a335edd2c8457ebdde0195a735733/classlib/NOTICE).
- **Methods can be moved.** The compiler puts single functions of a class into others and removes unused ones. A class without a name in the worker could be missing in this list, but not a whole library, because all of them have registered classes.
- **Small fragments of tools.** `elk-api.js` begins with the module loader that Browserify and `umd` write into every file, and contains helper functions of Babel. The built explorer also contains the runtime of Rolldown and the preload code of Vite. All these tools are under the MIT license. Their output has no notice of its own, neither here nor in `licenses.md`.
