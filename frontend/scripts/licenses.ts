import { readdirSync, readFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import type { Plugin } from 'vite';

// Vite collects the licenses of all libraries in the built files. Two of them
// need more than Vite can find: a license that the package does not contain, the
// place of the source code, and the notices of libraries inside of a library.
// All of this was checked for exactly one version.

/** A text of the directory "licenses". */
const storedText = (name: string) => readFileSync(new URL(`licenses/${name}`, import.meta.url), 'utf8').replace(/^\n+/, '').trimEnd();

/** Its package contains no license file. The text is the one of its repository. */
const COMPILER_RUNTIME = {
  name: 'react-compiler-runtime',
  version: '1.0.0',
  origin: `The package contains no license file. This is the license of React, the repository that it comes from:
https://github.com/facebook/react/blob/v19.3.1/LICENSE`,
  text: storedText('react.txt'),
};

const quoted = (name: string) => `\`\`\`text\n${storedText(name)}\n\`\`\``;

/** Section 3.1 of the EPL-2.0 requires the statement about the source code. The two projects can have different versions. */
const ELK = {
  name: 'elkjs',
  version: '0.12.2',
  source: `LegacyScope distributes ELK.js under the Eclipse Public License 2.0, without changes to its source code. The source code is available under the Eclipse Public License 2.0, free of charge. Each of these pages offers it as an archive ("Source code") and names the version for Git:

- ELK.js 0.12.2: https://github.com/kieler/elkjs/releases/tag/0.12.2
- Eclipse Layout Kernel (ELK) 0.12.2, the Java project that contains the algorithms and from which ELK.js is generated: https://github.com/eclipse-elk/elk/releases/tag/v0.12.2`,
  // docs/third-party-notices.md explains every line.
  embedded: `### Components embedded in the worker

The file elk-worker.min-*.js was translated from Java to JavaScript. Besides ELK it contains parts of these components. LegacyScope has not changed them.

- **GWT 2.13.0**, the library and the emulation of the Java runtime. Apache License 2.0, see below. It contains code of Apache Harmony and Android under the same license. Source code: https://github.com/gwtproject/gwt/tree/2.13.0
- **Guava 31.1-jre** (guava-gwt). Apache License 2.0, see below. Source code: https://github.com/google/guava/tree/v31.1
- **EMF for GWT 2.12.4** (emf-common and emf-ecore of com.genmymodel.emf.gwt). Eclipse Public License 1.0, see below. The classes RegEx and DataValue contain code of Apache Xerces, for which the Apache Software License 1.1 applies in addition, see below. The source code is available under the Eclipse Public License 1.0, free of charge: https://repo1.maven.org/maven2/com/genmymodel/emf/gwt/emf-common/2.12.4/emf-common-2.12.4-sources.jar and https://repo1.maven.org/maven2/com/genmymodel/emf/gwt/emf-ecore/2.12.4/emf-ecore-2.12.4-sources.jar
- **Xtext Xbase library 2.36.0** (org.eclipse.xtext.xbase.lib). Eclipse Public License 2.0, whose text is the first one of this section. The source code is available under the same license, free of charge: https://github.com/eclipse-xtext/xtext/tree/v2.36.0

### Additional license texts

#### For GWT, Guava, and the code of Apache Harmony and Android

${quoted('apache-2.0.txt')}

#### For EMF for GWT

${quoted('epl-1.0.txt')}

#### For the code of Apache Xerces in EMF for GWT

${quoted('apache-1.1-xerces.txt')}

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

${quoted('harmony-notice.txt')}`,
};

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
export function noticeOf(item: Package): string {
  const { name, version, text } = item;
  const requireVersion = (checked: string) => {
    if (version !== checked) throw new Error(`${name} ${version}: its notice was checked for version ${checked} only, see "Licenses of the libraries" in the README`);
  };
  if (text === '' && name === COMPILER_RUNTIME.name) {
    requireVersion(COMPILER_RUNTIME.version);
    if (!/^MIT License\n\nCopyright \(c\) Meta Platforms, Inc\. and affiliates\.\n\nPermission [^]* OTHER DEALINGS IN THE\nSOFTWARE\.$/.test(COMPILER_RUNTIME.text)) throw new Error('scripts/licenses/react.txt is not the license of React');
    return `${COMPILER_RUNTIME.origin}\n\n${COMPILER_RUNTIME.text}`;
  }
  if (text === '') throw new Error(`${name} ${version}: the package contains no license file, see "Licenses of the libraries" in the README`);
  if (name === ELK.name) {
    requireVersion(ELK.version);
    return `${ELK.source}\n\n${text}\n\n${ELK.embedded}`;
  }
  return text;
}

/** Adds to the file of Vite what it cannot know. Everything else stays as it is. */
export function completeNotices(markdown: string, packages: Package[]): string {
  for (const item of packages) {
    const notice = noticeOf(item);
    const written = `${headingOf(item)}\n${item.text && `\n${item.text}\n`}`;
    if (notice !== item.text) markdown = markdown.replace(written, () => `${headingOf(item)}\n\n${notice}\n`);
  }
  return markdown;
}

/** Compares the file with the libraries of the built files. The result is empty if every notice is there once and complete. */
export function checkNotices(markdown: string, packages: Package[]): string[] {
  const problems: string[] = [];
  // Licenses have headings of their own, but only those of libraries end with a version.
  const sections = markdown.split(/^(?=## (?:@[\w.-]+\/)?[\w.-]+ - \d+\.\d+\.\d+\S*(?: \(.*\))?$)/m).slice(1);
  for (const item of packages) {
    const heading = headingOf(item);
    const found = sections.filter((section) => section.startsWith(`${heading}\n`));
    if (found.length !== 1) problems.push(`"${heading}": ${found.length} sections instead of one`);
    if (found.some((section) => section.trimEnd() !== `${heading}\n\n${noticeOf(item)}`)) problems.push(`"${heading}": the notice is not the expected one`);
  }
  for (const section of sections) {
    const heading = section.slice(0, section.indexOf('\n'));
    if (!packages.some((item) => headingOf(item) === heading)) problems.push(`"${heading}": the built files do not contain this library`);
  }
  return problems;
}

/** Completes and checks the file that Vite writes with build.license. A build without all notices fails. */
export function licenseNotices(fileName: string): Plugin {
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
        const file = bundle[fileName];
        if (file?.type !== 'asset') throw new Error(`Vite has not created ${fileName}`);
        // Vite looks only at modules. Fonts and the worker are files of libraries, too.
        const paths = Object.values(bundle).flatMap((item) => (item.type === 'chunk' ? item.moduleIds : item.originalFileNames));
        const directories = paths.flatMap((path) => /^[^\0]*\/node_modules\/(?:@[^/]+\/)?[^/]+(?=\/)/.exec(resolve(root, path).replaceAll('\\', '/'))?.[0] ?? []);
        const packages = [...new Set(directories)].map(readPackage);
        const markdown = completeNotices(file.source.toString(), packages);
        const problems = checkNotices(markdown, packages);
        if (problems.length > 0) throw new Error(`${fileName} is not complete:\n${problems.join('\n')}`);
        file.source = markdown;
      },
    },
  };
}
