import { execFile } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { homedir, tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';
import { afterAll, beforeAll, describe, expect, test } from 'vitest';
import { checkNotices, readPackage, type Package } from '../../scripts/licenses';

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
