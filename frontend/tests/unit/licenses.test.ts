import { execFile } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { homedir, tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { build } from 'vite';
import { afterAll, beforeAll, describe, expect, test, vi } from 'vitest';
import { checkNotices, licenseNotices, readPackage, type Package } from '../../scripts/licenses';

const frontend = fileURLToPath(new URL('../..', import.meta.url));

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

  test('is UTF-8 text without paths of this computer', () => {
    const text = new TextDecoder('utf-8', { fatal: true }).decode(bytes);
    expect(text).not.toMatch(/\uFFFD|\r|node_modules/);
    for (const path of [frontend, homedir()]) {
      expect(text).not.toContain(path);
      expect(text).not.toContain(path.replaceAll('\\', '/'));
    }
  });

  test('is accepted by the check of the build', () => {
    expect(checkNotices(bytes.toString(), LIBRARIES.map(([name]) => installed(name)))).toEqual([]);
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
    const problems = checkNotices(damaged, LIBRARIES.map(([name]) => installed(name)));
    expect(problems.length).toBeGreaterThan(0);
    for (const problem of problems) expect(problem).toContain(`"## ${library} - `);
  });
});

// A small project with invented packages and the real Vite.
describe('the build', () => {
  const directories: string[] = [];
  afterAll(() => directories.forEach((directory) => rmSync(directory, { recursive: true, force: true })));

  interface Library { name: string; version?: string; text?: string; code?: string }
  const buildWith = async (libraries: Library[], license: { fileName: string } | false = { fileName: 'licenses.md' }) => {
    const root = mkdtempSync(join(tmpdir(), 'licenses-'));
    directories.push(root);
    const write = (path: string, text: string) => {
      mkdirSync(dirname(join(root, path)), { recursive: true });
      writeFileSync(join(root, path), text);
    };
    for (const { name, version = '1.0.0', text, code = `console.log('${name}');` } of libraries) {
      write(`node_modules/${name}/package.json`, JSON.stringify({ name, version, license: 'MIT', type: 'module', main: 'index.js' }));
      write(`node_modules/${name}/index.js`, code);
      write(`node_modules/${name}/style.woff2`, name);
      if (text !== undefined) write(`node_modules/${name}/LICENSE`, text);
    }
    write('main.js', libraries.map(({ name }) => `import '${name}';`).join('\n'));
    write('index.html', '<script type="module" src="./main.js"></script>');
    await build({ root, configFile: false, logLevel: 'silent', plugins: [licenseNotices('licenses.md')], build: { license, assetsInlineLimit: 0 } });
    return readFileSync(join(root, 'dist/licenses.md'), 'utf8');
  };
  const other = { name: 'other', text: 'License of other' };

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

  test('fails if there is no licenses.md at all', async () => {
    await expect(buildWith([other], false)).rejects.toThrow('Vite has not created licenses.md');
  });

  test.each<[problem: string, change: (text: string) => string]>([
    ['empty', () => ''],
    ['without the copyright notice', (text) => text.replace(/Copyright .*\n/, '')],
    ['incomplete', (text) => text.slice(0, -20)],
    ['another license', () => installed('zod').text],
  ])('fails if the stored license of React is %s', async (_, change) => {
    vi.resetModules();
    vi.doMock('node:fs', async (original) => ({
      ...(await original<typeof import('node:fs')>()),
      readFileSync: (path: string | URL) => (String(path).endsWith('/react.txt') ? change(readFileSync(path, 'utf8')) : readFileSync(path, 'utf8')),
    }));
    const { noticeOf } = await import('../../scripts/licenses');
    vi.doUnmock('node:fs');
    expect(() => noticeOf(installed('react-compiler-runtime'))).toThrow('scripts/licenses/react.txt is not the license of React');
  });

  test('uses the license of the package as soon as it contains one', async () => {
    const file = await buildWith([{ name: 'react-compiler-runtime', version: '1.1.0', text: 'Its own license' }]);
    expect(file).toMatch(/\n## react-compiler-runtime - 1\.1\.0 \(MIT\)\n\nIts own license\n$/);
  });
});
