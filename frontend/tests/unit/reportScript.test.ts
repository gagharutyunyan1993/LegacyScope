// Runs scripts/reports.mjs in a copy of the directories that it needs. Node takes
// the place of Go and of the command line: "node test ..." runs the file "test".
import { spawnSync } from 'node:child_process';
import { copyFileSync, existsSync, lstatSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, readlinkSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { crc32 } from 'node:zlib';
import { afterEach, beforeEach, describe, expect, test } from 'vitest';

const SCRIPT = fileURLToPath(new URL('../../scripts/reports.mjs', import.meta.url));

let root = '';
const inside = (...path: string[]) => join(root, ...path);
const run = (command: string, env: Record<string, string>) => spawnSync(process.execPath, [inside('frontend/scripts/reports.mjs'), command], { cwd: inside('bin'), env: { ...process.env, ...env }, encoding: 'utf8' });

beforeEach(() => {
  root = mkdtempSync(join(tmpdir(), 'legacyscope-script-'));
  for (const directory of ['frontend/scripts', 'frontend/tests/generated', 'frontend/tests/fixtures', 'frontend/public/demo', 'backend', 'bin', 'samples/rpgle/01-basic', 'samples/rpgle/02-other']) {
    mkdirSync(inside(directory), { recursive: true });
  }
  copyFileSync(SCRIPT, inside('frontend/scripts/reports.mjs'));
});
afterEach(() => rmSync(root, { recursive: true, force: true }));

describe('generate:large', () => {
  const file = () => inside('frontend/tests/generated/mass-dependency.json');
  const names = () => readdirSync(inside('frontend/tests/generated'));
  const COMPLETE = `JSON.stringify({ schemaVersion: '1.0', files: Array(1002).fill({}), dependencies: Array(5000).fill({}), impact: null })`;
  const generate = (code: string, env: Record<string, string> = {}) => {
    writeFileSync(inside('backend/test'), `const write = (text) => require('node:fs').writeFileSync(process.env.LEGACYSCOPE_EXPORT, text, { flag: 'wx' });\nconst complete = ${COMPLETE};\n${code}`);
    return run('large', { GO: process.execPath, ...env });
  };

  test('creates the first report', () => {
    const { status, stdout } = generate('write(complete)');
    expect([status, stdout.replaceAll('\\', '/')]).toEqual([0, 'Created tests/generated/mass-dependency.json\n']);
    expect(JSON.parse(readFileSync(file(), 'utf8')).files).toHaveLength(1002);
    expect(names()).toEqual(['mass-dependency.json']);
  });

  test('replaces the old report', () => {
    writeFileSync(file(), 'old');
    expect(generate('write(complete)').status).toBe(0);
    expect(JSON.parse(readFileSync(file(), 'utf8')).dependencies).toHaveLength(5000);
    expect(names()).toEqual(['mass-dependency.json']);
  });

  test('the old report stays until the new one is complete', () => {
    writeFileSync(file(), 'old');
    const old = JSON.stringify(file());
    expect(generate(`if (require('node:fs').readFileSync(${old}, 'utf8') !== 'old') process.exit(1);\nwrite(complete)`).status).toBe(0);
  });

  test.each<[string, string, Record<string, string>]>([
    ['Go is missing', '', { GO: join(tmpdir(), 'legacyscope-no-such-program') }],
    ['the generator fails', 'process.exit(1)', {}],
    ['the generator fails after the report', 'write(complete); process.exit(1)', {}],
    ['there is no report', '', {}],
    ['the report is empty', 'write("")', {}],
    ['the report is cut off', 'write(complete.slice(0, -5))', {}],
    ['the report is another one', `write('{"schemaVersion":"1.0","files":[],"dependencies":[],"impact":null}')`, {}],
    ['the format is another one', `write(complete.replace('1.0', '2.0'))`, {}],
  ])('keeps the old report if %s', (_, code, env) => {
    writeFileSync(file(), 'old');
    const { status, stderr } = generate(code, env);
    expect(status).toBe(1);
    expect(stderr).not.toBe('');
    expect(readFileSync(file(), 'utf8')).toBe('old');
    expect(names()).toEqual(['mass-dependency.json']);
  });

  test('keeps a directory at the place of the report', () => {
    mkdirSync(file());
    writeFileSync(join(file(), 'note.txt'), 'old');
    const { status, stderr } = generate('write(complete)');
    expect([status, stderr]).toEqual([1, 'tests/generated/mass-dependency.json is no regular file, so it is not replaced.\n']);
    expect(readdirSync(file())).toEqual(['note.txt']);
    expect(names()).toEqual(['mass-dependency.json']);
  });

  test('keeps a link and the file behind it', ({ skip }) => {
    const other = inside('other.json');
    writeFileSync(other, 'other');
    try {
      symlinkSync(other, file());
    } catch {
      skip('Links need special rights on Windows.');
    }
    expect(generate('write(complete)').status).toBe(1);
    expect(lstatSync(file()).isSymbolicLink()).toBe(true);
    expect(readlinkSync(file())).toBe(other);
    expect(readFileSync(other, 'utf8')).toBe('other');
  });
});

describe('generate:fixtures', () => {
  // The program prints the report; the last argument tells the samples apart.
  const program = (code: string) => {
    for (const command of ['analyze', 'impact']) {
      writeFileSync(inside('bin', command), `const report = { schemaVersion: '1.0', files: [], dependencies: [], impact: ${command === 'impact' ? '{}' : 'null'} };\nconst last = process.argv.at(-1);\n${code}`);
    }
    return run('fixtures', { LEGACYSCOPE_BINARY: process.execPath });
  };
  const fixture = (name: string) => inside('frontend/tests/fixtures', `${name}.json`);

  test('creates all reports', () => {
    writeFileSync(fixture('01-basic'), 'old');
    expect(program('console.log(JSON.stringify(report))').status).toBe(0);
    expect(JSON.parse(readFileSync(fixture('01-basic'), 'utf8')).impact).toBeNull();
    expect(JSON.parse(readFileSync(fixture('northstar-impact'), 'utf8')).impact).toEqual({});
  });

  test.each([
    ['fails', 'process.exit(1)'],
    ['is damaged', 'console.log("{")'],
    ['belongs to another command', 'console.log(JSON.stringify({ ...report, impact: {} }))'],
  ])('keeps all old reports if one %s', (_, code) => {
    writeFileSync(fixture('01-basic'), 'old');
    expect(program(`if (last.endsWith('02-other')) { ${code} } else console.log(JSON.stringify(report))`).status).toBe(1);
    expect(readFileSync(fixture('01-basic'), 'utf8')).toBe('old');
    expect(existsSync(fixture('northstar-impact'))).toBe(false);
  });
});

describe('generate:demo', () => {
  const REPORT = `{ schemaVersion: '1.0', files: [{ id: 'file:B', role: 'COPYBOOK' }, { id: 'file:C', role: null }], programs: [{ id: 'program:A' }], dependencies: [], impact: null }`;
  /** The code can change the report of one target before it is printed. */
  const program = (code = '') => {
    writeFileSync(inside('bin/analyze'), `console.log(JSON.stringify(${REPORT}, null, 2))`);
    writeFileSync(inside('bin/impact'), `const target = process.argv.at(-1);\nconst report = { ...${REPORT}, impact: { target, complete: true, items: [] } };\n${code}\nconsole.log(JSON.stringify(report, null, 2))`);
    return run('demo', { LEGACYSCOPE_BINARY: process.execPath });
  };
  const file = (name: string) => inside('frontend/public/demo', name);

  test('creates one compact result for every target', () => {
    expect(program().status).toBe(0);
    const text = readFileSync(file('northstar-impact.json'), 'utf8');
    expect(text.split('\n').slice(1)).toEqual(['{"target":"program:A","complete":true,"items":[]},', '{"target":"file:B","complete":true,"items":[]}', ']}', '']);
    const checksum = crc32(JSON.stringify(JSON.parse(readFileSync(file('northstar-parts.json'), 'utf8'))));
    expect(JSON.parse(text).report).toEqual({ file: 'northstar-parts.json', crc32: checksum.toString(16).padStart(8, '0') });
  });

  test.each([
    ['fails', 'process.exit(1)'],
    ['belongs to another target', `report.impact.target = 'program:B'`],
    ['has no result', 'report.impact = null'],
    ['belongs to another report', `report.programs = []`],
  ])('keeps the old files if the impact report of the last target %s', (_, code) => {
    writeFileSync(file('northstar-parts.json'), 'old');
    writeFileSync(file('northstar-impact.json'), 'old');
    const { status, stderr } = program(`if (target === 'file:B') { ${code} }`);
    expect(status).toBe(1);
    expect(stderr).not.toBe('');
    expect([readFileSync(file('northstar-parts.json'), 'utf8'), readFileSync(file('northstar-impact.json'), 'utf8')]).toEqual(['old', 'old']);
    expect(readdirSync(inside('frontend/public/demo'))).toHaveLength(2);
  });
});
