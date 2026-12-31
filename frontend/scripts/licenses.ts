import { createHash } from 'node:crypto';
import { readdirSync, readFileSync } from 'node:fs';
import { basename, isAbsolute, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import type { Plugin, Rolldown } from 'vite';

// Vite collects the licenses of all libraries in the built files. Two of them
// need more than Vite can find: a license that the package does not contain, the
// place of the source code, and the notices of libraries inside of a library.
// All of this was checked for exactly one version. Vite also says nothing about
// the code that build tools write into the files, its own included.

/**
 * The SHA-256 of every file in "licenses". A person has compared the file with
 * its source. Change a checksum only together with the text, after another comparison.
 */
export const APPROVED = {
  'react.txt': 'da6d3703ed11cbe42bd212c725957c98da23cbff1998c05fa4b3d976d1a58e93',
  'apache-2.0.txt': 'cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30',
  'epl-1.0.txt': 'cc07bd2bd6ba843a9a2865ed891d5a3b5835a64bab6fa90945403ee53965d46f',
  'apache-1.1-xerces.txt': '255156b88d5009f16938f72d260f2a5e422f2b490fb5b8b65479aa8683e47f70',
  'mit.txt': 'f9c4c77baa3828004ee54b8a4f2db2e88ed44a6237a493965bf551fac0fcb62d',
  'harmony-notice.txt': '8a6725437c8f16af6322496d8e22169fdb8988ad43c5b300350ef867fd7d48e4',
};
type Texts = Record<keyof typeof APPROVED, string>;

const sha256 = (bytes: Uint8Array | string) => createHash('sha256').update(bytes).digest('hex');

function storedText(directory: string, name: string, approved: string): string {
  const fail = (problem: string) => new Error(`scripts/licenses/${name} ${problem}. Restore the file, or follow "Licenses of the libraries" in the README`);
  let bytes: Buffer;
  try {
    bytes = readFileSync(join(directory, name));
  } catch (error) {
    const { code } = error as NodeJS.ErrnoException;
    throw fail(code === 'ENOENT' ? 'is missing' : `cannot be read (${code})`);
  }
  if (bytes.length === 0) throw fail('is empty');
  let text: string;
  try {
    text = new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  } catch {
    throw fail('is not valid UTF-8');
  }
  if (text.trim() === '') throw fail('contains only whitespace');
  const found = sha256(bytes);
  if (found !== approved) throw fail(`is not the approved text: its SHA-256 is ${found} instead of ${approved}`);
  return text.replace(/^\n+/, '').trimEnd(); // keeps the indentation of the first line
}

/** Reads all stored texts, or throws an error if one of them is not exactly the approved one. */
export function storedTexts(directory = fileURLToPath(new URL('licenses', import.meta.url)), approved: Record<string, string> = APPROVED): Texts {
  const texts = Object.fromEntries(Object.entries(approved).map(([name, checksum]) => [name, storedText(directory, name, checksum)]));
  const unknown = readdirSync(directory).find((name) => !Object.hasOwn(approved, name));
  if (unknown !== undefined) throw new Error(`scripts/licenses/${unknown} has no approved checksum in scripts/licenses.ts`);
  return texts as Texts;
}

/** Its package contains no license file. The text is the one of its repository. */
const COMPILER_RUNTIME = {
  name: 'react-compiler-runtime',
  version: '1.0.0',
  origin: `The package contains no license file. This is the license of React, the repository that it comes from:
https://github.com/facebook/react/blob/v19.3.1/LICENSE`,
};

const quoted = (text: string) => `\`\`\`text\n${text}\n\`\`\``;

/** Section 3.1 of the EPL-2.0 requires the statement about the source code. The two projects can have different versions. */
const ELK = {
  name: 'elkjs',
  version: '0.12.2',
  source: `LegacyScope distributes ELK.js under the Eclipse Public License 2.0, without changes to its source code. The source code is available under the Eclipse Public License 2.0, free of charge. Each of these pages offers it as an archive ("Source code") and names the version for Git:

- ELK.js 0.12.2: https://github.com/kieler/elkjs/releases/tag/0.12.2
- Eclipse Layout Kernel (ELK) 0.12.2, the Java project that contains the algorithms and from which ELK.js is generated: https://github.com/eclipse-elk/elk/releases/tag/v0.12.2`,
  // The file whose components are listed below. docs/third-party-notices.md explains every line.
  worker: '217396b27499391bf3a44890a9c54946ce9e1449fec5c2e195ad1df7f8aa7443',
  embedded: (texts: Texts) => `### Components embedded in the worker

The file elk-worker.min-*.js was translated from Java to JavaScript. Besides ELK it contains parts of these components. LegacyScope has not changed them.

- **GWT 2.13.0**, the library and the emulation of the Java runtime. Apache License 2.0, see below. It contains code of Apache Harmony and Android under the same license. Source code: https://github.com/gwtproject/gwt/tree/2.13.0
- **Guava 31.1-jre** (guava-gwt). Apache License 2.0, see below. Source code: https://github.com/google/guava/tree/v31.1
- **EMF for GWT 2.12.4** (emf-common and emf-ecore of com.genmymodel.emf.gwt). Eclipse Public License 1.0, see below. The classes RegEx and DataValue contain code of Apache Xerces, for which the Apache Software License 1.1 applies in addition, see below. The source code is available under the Eclipse Public License 1.0, free of charge: https://repo1.maven.org/maven2/com/genmymodel/emf/gwt/emf-common/2.12.4/emf-common-2.12.4-sources.jar and https://repo1.maven.org/maven2/com/genmymodel/emf/gwt/emf-ecore/2.12.4/emf-ecore-2.12.4-sources.jar
- **Xtext Xbase library 2.36.0** (org.eclipse.xtext.xbase.lib). Eclipse Public License 2.0, whose text is the first one of this section. The source code is available under the same license, free of charge: https://github.com/eclipse-xtext/xtext/tree/v2.36.0

### Additional license texts

#### For GWT, Guava, and the code of Apache Harmony and Android

${quoted(texts['apache-2.0.txt'])}

#### For EMF for GWT

${quoted(texts['epl-1.0.txt'])}

#### For the code of Apache Xerces in EMF for GWT

${quoted(texts['apache-1.1-xerces.txt'])}

This is the text in RegEx. The one in DataValue differs only in the years of the last paragraph: "originally based on software copyright (c) 1999, International Business Machines, Inc."

### Attribution notices

From the source code of the components:

- GWT: Copyright 2006-2021 Google Inc.
- GWT, the package java.math and the class java.util.Random: Licensed to the Apache Software Foundation (ASF) under one or more contributor license agreements. Includes modifications by Richard Zschech as well as Google.
- GWT, the classes java.io.OutputStream and java.io.FilterOutputStream: Copyrighted to the Android Open Source Project. Licensed to the Apache Software Foundation (ASF) under one or more contributor license agreements.
- GWT, the class java.util.TreeMap: Derived from a public domain C implementation written by Julienne Walker.
- Guava: Copyright (C) 2007-2018 The Guava Authors
- EMF for GWT: Copyright (c) 2002-2012 IBM Corporation and others. All rights reserved. Copyright (c) 2009-2011 Ed Merks and others. All rights reserved. Copyright (c) 2002-2014 IBM Corporation, itemis AG, CEA, and others. All rights reserved.
- Xtext Xbase library: Copyright (c) 2012 itemis AG (http://www.itemis.eu) and others.

From the file NOTICE of Apache Harmony, the parts that can concern the code in GWT:

${quoted(texts['harmony-notice.txt'])}`,
};

/** A module of the built files, with the part of its code that is really there. */
interface Module {
  id: string;
  code: string;
}

/**
 * Code that build tools write into the files that they create. It is a module of
 * its own, which only its exact identifier proves, or it is a part of a library
 * and recognized by a text. docs/third-party-notices.md explains every line.
 */
const TOOLS: ({ module: string; notices: string[] } | { text: RegExp; notices: string[] })[] = [
  { text: /MODULE_NOT_FOUND/, notices: ['**browser-pack**, a part of Browserify: a loader for the modules inside of a library. Its license names no copyright holder. The package names James Halliday as the author. https://github.com/browserify/browser-pack'] },
  { text: /module\.exports ?= ?f\(\)/, notices: ['**umd**: a wrapper around a library. Copyright (c) 2013 Forbes Lindesay. https://github.com/ForbesLindesay/umd'] },
  { text: /@babel\/helpers/, notices: ['**Babel**: helper functions inside of libraries. Copyright (c) 2014-present Sebastian McKenzie and other contributors. https://github.com/babel/babel'] },
  {
    module: '\0rolldown/runtime.js',
    notices: [
      '**Rolldown**: the functions that connect the modules. Copyright (c) 2024-present VoidZero Inc. & Contributors. https://github.com/rolldown/rolldown',
      '**esbuild**: the origin of these functions of Rolldown. Copyright (c) 2020 Evan Wallace. https://github.com/evanw/esbuild',
    ],
  },
  {
    module: '\0vite/modulepreload-polyfill.js',
    notices: [
      '**Vite**: the code that loads modules in advance. Copyright (c) 2019-present, VoidZero Inc. and Vite contributors. https://github.com/vitejs/vite',
      '**es-module-shims**: the origin of this code of Vite. Copyright (C) 2018-2021 Guy Bedford. https://github.com/guybedford/es-module-shims',
    ],
  },
];
const RUNTIME = '## Runtime code included by build tools';

/** Tools mark the modules that they add with "\0". All others are files, with their complete paths. */
const isVirtual = (id: string) => id.includes('\0') || !isAbsolute(id);

/** The section about the code of build tools, or an empty text if there is none. */
function runtimeNotice(modules: Module[], texts: Texts): string {
  const [added, files] = [modules.filter(({ id }) => isVirtual(id)), modules.filter(({ id }) => !isVirtual(id))];
  // The content proves nothing: code that nobody has looked at can contain any text.
  const unknown = added.filter(({ id }) => !TOOLS.some((tool) => 'module' in tool && tool.module === id));
  if (unknown.length > 0) {
    const names = [...new Set(unknown.map(({ id }) => id.replaceAll('\0', '\\0')))].sort();
    throw new Error(`${names.join(', ')}: a tool has added this code, and nobody has checked its license, see "Licenses of the libraries" in the README`);
  }
  const isUsed = (tool: (typeof TOOLS)[number]) => ('module' in tool ? added.some(({ id }) => id === tool.module) : files.some(({ code }) => tool.text.test(code)));
  const notices = TOOLS.filter(isUsed).flatMap((tool) => tool.notices);
  if (notices.length === 0) return '';
  return `${RUNTIME}

Tools that built this application, or one of its libraries, have written small parts of their own code into the files. The MIT License below applies to each of them, together with its copyright notice.

${notices.map((notice) => `- ${notice}`).join('\n')}

### MIT License

${texts['mit.txt']}`;
}

/** Compares the section with the expected one. The result is empty if it is there once and complete. */
export function checkRuntimeNotice(markdown: string, expected: string): string[] {
  const sections = markdown.split(/^(?=## )/m).filter((section) => section.startsWith(`${RUNTIME}\n`));
  if (sections.length !== (expected ? 1 : 0)) return [`"${RUNTIME}": ${sections.length} sections instead of ${expected ? 'one' : 'none'}`];
  return sections.some((section) => section.trimEnd() !== expected) ? [`"${RUNTIME}": the notice is not the expected one`] : [];
}

/** An installed library. The text is the one of its license file, or empty. */
export interface Package {
  name: string;
  version: string;
  license: string;
  text: string;
}

export function readPackage(directory: string): Package {
  const { name, version, license = '' } = JSON.parse(readFileSync(join(directory, 'package.json'), 'utf8')) as Partial<Package>;
  if (!name || !version) throw new Error(`${directory} has no name or no version`);
  const file = readdirSync(directory).find((entry) => /^(licen[sc]e|copying)/i.test(entry));
  return { name, version, license, text: file ? readFileSync(join(directory, file), 'utf8').trim() : '' };
}

const headingOf = ({ name, version, license }: Package) => `## ${name} - ${version}${license && ` (${license})`}`;

/** The complete notice of a library, or an error if a person has to look at it first. */
export function noticeOf(item: Package, texts: Texts): string {
  const { name, version, text } = item;
  const requireVersion = (checked: string) => {
    if (version !== checked) throw new Error(`${name} ${version}: its notice was checked for version ${checked} only, see "Licenses of the libraries" in the README`);
  };
  if (text === '' && name === COMPILER_RUNTIME.name) {
    requireVersion(COMPILER_RUNTIME.version);
    return `${COMPILER_RUNTIME.origin}\n\n${texts['react.txt']}`;
  }
  if (text === '') throw new Error(`${name} ${version}: the package contains no license file, see "Licenses of the libraries" in the README`);
  if (name === ELK.name) {
    requireVersion(ELK.version);
    return `${ELK.source}\n\n${text}\n\n${ELK.embedded(texts)}`;
  }
  return text;
}

/** Adds to the file of Vite what it cannot know. Everything else stays as it is. */
export function completeNotices(markdown: string, packages: Package[], texts: Texts): string {
  for (const item of packages) {
    const notice = noticeOf(item, texts);
    const written = `${headingOf(item)}\n${item.text && `\n${item.text}\n`}`;
    if (notice !== item.text) markdown = markdown.replace(written, () => `${headingOf(item)}\n\n${notice}\n`);
  }
  return markdown;
}

/** Compares the file with the libraries of the built files. The result is empty if every notice is there once and complete. */
export function checkNotices(markdown: string, packages: Package[], texts: Texts): string[] {
  const problems: string[] = [];
  // Licenses have headings of their own, but only those of libraries end with a version.
  const sections = markdown.split(/^(?=## (?:@[\w.-]+\/)?[\w.-]+ - \d+\.\d+\.\d+\S*(?: \(.*\))?$)/m).slice(1);
  for (const item of packages) {
    const heading = headingOf(item);
    const found = sections.filter((section) => section.startsWith(`${heading}\n`));
    if (found.length !== 1) problems.push(`"${heading}": ${found.length} sections instead of one`);
    if (found.some((section) => section.trimEnd() !== `${heading}\n\n${noticeOf(item, texts)}`)) problems.push(`"${heading}": the notice is not the expected one`);
  }
  for (const section of sections) {
    const heading = section.slice(0, section.indexOf('\n'));
    if (!packages.some((item) => headingOf(item) === heading)) problems.push(`"${heading}": the built files do not contain this library`);
  }
  return problems;
}

/**
 * Checks the file that the import of "elkjs/lib/elk-worker.min.js" leads to.
 * It is found by its origin, and never by its name or its content: Vite writes
 * equal files only once, under the name of any of them.
 */
function workerProblem(bundle: Rolldown.OutputBundle, root: string): string | null {
  const files = Object.values(bundle);
  const [worker, ...others] = files.filter((item) => item.type === 'asset' && item.originalFileNames.some((path) => /\/node_modules\/elkjs\/lib\/elk-worker\.min\.js$/.test(resolve(root, path).replaceAll('\\', '/'))));
  if (worker?.type !== 'asset') return 'no built file comes from elk-worker.min.js';
  if (others.length > 0) return `${others.length + 1} files come from elk-worker.min.js, so it is not clear which one the page starts`;
  if (!files.some((item) => item.type === 'chunk' && item.code.includes(basename(worker.fileName)))) return `the code does not use ${worker.fileName}, which comes from elk-worker.min.js`;
  const found = sha256(worker.source);
  return found === ELK.worker ? null : `${worker.fileName} is not the approved worker: its SHA-256 is ${found} instead of ${ELK.worker}`;
}

/** Says where to get the source code of the explorer. Only stable versions have a tag, and the sources of a development build may never have been published. */
export function sourceNotice(version: string): string {
  const repository = 'https://github.com/gagharutyunyan1993/LegacyScope';
  return version.endsWith('-dev')
    ? `This is a development build (${version}) and not a release. To obtain the corresponding source code, contact the person or organization that provided this build. The project repository is ${repository}`
    : `Source code of this version: ${repository}/tree/v${version}`;
}

/** Completes and checks the file that Vite writes with build.license. A build without all notices fails. */
export function licenseNotices(fileName: string, textDirectory?: string): Plugin {
  let root = '';
  return {
    name: 'license-notices',
    apply: 'build',
    configResolved: (config) => {
      root = config.root;
    },
    generateBundle: {
      order: 'post', // after Vite
      handler(_, bundle) {
        const texts = storedTexts(textDirectory); // checks all of them, also those that this build does not need
        const file = bundle[fileName];
        if (file?.type !== 'asset') throw new Error(`Vite has not created ${fileName}`);
        // Vite looks only at modules. Fonts and the worker are files of libraries, too.
        const paths = Object.values(bundle).flatMap((item) => (item.type === 'chunk' ? item.moduleIds : item.originalFileNames));
        const directories = paths.flatMap((path) => /^[^\0]*\/node_modules\/(?:@[^/]+\/)?[^/]+(?=\/)/.exec(resolve(root, path).replaceAll('\\', '/'))?.[0] ?? []);
        const packages = [...new Set(directories)].map(readPackage);
        const modules = Object.values(bundle).flatMap((item) => (item.type === 'chunk' ? Object.entries(item.modules) : [])).flatMap(([id, { code }]) => (code ? [{ id, code }] : []));
        const runtime = runtimeNotice(modules, texts);
        // Before the first library, because the last one can have headings of its own.
        const markdown = completeNotices(file.source.toString(), packages, texts).replace(/^(?=## )|$(?![^])/m, () => runtime && `${runtime}\n\n`);
        const problems = [...checkRuntimeNotice(markdown, runtime), ...checkNotices(markdown, packages, texts)];
        if (problems.length > 0) throw new Error(`${fileName} is not complete:\n${problems.join('\n')}`);
        const problem = packages.some(({ name }) => name === ELK.name) && workerProblem(bundle, root);
        if (problem) throw new Error(`elkjs: ${problem}; the components inside of elk-worker.min.js were listed for another file, see "Updating ELK.js" in the README`);
        // Keep the application notice separate from the third-party sections.
        if (!markdown.startsWith('# Licenses\n')) throw new Error(`${fileName} has no heading for the project notice`);
        const version = /\bApplication = "([^"]+)"/.exec(readFileSync(new URL('../../backend/internal/version/version.go', import.meta.url), 'utf8'))?.[1];
        if (!version) throw new Error('version.go contains no version');
        const notice = `LegacyScope Explorer © 2026 Gagik Harutyunyan. Licensed under the [Mozilla Public License 2.0](https://www.mozilla.org/MPL/2.0/).\n\n${sourceNotice(version)}`;
        file.source = markdown.replace('# Licenses\n', () => `# Licenses\n\n${notice}\n`);
      },
    },
  };
}
