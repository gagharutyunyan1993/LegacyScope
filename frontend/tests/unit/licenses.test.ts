import { createHash } from 'node:crypto';
import { cpSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { homedir, tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { build, type Plugin } from 'vite';
import { afterAll, beforeAll, beforeEach, describe, expect, test } from 'vitest';
import { APPROVED, checkNotices, checkRuntimeNotice, licenseNotices, readPackage, sourceNotice, storedTexts, type Package } from '../../scripts/licenses';
import { run, TEST_LIMIT } from './processes';

const frontend = fileURLToPath(new URL('../..', import.meta.url));
const LICENSES = join(frontend, 'scripts/licenses');

// The libraries in the built explorer, looked at by a person. If this list
// changes, follow "Licenses of the libraries" in the README.
const LIBRARIES: [name: string, version: string, license: string][] = [
  ['@fontsource-variable/inter', '6.0.1', 'OFL-1.1'],
  ['@fontsource-variable/jetbrains-mono', '6.0.1', 'OFL-1.1'],
  ['@xyflow/react', '13.1.0', 'MIT'],
  ['@xyflow/system', '1.0.2', 'MIT'],
  ['classcat', '5.0.5', 'MIT'],
  ['d3-color', '3.1.1', 'ISC'],
  ['d3-dispatch', '3.0.2', 'ISC'],
  ['d3-drag', '3.0.1', 'ISC'],
  ['d3-ease', '3.0.2', 'BSD-3-Clause'],
  ['d3-interpolate', '3.0.2', 'ISC'],
  ['d3-selection', '3.0.1', 'ISC'],
  ['d3-timer', '3.0.2', 'ISC'],
  ['d3-transition', '3.0.2', 'ISC'],
  ['d3-zoom', '3.0.1', 'ISC'],
  ['elkjs', '0.12.2', 'EPL-2.0 OR GPL-3.0-or-later'],
  ['lucide-react', '1.96.0', 'ISC'],
  ['react-compiler-runtime', '1.0.0', 'MIT'],
  ['react-dom', '19.3.1', 'MIT'],
  ['react', '19.3.1', 'MIT'],
  ['scheduler', '0.28.0', 'MIT'],
  ['zod', '4.6.7', 'MIT'],
  ['zustand', '5.1.1', 'MIT'],
];

/** Sentences that every text with this license contains. */
const WORDING: Record<string, string[]> = {
  MIT: ['Permission is hereby granted, free of charge', 'shall be included in all copies or substantial portions of the Software', 'WITHOUT WARRANTY OF ANY KIND', 'OR OTHER DEALINGS IN THE SOFTWARE'],
  ISC: ['Permission to use, copy, modify, and/or distribute this software', 'THE SOFTWARE IS PROVIDED "AS IS"', 'PERFORMANCE OF THIS SOFTWARE'],
  'BSD-3-Clause': ['Redistributions in binary form must reproduce the above copyright notice', 'EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE'],
  'OFL-1.1': ['SIL OPEN FONT LICENSE Version 1.1', 'PERMISSION & CONDITIONS', 'OTHER DEALINGS IN THE FONT SOFTWARE'],
  'EPL-2.0 OR GPL-3.0-or-later': ['# Eclipse Public License - v 2.0', '## 3. REQUIREMENTS', '## 7. GENERAL', '## Exhibit A'],
};

// What the worker of ELK.js contains besides ELK, see docs/third-party-notices.md.
// The versions are those of the build file of ELK.js.
const EMBEDDED: { name: string; version: string; packages: RegExp; license: string; source: string; copyright: string }[] = [
  { name: 'GWT', version: '2.13.0', packages: /^(com\.google\.gwt|java|javaemul)\./, license: 'Apache License 2.0', source: 'https://github.com/gwtproject/gwt/tree/2.13.0', copyright: 'Copyright 2006-2021 Google Inc.' },
  { name: 'Guava', version: '31.1-jre', packages: /^com\.google\.common\./, license: 'Apache License 2.0', source: 'https://github.com/google/guava/tree/v31.1', copyright: 'Copyright (C) 2007-2018 The Guava Authors' },
  { name: 'EMF for GWT', version: '2.12.4', packages: /^org\.eclipse\.emf\./, license: 'Eclipse Public License 1.0', source: 'https://repo1.maven.org/maven2/com/genmymodel/emf/gwt/emf-ecore/2.12.4/emf-ecore-2.12.4-sources.jar', copyright: 'Copyright (c) 2002-2012 IBM Corporation and others' },
  { name: 'Xtext Xbase library', version: '2.36.0', packages: /^org\.eclipse\.xtext\.xbase\.lib$/, license: 'Eclipse Public License 2.0', source: 'https://github.com/eclipse-xtext/xtext/tree/v2.36.0', copyright: 'Copyright (c) 2012 itemis AG' },
];

/** The complete texts, by a sentence from the beginning, the middle and the end of each. */
const EMBEDDED_TEXTS: Record<string, string[]> = {
  'Apache License 2.0': ['Apache License Version 2.0, January 2004', 'You must give any other recipients of the Work or Derivative Works a copy of this License', 'END OF TERMS AND CONDITIONS'],
  'Eclipse Public License 1.0': ['Eclipse Public License - v 1.0', 'informs licensees how to obtain it in a reasonable manner', 'Each party waives its rights to a jury trial in any resulting litigation.'],
  'Apache Software License 1.1': ['The Apache Software License, Version 1.1 Copyright (c) 1999-2004 The Apache Software Foundation. All rights reserved.', 'Redistributions in binary form must reproduce the above copyright notice', 'EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.'],
  'NOTICE of Apache Harmony': ['Apache Harmony Copyright 2006, 2010 The Apache Software Foundation.', 'This product includes software developed at The Apache Software Foundation (http://www.apache.org/).', '(C) Copyright 2006 Intel Corporation'],
};

// The code of build tools in the built files, see docs/third-party-notices.md.
const TOOLS: { name: string; source: string; copyright: string }[] = [
  { name: 'browser-pack', source: 'https://github.com/browserify/browser-pack', copyright: 'Its license names no copyright holder. The package names James Halliday as the author.' },
  { name: 'umd', source: 'https://github.com/ForbesLindesay/umd', copyright: 'Copyright (c) 2013 Forbes Lindesay' },
  { name: 'Babel', source: 'https://github.com/babel/babel', copyright: 'Copyright (c) 2014-present Sebastian McKenzie and other contributors' },
  { name: 'Rolldown', source: 'https://github.com/rolldown/rolldown', copyright: 'Copyright (c) 2024-present VoidZero Inc. & Contributors' },
  { name: 'esbuild', source: 'https://github.com/evanw/esbuild', copyright: 'Copyright (c) 2020 Evan Wallace' },
  { name: 'Vite', source: 'https://github.com/vitejs/vite', copyright: 'Copyright (c) 2019-present, VoidZero Inc. and Vite contributors' },
  { name: 'es-module-shims', source: 'https://github.com/guybedford/es-module-shims', copyright: 'Copyright (C) 2018-2021 Guy Bedford' },
];
const RUNTIME = '## Runtime code included by build tools';

// "npm run build" does the same after the check of the types. Another
// directory, so the test neither needs nor changes dist.
const output = mkdtempSync(join(tmpdir(), 'explorer-'));
let bytes: Buffer;
let sections: Map<string, string>;
beforeAll(async () => {
  const { NODE_ENV: _, ...env } = process.env; // Vitest sets it, and Vite would build for tests
  const { status, stderr } = await run(process.execPath, [join(frontend, 'node_modules/vite/bin/vite.js'), 'build', '--outDir', output, '--emptyOutDir'], { cwd: frontend, env });
  expect(status, stderr).toBe(0);
  bytes = readFileSync(join(output, 'licenses.md'));
  const headings = LIBRARIES.map(([name, version, license]) => `\n## ${name} - ${version} (${license})\n`);
  const text = bytes.toString();
  const starts = headings.map((heading) => text.indexOf(heading));
  sections = new Map(LIBRARIES.map(([name], index) => [name, starts[index]! < 0 ? '' : text.slice(starts[index]! + headings[index]!.length, starts[index + 1])]));
}, TEST_LIMIT);
afterAll(() => rmSync(output, { recursive: true, force: true }));

const section = (name: string) => sections.get(name)!;
const inOneLine = (text: string) => text.replace(/\s+/g, ' ');
const installed = (name: string): Package => readPackage(join(frontend, 'node_modules', name));

describe('licenses.md of the built explorer', () => {
  test('identifies the explorer license and where to get the source', () => {
    expect(bytes.toString()).toContain('[Mozilla Public License 2.0](https://www.mozilla.org/MPL/2.0/)');
    const version = /\bApplication = "([^"]+)"/.exec(readFileSync(join(frontend, '../backend/internal/version/version.go'), 'utf8'))![1]!;
    expect(bytes.toString()).toContain(`\n${sourceNotice(version)}\n`);
  });

  // The sources of a development build may never have been published.
  test.each(['0.2.0-dev', '0.3.0-dev'])('sends the users of the development build %s to its provider', (version) => {
    expect(sourceNotice(version)).toBe(`This is a development build (${version}) and not a release. To obtain the corresponding source code, contact the person or organization that provided this build. The project repository is https://github.com/gagharutyunyan1993/LegacyScope`);
  });

  test.each(['0.2.0', '1.0.0'])('names the tag of the stable version %s', (version) => {
    expect(sourceNotice(version)).toBe(`Source code of this version: https://github.com/gagharutyunyan1993/LegacyScope/tree/v${version}`);
  });

  test('has one section for each of the 22 libraries, and no other one', () => {
    expect(LIBRARIES).toHaveLength(22);
    const headings = [...bytes.toString().matchAll(/^## (\S+ - \d\S*) \((.*)\)$/gm)].map((match) => `${match[1]} ${match[2]}`);
    expect(headings).toEqual(LIBRARIES.map(([name, version, license]) => `${name} - ${version} ${license}`));
  });

  test.each(LIBRARIES)('%s %s has the complete license %s', (name, version, license) => {
    expect(installed(name)).toMatchObject({ name, version, license });
    expect(section(name)).toMatch(/copyright|Eclipse Public License/i);
    for (const words of WORDING[license]!) expect(inOneLine(section(name))).toContain(words);
    const original = installed(name).text;
    if (name !== 'react-compiler-runtime') expect(original).not.toBe('');
    expect(section(name)).toContain(original);
  });

  test('React Compiler Runtime has the license of React, which it comes from', () => {
    expect(installed('react-compiler-runtime').text).toBe('');
    expect(section('react-compiler-runtime')).toContain('Copyright (c) Meta Platforms, Inc. and affiliates.');
    expect(section('react-compiler-runtime')).toContain(installed('react').text);
    expect(section('react-compiler-runtime')).toContain('https://github.com/facebook/react/blob/v19.3.1/LICENSE');
  });

  test('ELK.js says where its source code is', () => {
    expect(section('elkjs')).toContain('available under the Eclipse Public License 2.0');
    expect(section('elkjs')).toContain('https://github.com/kieler/elkjs/releases/tag/0.12.2');
    expect(section('elkjs')).toContain('https://github.com/eclipse-elk/elk/releases/tag/v0.12.2');
  });

  test('lists everything that is inside of the worker, with version, license, source code and copyright', () => {
    const text = section('elkjs');
    const list = text.slice(text.indexOf('\n### Components embedded in the worker\n'), text.indexOf('\n### Additional license texts\n'));
    const lines = list.split('\n').filter((line) => line.startsWith('- '));
    expect(lines).toHaveLength(EMBEDDED.length);
    EMBEDDED.forEach(({ name, version, license, source, copyright }, index) => {
      expect(lines[index]).toMatch(new RegExp(`^- \\*\\*${name} ${version.replaceAll('.', '\\.')}\\*\\*`));
      expect(lines[index]).toContain(license);
      expect(lines[index]).toContain(source);
      expect(text.split(copyright), copyright).toHaveLength(2);
    });
  });

  test('has the notices of the authors, and none of them twice', () => {
    const text = section('elkjs');
    const notices = text.slice(text.indexOf('\n### Attribution notices\n'));
    for (const author of ['Google Inc.', 'Richard Zschech', 'Android Open Source Project', 'Julienne Walker', 'The Guava Authors', 'IBM Corporation and others', 'Ed Merks and others', 'CEA, and others', 'itemis AG (http://www.itemis.eu)', 'Intel Corporation']) expect(notices).toContain(author);
    expect(text).toContain('originally based on software copyright (c) 1999, International Business Machines, Inc.');
    const lines = notices.split('\n').filter((line) => line.startsWith('- '));
    expect(new Set(lines).size).toBe(lines.length);
  });

  test('has every additional license text once and complete', () => {
    const text = inOneLine(section('elkjs'));
    for (const sentences of Object.values(EMBEDDED_TEXTS)) for (const sentence of sentences) expect(text.split(sentence), sentence).toHaveLength(2);
  });

  test('the worker contains no library that is not in the list', () => {
    const lib = join(frontend, 'node_modules/elkjs/lib');
    const [code, minified] = ['elk-worker.js', 'elk-worker.min.js'].map((name) => readFileSync(join(lib, name), 'utf8')) as [string, string];
    // GWT registers classes with createForClass(package, name, ...). The package is a text or a constant.
    const constants = new Map([...code.matchAll(/(?<![\w$])([\w$]+) = '([^'\n]*)'/g)].map((match) => [match[1], match[2]!]));
    const registered = [...code.matchAll(/createFor(?:Class|Interface|Enum)\((?:'([^']*)'|([\w$]+)),/g)].map((match) => match[1] ?? constants.get(match[2]!)).filter((name) => name !== undefined);
    const packages = [...new Set(registered)].filter((name) => !name.startsWith('org.eclipse.elk.'));
    expect(registered.length).toBeGreaterThan(1900);
    expect(packages.filter((name) => !EMBEDDED.some((item) => item.packages.test(`${name}.`) || item.packages.test(name)))).toEqual([]);
    for (const { name, packages: own } of EMBEDDED) expect(packages.some((item) => own.test(item) && minified.includes(`'${item}'`)), name).toBe(true);
  });

  describe('has a section for the code of build tools', () => {
    const runtime = () => {
      const parts = bytes.toString().split(`\n${RUNTIME}\n`);
      expect(parts).toHaveLength(2);
      return parts[1]!.slice(0, parts[1]!.indexOf('\n## '));
    };

    test('with every tool, its source code and its copyright notice', () => {
      const lines = runtime().split('\n').filter((line) => line.startsWith('- '));
      expect(lines.map((line) => /^- \*\*(.+?)\*\*/.exec(line)?.[1])).toEqual(TOOLS.map(({ name }) => name));
      TOOLS.forEach(({ source, copyright }, index) => {
        expect(lines[index]).toContain(source);
        expect(lines[index]).toContain(copyright);
      });
      expect(runtime()).not.toMatch(/\d+\.\d+\.\d+/); // no version is certain
    });

    test('with the license once and complete', () => {
      for (const words of WORDING.MIT!) expect(inOneLine(runtime()).split(words)).toHaveLength(2);
      for (const name of ['vite', 'rolldown']) expect(installed(name).text).toContain(storedTexts()['mit.txt']);
      expect(runtime()).toContain(storedTexts()['mit.txt']);
    });

    test('with the notices that the installed tools have', () => {
      for (const [name, tool] of [['vite', 'Vite'], ['rolldown', 'Rolldown']] as const) {
        expect(/^Copyright .*$/m.exec(installed(name).text)![0]).toBe(TOOLS.find((item) => item.name === tool)!.copyright);
      }
    });
  });

  test('belongs to the worker that the built page starts', () => {
    const assets = join(output, 'assets');
    const code = readdirSync(assets).filter((name) => /^index-.*\.js$/.test(name)).map((name) => readFileSync(join(assets, name), 'utf8')).join('');
    const address = /([\w$]+)=new URL\(`([^`]+)`,import\.meta\.url\)\.href(?=[^]*new Worker\(\1\))/.exec(code);
    expect(createHash('sha256').update(readFileSync(join(assets, address![2]!))).digest('hex')).toBe('217396b27499391bf3a44890a9c54946ce9e1449fec5c2e195ad1df7f8aa7443');
  });

  test('is UTF-8 text without paths of this computer', () => {
    const text = new TextDecoder('utf-8', { fatal: true }).decode(bytes);
    expect(text).not.toMatch(/\uFFFD|\r|node_modules/);
    for (const path of [frontend, homedir()]) {
      expect(text).not.toContain(path);
      expect(text).not.toContain(path.replaceAll('\\', '/'));
    }
  });

  test('is accepted by the check of the build', () => {
    expect(checkNotices(bytes.toString(), LIBRARIES.map(([name]) => installed(name)), storedTexts())).toEqual([]);
  });
});

describe('a damaged licenses.md is rejected', () => {
  const replaced = (old: string | RegExp, text: string) => (file: string) => file.replace(old, () => text);
  const without = (name: string) => (file: string) => file.replace(section(name).trim(), () => '');
  const mit = () => installed('react').text;

  test.each<[problem: string, library: string, change: (file: string) => string]>([
    ['no MIT text', 'react-compiler-runtime', (file) => file.replace(section('react-compiler-runtime'), (text) => text.replace(mit(), () => ''))],
    ['no copyright notice', 'react-compiler-runtime', (file) => file.replace(section('react-compiler-runtime'), (text) => text.replace(/Copyright .*\n/, ''))],
    ['another license', 'react-compiler-runtime', (file) => file.replace(section('react-compiler-runtime'), (text) => text.replace(mit(), () => installed('d3-color').text))],
    ['no link to the sources of ELK.js', 'elkjs', replaced('https://github.com/kieler/elkjs/releases/tag/0.12.2', '')],
    ['no link to the sources of ELK', 'elkjs', replaced('https://github.com/eclipse-elk/elk/releases/tag/v0.12.2', '')],
    ['sources of another version', 'elkjs', replaced('elkjs/releases/tag/0.12.2', 'elkjs/releases/tag/0.12.1')],
    ['no EPL text', 'elkjs', (file) => file.replace(installed('elkjs').text, () => '')],
    ['no component GWT', 'elkjs', replaced(/^- \*\*GWT.*\n/m, '')],
    ['no component Guava', 'elkjs', replaced(/^- \*\*Guava.*\n/m, '')],
    ['no component EMF', 'elkjs', replaced(/^- \*\*EMF.*\n/m, '')],
    ['no component Xbase', 'elkjs', replaced(/^- \*\*Xtext.*\n/m, '')],
    ['another version of GWT', 'elkjs', replaced('**GWT 2.13.0**', '**GWT 2.12.0**')],
    ['another version of Guava', 'elkjs', replaced('**Guava 31.1-jre**', '**Guava 33.3.0-jre**')],
    ['no Apache License 2.0', 'elkjs', (file) => file.replace(storedTexts()['apache-2.0.txt'], () => '')],
    ['no Eclipse Public License 1.0', 'elkjs', (file) => file.replace(storedTexts()['epl-1.0.txt'], () => '')],
    ['no license of Apache Xerces', 'elkjs', (file) => file.replace(storedTexts()['apache-1.1-xerces.txt'], () => '')],
    ['no NOTICE of Apache Harmony', 'elkjs', (file) => file.replace(storedTexts()['harmony-notice.txt'], () => '')],
    ['no copyright notice of Guava', 'elkjs', replaced(/^- Guava: Copyright.*\n/m, '')],
    ['no link to the sources of EMF', 'elkjs', replaced(/ https:\S+emf-ecore-2\.12\.4-sources\.jar/, '')],
    ['no link to the sources of Xbase', 'elkjs', replaced(' https://github.com/eclipse-xtext/xtext/tree/v2.36.0', '')],
    ['a repeated copyright notice', 'elkjs', (file) => file.replace(/^- Guava: Copyright.*\n/m, (line) => line + line)],
    ['a repeated NOTICE', 'elkjs', (file) => file.replace(storedTexts()['harmony-notice.txt'], (text) => `${text}\n${text}`)],
    ['no license of a font', '@fontsource-variable/inter', without('@fontsource-variable/inter')],
    ['no license of the other font', '@fontsource-variable/jetbrains-mono', without('@fontsource-variable/jetbrains-mono')],
    ['a repeated section', 'react-compiler-runtime', (file) => `${file}\n## react-compiler-runtime - 1.0.0 (MIT)\n${section('react-compiler-runtime')}`],
    ['a missing section', 'zustand', (file) => file.slice(0, file.indexOf('\n## zustand'))],
    ['an additional section', 'left-pad', (file) => `${file}\n## left-pad - 1.3.0 (MIT)\n\n${mit()}\n`],
    ['another version in a heading', 'zod', replaced('## zod - 4.6.7', '## zod - 4.6.6')],
  ])('%s: %s', (_, library, change) => {
    const file = bytes.toString();
    const damaged = change(file);
    expect(damaged).not.toBe(file);
    const problems = checkNotices(damaged, LIBRARIES.map(([name]) => installed(name)), storedTexts());
    expect(problems.length).toBeGreaterThan(0);
    for (const problem of problems) expect(problem).toContain(`"## ${library} - `);
  });
});

// A small project with invented packages and the real Vite.
describe('the build', () => {
  const directories: string[] = [];
  afterAll(() => directories.forEach((directory) => rmSync(directory, { recursive: true, force: true })));

  interface Library { name: string; version?: string; text?: string; code?: string; worker?: string | Buffer }
  /** What a project has besides its libraries: more code, more files, and plugins. */
  interface Extra { main?: string; files?: Record<string, string | Buffer>; plugins?: Plugin[] }
  const buildWith = async (libraries: Library[], license: { fileName: string } | false = { fileName: 'licenses.md' }, texts?: string, { main = '', files = {}, plugins = [] }: Extra = {}) => {
    const root = mkdtempSync(join(tmpdir(), 'licenses-'));
    directories.push(root);
    const write = (path: string, text: string | Buffer) => {
      mkdirSync(dirname(join(root, path)), { recursive: true });
      writeFileSync(join(root, path), text);
    };
    for (const { name, version = '1.0.0', text, code = `console.log('${name}');`, worker } of libraries) {
      write(`node_modules/${name}/package.json`, JSON.stringify({ name, version, license: 'MIT', type: 'module', main: 'index.js' }));
      write(`node_modules/${name}/index.js`, code);
      write(`node_modules/${name}/style.woff2`, name);
      if (text !== undefined) write(`node_modules/${name}/LICENSE`, text);
      if (worker !== undefined) write(`node_modules/${name}/lib/elk-worker.min.js`, worker);
    }
    for (const [path, content] of Object.entries(files)) write(path, content);
    write('main.js', `${libraries.map(({ name }) => `import '${name}';`).join('\n')}\n${main}`);
    write('index.html', '<script type="module" src="./main.js"></script>');
    await build({ root, configFile: false, logLevel: 'silent', plugins: [...plugins, licenseNotices('licenses.md', texts)], build: { license, assetsInlineLimit: 0 } });
    return readFileSync(join(root, 'dist/licenses.md'), 'utf8');
  };
  const other = { name: 'other', text: 'License of other' };
  const elk = { name: 'elkjs', version: '0.12.2', text: 'License of ELK.js', code: `console.log(new URL('./lib/elk-worker.min.js', import.meta.url).href);` };
  const worker = () => readFileSync(join(frontend, 'node_modules/elkjs/lib/elk-worker.min.js'));

  // The first build also loads most parts of Vite. That is no part of a test, and
  // it takes as long as the start of a program.
  beforeAll(() => buildWith([other]), TEST_LIMIT);

  test('keeps the texts of all other libraries', async () => {
    expect(await buildWith([other, { name: '@scope/first', text: 'License of first' }])).toMatch(/\n## @scope\/first - 1\.0\.0 \(MIT\)\n\nLicense of first\n\n## other - 1\.0\.0 \(MIT\)\n\nLicense of other\n$/);
  });

  test.each<[problem: string, libraries: Library[], message: RegExp]>([
    ['a new library without a license', [other, { name: 'new' }], /new 1\.0\.0: the package contains no license file/],
    ['a new library with an empty license', [other, { name: 'new', text: ' \n' }], /new 1\.0\.0: the package contains no license file/],
    ['another version of the package whose license is stored here', [{ name: 'react-compiler-runtime', version: '1.0.1' }], /react-compiler-runtime 1\.0\.1: its notice was checked for version 1\.0\.0 only/],
    ['another version of ELK.js', [{ name: 'elkjs', version: '0.12.3', text: 'EPL' }], /elkjs 0\.12\.3: its notice was checked for version 0\.12\.2 only/],
    ['ELK.js without its license', [{ name: 'elkjs', version: '0.12.2' }], /elkjs 0\.12\.2: the package contains no license file/],
    ['a library that is only used as a file, which Vite does not notice', [{ ...other, code: `console.log(new URL('../font/style.woff2', import.meta.url).href);` }, { name: 'font', text: 'License of font', code: '' }], /"## font - 1\.0\.0 \(MIT\)": 0 sections instead of one/],
  ])('fails for %s', async (_, libraries, message) => {
    await expect(buildWith(libraries)).rejects.toThrow(message);
  });

  test('accepts the worker of ELK.js whose components are listed', async () => {
    const file = await buildWith([{ ...elk, worker: worker() }]);
    expect(file).toContain('\n### Components embedded in the worker\n');
  });

  test.each<[problem: string, library: Library]>([
    ['another worker, for example after an update of ELK.js', { ...elk, worker: 'console.log(1);' }],
    ['a worker with one more byte', { ...elk, worker: Buffer.concat([worker(), Buffer.from('\n')]) }],
    ['ELK.js without this worker', { ...elk, code: `console.log('all in one file');` }],
  ])('fails for %s', async (_, library) => {
    await expect(buildWith([library])).rejects.toThrow(/the components inside of elk-worker\.min\.js were listed for another file/);
  });

  // The import of src/graph/elk.ts. Only the file behind it counts, whatever else is there.
  describe('the worker that the page starts', () => {
    const IMPORT = `import workerUrl from 'elkjs/lib/elk-worker.min.js?url';\nconsole.log(new Worker(workerUrl));\n`;
    const changed = () => {
      const bytes = worker();
      bytes[1000]! ^= 1;
      return bytes;
    };
    const library = (content?: Buffer | string): Library => ({ ...elk, code: '', ...(content !== undefined && { worker: content }) });
    const emit = (file: { name?: string; fileName?: string }, source: Buffer | string): Plugin => ({
      name: 'emit',
      buildStart() {
        this.emitFile({ type: 'asset', ...file, source });
      },
    });
    /** Another version of ELK.js inside of a library. */
    const second = (content: Buffer) => ({
      'node_modules/other/node_modules/elkjs/package.json': JSON.stringify({ name: 'elkjs', version: '0.12.2', license: 'MIT' }),
      'node_modules/other/node_modules/elkjs/LICENSE': elk.text,
      'node_modules/other/node_modules/elkjs/lib/elk-worker.min.js': content,
    });

    test.each<[scenario: string, extra: () => Extra]>([
      ['the original worker', () => ({})],
      ['another script next to it', () => ({ plugins: [emit({ fileName: 'other.js' }, 'console.log(1);')] })],
      ['a copy with a fixed name', () => ({ plugins: [emit({ fileName: 'previous.js' }, worker())] })],
      ['a copy whose name Vite gives to both, because they are equal', () => ({ plugins: [emit({ name: 'previous.js' }, worker())] })],
      ['a changed file with a similar name', () => ({ files: { 'elk-worker.min.js': changed() }, main: `import similar from './elk-worker.min.js?url';\nconsole.log(similar);\n` })],
    ])('is accepted: %s', async (_, extra) => {
      const { main = '', ...rest } = extra();
      expect(await buildWith([library(worker())], undefined, undefined, { ...rest, main: IMPORT + main })).toContain('\n### Components embedded in the worker\n');
    });

    test.each<[scenario: string, item: () => Library, extra: () => Extra, message: RegExp]>([
      ['one changed byte', () => library(changed()), () => ({}), /elk-worker\.min-\S+\.js is not the approved worker: its SHA-256 is [0-9a-f]{64} instead of 217396b2/],
      ['no file', () => library(), () => ({}), /failed to resolve import .+elk-worker\.min\.js/],
      ['an empty file', () => library(''), () => ({}), /is not the approved worker: its SHA-256 is e3b0c442/],
      ['a changed worker and the original one as previous.js', () => library(changed()), () => ({ plugins: [emit({ fileName: 'previous.js' }, worker())] }), /elk-worker\.min-\S+\.js is not the approved worker/],
      ['a changed worker and the original one with a similar name', () => library(changed()), () => ({ files: { 'elk-worker.min.js': worker() }, main: `import similar from './elk-worker.min.js?url';\nconsole.log(similar);\n` }), /elk-worker\.min-\S+\.js is not the approved worker/],
      ['another version of ELK.js with the same worker', () => ({ ...library(worker()), version: '0.12.3' }), () => ({}), /elkjs 0\.12\.3: its notice was checked for version 0\.12\.2 only/],
      [
        'two different workers of ELK.js',
        () => library(worker()),
        () => ({ files: { ...second(changed()), 'node_modules/other/package.json': '{"name":"other","version":"1.0.0"}', 'node_modules/other/LICENSE': 'License' }, main: `import second from './node_modules/other/node_modules/elkjs/lib/elk-worker.min.js?url';\nconsole.log(second);\n` }),
        /2 files come from elk-worker\.min\.js/,
      ],
      [
        'code that starts another file',
        () => library(worker()),
        () => ({ plugins: [{ name: 'redirect', generateBundle: (_, bundle) => Object.values(bundle).forEach((item) => item.type === 'chunk' && (item.code = item.code.replace(/elk-worker\.min-[\w-]+\.js/, 'changed.js'))) }, emit({ fileName: 'assets/changed.js' }, changed())] }),
        /the code does not use \S+elk-worker\.min-\S+\.js/,
      ],
    ])('is rejected: %s', async (_, item, extra, message) => {
      const { main = '', ...rest } = extra();
      await expect(buildWith([item()], undefined, undefined, { ...rest, main: IMPORT + main })).rejects.toThrow(message);
    });
  });

  test('names only the tools whose code is there', async () => {
    const toolsOf = (file: string) => [...file.matchAll(/^- \*\*(.+?)\*\*/gm)].map((match) => match[1]);
    const loader = 'throw Object.assign(new Error(), { code: "MODULE_NOT_FOUND" });';
    const helper = 'export const type = (o) => { "@babel/helpers - typeof"; return typeof o; }; console.log(type(1));';
    expect(toolsOf(await buildWith([other]))).toEqual(['Vite', 'es-module-shims']);
    expect(toolsOf(await buildWith([{ ...other, code: loader }]))).toEqual(['browser-pack', 'Vite', 'es-module-shims']);
    expect(toolsOf(await buildWith([{ ...other, code: 'const module = {}; const f = () => 1; module.exports = f(); console.log(module);' }]))).toEqual(['umd', 'Vite', 'es-module-shims']);
    expect(toolsOf(await buildWith([{ ...other, code: helper }]))).toEqual(['Babel', 'Vite', 'es-module-shims']);
    expect(toolsOf(await buildWith([other], undefined, undefined, { files: { 'common.cjs': 'exports.a = Math.random();' }, main: `import common from './common.cjs'; console.log(common);` }))).toEqual(['Rolldown', 'esbuild', 'Vite', 'es-module-shims']);
  });

  test('has the section also without any library', async () => {
    expect(await buildWith([])).toMatch(new RegExp(`^# Licenses\n[^]*\n${RUNTIME}\n[^]*SOFTWARE\\.\\s*$`));
  });

  test('fails if a library brings a section with the same heading', async () => {
    await expect(buildWith([{ ...other, text: `License of other\n\n${RUNTIME}\n\nNothing.` }])).rejects.toThrow(`"${RUNTIME}": 2 sections instead of one`);
  });

  /** Creates a file of its own for each of these modules. */
  const chunks = (ids: string[]): Plugin => ({
    name: 'chunks',
    buildStart() {
      for (const id of ids) this.emitFile({ type: 'chunk', id });
    },
  });

  // Only the identifier says where a virtual module comes from, never its content.
  describe('fails for code of a tool that nobody has looked at:', () => {
    /** Adds modules with exactly these identifiers. Those of "apart" get a file of their own. */
    const adding = (modules: Record<string, string>, apart: string[] = []): Extra => {
      const ids = Object.keys(modules);
      return {
        main: ids.map((id, index) => (apart.includes(id) ? '' : `import 'add:${index}';`)).join('\n'),
        plugins: [chunks(apart.map((id) => `add:${ids.indexOf(id)}`)), { name: 'tool', enforce: 'pre', resolveId: (name) => (name.startsWith('add:') ? ids[Number(name.slice(4))] : null), load: (id) => modules[id] ?? null }],
      };
    };
    const code = 'console.log("runtime");';
    const snippets = [`console.log('MODULE_NOT_FOUND');`, 'const module = {}; const f = () => 1; module.exports = f(); console.log(module);', `console.log('@babel/helpers');`];
    const modules: Record<string, string> = {};
    beforeAll(async () => {
      const collect: Plugin = { name: 'collect', generateBundle: (_, bundle) => Object.values(bundle).forEach((item) => item.type === 'chunk' && Object.entries(item.modules).forEach(([id, { code }]) => (modules[id] = code ?? ''))) };
      await buildWith([other], undefined, undefined, { ...known, plugins: [collect] });
    }, TEST_LIMIT);
    const known = { files: { 'common.cjs': 'exports.a = Math.random();' }, main: `import common from './common.cjs'; console.log(common);` };

    const refused: [scenario: string, id: string, code: string][] = [
      ['an unknown module', '\0tool/runtime.js', code],
      ['with the text of browser-pack', '\0tool/runtime.js', snippets[0]!],
      ['with the text of umd', '\0tool/runtime.js', snippets[1]!],
      ['with the text of Babel', '\0tool/runtime.js', snippets[2]!],
      ['with the texts of all tools', '\0tool/runtime.js', `{ ${snippets.join(' }\n{ ')} }`],
      ['a name in other letters', '\0Rolldown/runtime.js', code],
      ['other letters at the end', '\0vite/modulepreload-polyfill.JS', code],
      ['a longer name', '\0rolldown/runtime.js.map.js', code],
      ['a name with a query', '\0rolldown/runtime.js?v=1', code],
      ['a name with a fragment', '\0vite/modulepreload-polyfill.js#x', code],
      ['a longer beginning', '\0other/rolldown/runtime.js', code],
      ['a second mark', '\0\0rolldown/runtime.js', code],
      ['a known name without the mark', 'rolldown/runtime.js', code],
      ['a name without the mark', 'virtual:tool', snippets[0]!],
      ['a mark inside of a path', `${frontend}main.js\0tool`, snippets[2]!],
    ];
    // It does not matter that the known ones are there, too, or in which file it is.
    const ways: [way: string, extra: (id: string, code: string) => Extra][] = [
      ['alone', (id, code) => adding({ [id]: code })],
      ['next to the known ones', (id, code) => ({ ...known, ...adding({ [id]: code }), main: `${known.main}\n${adding({ [id]: code }).main}` })],
      ['in a file of its own', (id, code) => adding({ [id]: code }, [id])],
    ];
    test.each(refused.flatMap(([scenario, id, code]) => ways.map(([way, extra]) => [scenario, way, id, extra(id, code)] as const)))('%s, %s', async (_, __, id, extra) => {
      const problem = `${id.replaceAll('\0', '\\0')}: a tool has added this code, and nobody has checked its license, see "Licenses of the libraries" in the README`;
      await expect(buildWith([other], undefined, undefined, extra)).rejects.toThrow(problem);
    });

    test.each(['\0rolldown/runtime.js', '\0vite/modulepreload-polyfill.js'])('a copy of the known module %j under another name', async (id) => {
      expect(modules[id]).toBeTruthy();
      await expect(buildWith([other], undefined, undefined, adding({ '\0copy.js': `${modules[id]}\nconsole.log("copy");` }))).rejects.toThrow('\\0copy.js: a tool has added this code');
    });

    // Vite adds this one as soon as code is loaded with import(...).
    test('a module of Vite that the explorer does not need until now', async () => {
      await expect(buildWith([other], undefined, undefined, { files: { 'later.js': 'console.log("later");' }, main: `import('./later.js');` })).rejects.toThrow('\\0vite/preload-helper.js: a tool has added this code');
    });

    test('several of them, all with their names', async () => {
      await expect(buildWith([other], undefined, undefined, adding({ '\0a.js': 'console.log(1);', '\0b.js': 'console.log(2);' }, ['\0b.js']))).rejects.toThrow('\\0a.js, \\0b.js: a tool has added this code');
    });

    // Nothing of these is in the files, so there is nothing whose license matters.
    test('but not for a module that is empty, or that is left out because nobody uses it', async () => {
      await expect(buildWith([other], undefined, undefined, adding({ '\0tool/empty.js': '', '\0tool/unused.js': 'export const unused = 1;' }))).resolves.toContain('**Vite**');
    });
  });

  test('the content of a known module of a tool says nothing about other tools', async () => {
    const vite: Plugin = { name: 'vite-with-texts', transform: (code, id) => (id === '\0vite/modulepreload-polyfill.js' ? `${code}\nconsole.log('MODULE_NOT_FOUND', '@babel/helpers');` : null) };
    const file = await buildWith([other], undefined, undefined, { plugins: [vite] });
    expect([...file.matchAll(/^- \*\*(.+?)\*\*/gm)].map((match) => match[1])).toEqual(['Vite', 'es-module-shims']);
  });

  test('names each tool once, however many files contain its code', async () => {
    const loader = (name: string) => `console.log('${name}', 'MODULE_NOT_FOUND');\nexport default Math.random();`;
    const file = await buildWith([other], undefined, undefined, {
      files: { 'a.js': loader('a'), 'b.js': loader('b'), 'a.cjs': 'exports.a = Math.random();', 'b.cjs': 'exports.b = Math.random();' },
      plugins: [chunks(['./a.js', './b.js', './a.cjs', './b.cjs'])],
    });
    expect([...file.matchAll(/^- \*\*(.+?)\*\*/gm)].map((match) => match[1])).toEqual(['browser-pack', 'Rolldown', 'esbuild', 'Vite', 'es-module-shims']);
  });

  test('fails for a damaged text that these libraries do not need', async () => {
    const texts = mkdtempSync(join(tmpdir(), 'texts-'));
    directories.push(texts);
    cpSync(LICENSES, texts, { recursive: true });
    writeFileSync(join(texts, 'epl-1.0.txt'), '');
    await expect(buildWith([other], undefined, texts)).rejects.toThrow('scripts/licenses/epl-1.0.txt is empty');
  });

  test('fails if there is no licenses.md at all', async () => {
    await expect(buildWith([other], false)).rejects.toThrow('Vite has not created licenses.md');
  });

  test('uses the license of the package as soon as it contains one', async () => {
    const file = await buildWith([{ name: 'react-compiler-runtime', version: '1.1.0', text: 'Its own license' }]);
    expect(file).toMatch(/\n## react-compiler-runtime - 1\.1\.0 \(MIT\)\n\nIts own license\n$/);
  });
});

describe('a damaged section of the build tools is rejected', () => {
  const [begin, end] = ['\n' + RUNTIME, '\n## @fontsource-variable/inter - '];
  const section = (file: string) => file.slice(file.indexOf(begin), file.indexOf(end));
  const line = (name: string) => new RegExp(`^- \\*\\*${name}\\*\\*.*\\n`, 'm');
  test.each<[problem: string, change: (file: string) => string]>([
    ['no section', (file) => file.replace(section(file), () => '')],
    ['a repeated section', (file) => file.replace(section(file), (text) => text + text)],
    ['no license', (file) => file.replace(section(file), (text) => text.replace(storedTexts()['mit.txt'], () => ''))],
    ['another license', (file) => file.replace(section(file), (text) => text.replace(storedTexts()['mit.txt'], () => installed('d3-color').text))],
    ['a repeated license', (file) => file.replace(section(file), (text) => text.replace(storedTexts()['mit.txt'], (mit) => `${mit}\n${mit}`))],
    ['an additional sentence', (file) => file.replace(end, () => `\nMore.\n${end}`)],
    ...TOOLS.flatMap(({ name, copyright }): [string, (file: string) => string][] => [
      [`no ${name}`, (file) => file.replace(line(name), '')],
      [`no notice of ${name}`, (file) => file.replace(copyright, () => '')],
      [`${name} twice`, (file) => file.replace(line(name), (text) => text + text)],
    ]),
  ])('%s', (_, change) => {
    const file = bytes.toString();
    const expected = section(file).trim();
    expect(checkRuntimeNotice(file, expected)).toEqual([]);
    const damaged = change(file);
    expect(damaged).not.toBe(file);
    expect(checkRuntimeNotice(damaged, expected)).toEqual([expect.stringContaining(`"${RUNTIME}"`)]);
  });
});

// The texts in scripts/licenses, with a sentence whose meaning is turned around.
const STORED: { name: string; heading: string; holder: string; paragraph: RegExp; meaning: [from: string, to: string] }[] = [
  { name: 'react.txt', heading: 'MIT License', holder: 'Meta Platforms, Inc.', paragraph: /The above copyright notice[^]*?\n\n/, meaning: ['shall be included', 'shall be excluded'] },
  { name: 'apache-2.0.txt', heading: 'Apache License', holder: '[name of copyright owner]', paragraph: / +\(a\) You must give any other recipients[^]*?\n\n/, meaning: ['You must give any other', 'You need not give any other'] },
  { name: 'epl-1.0.txt', heading: 'Eclipse Public License - v 1.0', holder: 'The Eclipse Foundation', paragraph: /iv\) states that source code[^]*?\n\n/, meaning: ['is available from such', 'is not available from such'] },
  { name: 'apache-1.1-xerces.txt', heading: 'The Apache Software License, Version 1.1', holder: 'The Apache Software Foundation', paragraph: /2\. Redistributions in binary form[^]*?\n\n/, meaning: ['must reproduce', 'need not reproduce'] },
  { name: 'mit.txt', heading: 'Permission is hereby granted', holder: 'AUTHORS OR COPYRIGHT HOLDERS', paragraph: /The above copyright notice[^]*?\n\n/, meaning: ['shall be included', 'shall be excluded'] },
  { name: 'harmony-notice.txt', heading: 'Apache Harmony', holder: 'The Apache Software Foundation', paragraph: /This product includes[^]*?\n\n/, meaning: ['are licensed', 'are not licensed'] },
];

const DAMAGES: [damage: string, change: (text: string, document: (typeof STORED)[number]) => string | Buffer | undefined, message: string][] = [
  ['is missing', () => undefined, 'is missing'],
  ['is empty', () => '', 'is empty'],
  ['contains only whitespace', () => ' \n\n\t\n', 'contains only whitespace'],
  ['has another heading', (text, { heading }) => text.replace(heading, () => 'Another License'), 'is not the approved text'],
  ['has another holder', (text, { holder }) => text.replace(holder, () => 'Somebody Else'), 'is not the approved text'],
  ['lacks a necessary paragraph', (text, { paragraph }) => text.replace(paragraph, ''), 'is not the approved text'],
  ['has one other character in the middle', (text) => `${text.slice(0, text.length / 2)}~${text.slice(text.length / 2 + 1)}`, 'is not the approved text'],
  ['has a condition with another meaning', (text, { meaning: [from, to] }) => text.replace(from, () => to), 'is not the approved text'],
  ['has another middle', (text) => `${text.slice(0, 100)}XYZ${text.slice(-100)}`, 'is not the approved text'],
  ['has no end', (text) => text.slice(0, -40), 'is not the approved text'],
  ['has an additional sentence', (text) => `${text}\nCommercial use is not allowed.\n`, 'is not the approved text'],
  ['is not UTF-8', (text) => Buffer.concat([Buffer.from(text.slice(0, 200)), Buffer.from([0xff]), Buffer.from(text.slice(200))]), 'is not valid UTF-8'],
  ['is another valid license', (_, { name }) => readFileSync(join(LICENSES, name === 'epl-1.0.txt' ? 'apache-2.0.txt' : 'epl-1.0.txt')), 'is not the approved text'],
  ['has Windows line endings', (text) => text.replaceAll('\n', '\r\n'), 'is not the approved text'],
  ['begins with a byte order mark', (text) => `\uFEFF${text}`, 'is not the approved text'],
];

describe('the stored texts', () => {
  const directory = mkdtempSync(join(tmpdir(), 'texts-'));
  afterAll(() => rmSync(directory, { recursive: true, force: true }));
  beforeEach(() => cpSync(LICENSES, directory, { recursive: true }));

  test('are the approved ones', () => {
    expect(readdirSync(LICENSES).sort()).toEqual(STORED.map(({ name }) => name).sort());
    expect(Object.keys(APPROVED).sort()).toEqual(STORED.map(({ name }) => name).sort());
    expect(Object.keys(storedTexts())).toEqual(Object.keys(APPROVED));
    expect(storedTexts()['react.txt']).toBe(installed('react').text);
  });

  test('keep the indentation of the first line', () => {
    expect(storedTexts()['apache-2.0.txt']).toMatch(/^ {33}Apache License\n/);
  });

  describe.each(STORED)('$name', (document) => {
    test.each(DAMAGES)('%s', (_, change, message) => {
      const path = join(directory, document.name);
      const original = readFileSync(path, 'utf8');
      const damaged = change(original, document);
      rmSync(path);
      if (damaged !== undefined) {
        expect(damaged.toString()).not.toBe(original);
        writeFileSync(path, damaged);
      }
      expect(() => storedTexts(directory)).toThrow(`scripts/licenses/${document.name} ${message}`);
      // Nothing repairs the file.
      if (damaged === undefined) expect(existsSync(path)).toBe(false);
      else expect(readFileSync(path)).toEqual(Buffer.from(damaged));
    });

    test('has another checksum', () => {
      const approved = { ...APPROVED, [document.name]: '0'.repeat(64) };
      expect(() => storedTexts(directory, approved)).toThrow(`scripts/licenses/${document.name} is not the approved text`);
    });
  });

  test('need a checksum', () => {
    writeFileSync(join(directory, 'new.txt'), 'A new license');
    expect(() => storedTexts(directory)).toThrow('scripts/licenses/new.txt has no approved checksum');
  });
});
