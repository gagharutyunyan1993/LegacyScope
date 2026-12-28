import { execFile } from 'node:child_process';
import { cpSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { homedir, tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { build } from 'vite';
import { afterAll, beforeAll, beforeEach, describe, expect, test } from 'vitest';
import { APPROVED, checkNotices, licenseNotices, readPackage, storedTexts, type Package } from '../../scripts/licenses';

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

// "npm run build" does the same after the check of the types. Another
// directory, so the test neither needs nor changes dist.
const output = mkdtempSync(join(tmpdir(), 'explorer-'));
let bytes: Buffer;
let sections: Map<string, string>;
beforeAll(async () => {
  const { NODE_ENV: _, ...env } = process.env; // Vitest sets it, and Vite would build for tests
  await promisify(execFile)(process.execPath, [join(frontend, 'node_modules/vite/bin/vite.js'), 'build', '--outDir', output, '--emptyOutDir'], { cwd: frontend, env });
  bytes = readFileSync(join(output, 'licenses.md'));
  const headings = LIBRARIES.map(([name, version, license]) => `\n## ${name} - ${version} (${license})\n`);
  const text = bytes.toString();
  const starts = headings.map((heading) => text.indexOf(heading));
  sections = new Map(LIBRARIES.map(([name], index) => [name, starts[index]! < 0 ? '' : text.slice(starts[index]! + headings[index]!.length, starts[index + 1])]));
}, 60_000);
afterAll(() => rmSync(output, { recursive: true, force: true }));

const section = (name: string) => sections.get(name)!;
const inOneLine = (text: string) => text.replace(/\s+/g, ' ');
const installed = (name: string): Package => readPackage(join(frontend, 'node_modules', name));

describe('licenses.md of the built explorer', () => {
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
  const buildWith = async (libraries: Library[], license: { fileName: string } | false = { fileName: 'licenses.md' }, texts?: string) => {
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
    write('main.js', libraries.map(({ name }) => `import '${name}';`).join('\n'));
    write('index.html', '<script type="module" src="./main.js"></script>');
    await build({ root, configFile: false, logLevel: 'silent', plugins: [licenseNotices('licenses.md', texts)], build: { license, assetsInlineLimit: 0 } });
    return readFileSync(join(root, 'dist/licenses.md'), 'utf8');
  };
  const other = { name: 'other', text: 'License of other' };
  const elk = { name: 'elkjs', version: '0.12.2', text: 'License of ELK.js', code: `console.log(new URL('./lib/elk-worker.min.js', import.meta.url).href);` };
  const worker = () => readFileSync(join(frontend, 'node_modules/elkjs/lib/elk-worker.min.js'));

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

// The texts in scripts/licenses, with a sentence whose meaning is turned around.
const STORED: { name: string; heading: string; holder: string; paragraph: RegExp; meaning: [from: string, to: string] }[] = [
  { name: 'react.txt', heading: 'MIT License', holder: 'Meta Platforms, Inc.', paragraph: /The above copyright notice[^]*?\n\n/, meaning: ['shall be included', 'shall be excluded'] },
  { name: 'apache-2.0.txt', heading: 'Apache License', holder: '[name of copyright owner]', paragraph: / +\(a\) You must give any other recipients[^]*?\n\n/, meaning: ['You must give any other', 'You need not give any other'] },
  { name: 'epl-1.0.txt', heading: 'Eclipse Public License - v 1.0', holder: 'The Eclipse Foundation', paragraph: /iv\) states that source code[^]*?\n\n/, meaning: ['is available from such', 'is not available from such'] },
  { name: 'apache-1.1-xerces.txt', heading: 'The Apache Software License, Version 1.1', holder: 'The Apache Software Foundation', paragraph: /2\. Redistributions in binary form[^]*?\n\n/, meaning: ['must reproduce', 'need not reproduce'] },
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
