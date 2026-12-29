// Runs scripts/reports.mjs as a process of its own, in a copy of the directories
// that it needs. Node takes the place of Go and of the command line: "node test"
// runs the file "test". Everything that does not depend on real processes is
// tested in reportCommands.test.ts.
import { execFileSync, spawn } from 'node:child_process';
import { copyFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { beforeEach, describe, expect, test } from 'vitest';
import { runCommand } from '../../scripts/reportCommands.mjs';
import { LARGE, REPORT, RESULTS, useProject } from './reportFiles';

// The start of a process takes 0.1 seconds, but several seconds if other programs
// use all processors, and a script starts up to six of them one after the other.
// A process that hangs is ended after CHILD, so the test reports it and not Vitest.
const CHILD = 90_000;
const TEST = CHILD + 30_000;

const { inside, write, read, list } = useProject();
beforeEach(() => ['reports.mjs', 'reportCommands.mjs'].forEach((name) => copyFileSync(fileURLToPath(new URL(`../../scripts/${name}`, import.meta.url)), inside('frontend/scripts', name))));

interface Result { status: number | null; signal: string | null; stdout: string; stderr: string }
const run = (command: string, env: Record<string, string> = {}) =>
  new Promise<Result>((resolve, reject) => {
    const temporary = inside('temporary');
    const child = spawn(process.execPath, [inside('frontend/scripts/reports.mjs'), command], {
      cwd: inside('bin'),
      env: { ...process.env, GO: process.execPath, LEGACYSCOPE_BINARY: process.execPath, TEMP: temporary, TMP: temporary, TMPDIR: temporary, ...env },
      stdio: ['ignore', 'pipe', 'pipe'],
      timeout: CHILD,
    });
    const result: Result = { status: null, signal: null, stdout: '', stderr: '' };
    child.stdout.setEncoding('utf8').on('data', (text) => (result.stdout += text));
    child.stderr.setEncoding('utf8').on('data', (text) => (result.stderr += text));
    child.on('error', reject).on('close', (status, signal) => resolve({ ...result, status, signal }));
  });

// LEGACYSCOPE_TEST_DELAY makes every stand-in slower, to try the tests under
// worse conditions.
const WAIT = `const wait = (milliseconds) => Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, milliseconds);\nwait(Number(process.env.LEGACYSCOPE_TEST_DELAY ?? 0));\n`;
/** The generator of "large". */
const generator = (code: string) => write('backend/test', `${WAIT}const write = (text) => require('node:fs').writeFileSync(process.env.LEGACYSCOPE_EXPORT, text, { flag: 'wx' });\nconst complete = JSON.stringify({ schemaVersion: '1.0', files: Array(1002).fill({}), dependencies: Array(5000).fill({}), impact: null });\n${code}`);
/** The command line for "demo". The code can change the result of one target. */
const program = (code = '', directory = 'bin') => {
  const report = `{ schemaVersion: '1.0', files: [{ id: 'file:B', role: 'COPYBOOK' }], programs: [{ id: 'program:A' }], dependencies: [], impact: null }`;
  write(`${directory}/analyze`, `${WAIT}console.error('a warning');\nconsole.log(JSON.stringify(${report}, null, 2));`);
  write(`${directory}/impact`, `${WAIT}const target = process.argv.at(-1);\nconst report = { ...${report}, impact: { target } };\n${code}\nconsole.log(JSON.stringify(report));`);
};

/** Whether a process that a test has started still runs. */
const isRunning = (pid: number) => {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
};

describe('the script', { timeout: TEST }, () => {
  test('creates the large report', async () => {
    generator('write(complete);');
    const { stdout, ...rest } = await run('large');
    expect([rest, stdout.replaceAll('\\', '/')]).toEqual([{ status: 0, signal: null, stderr: '' }, 'Created tests/generated/mass-dependency.json\n']);
    expect(JSON.parse(read(LARGE)).files).toHaveLength(1002);
  });

  test('creates the demo report, and leaves out the warnings of the program', async () => {
    program();
    expect(await run('demo')).toEqual({ status: 0, signal: null, stdout: 'Created public/demo/northstar-parts.json\nCreated public/demo/northstar-impact.json\n', stderr: '' });
    expect(JSON.parse(read(RESULTS)).results).toEqual([{ target: 'program:A' }, { target: 'file:B' }]);
  });

  test('waits for a program that starts slowly', async () => {
    generator('wait(5500);\nwrite(complete);');
    expect(await run('large')).toMatchObject({ status: 0, stderr: '' });
    expect(JSON.parse(read(LARGE)).dependencies).toHaveLength(5000);
  });

  test('without a command says how to use it', async () => {
    expect(await run('')).toEqual({ status: 2, signal: null, stdout: '', stderr: 'Usage: node scripts/reports.mjs demo | fixtures | check | large | large-impact\n' });
  });

  test.each<[problem: string, code: string, env: Record<string, string>, message: RegExp]>([
    ['Go is missing', '', { GO: 'legacyscope-no-such-program' }, /^spawnSync legacyscope-no-such-program ENOENT\n$/],
    ['the generator fails after the report', 'write(complete);\nprocess.exit(3);', {}, /^Command failed: .*TestExportReport/],
    ['the generator ends without a report', 'console.log("ok");', {}, /ENOENT/],
    ['the report is cut off', 'write(complete.slice(0, -5));', {}, /is not valid/],
  ])('keeps the large report if %s', async (_, code, env, message) => {
    write(LARGE, 'old');
    generator(code);
    const { status, stderr } = await run('large', env);
    expect(status).toBe(1);
    expect(stderr).toMatch(message);
    expect(list('frontend/tests/generated')).toEqual({ 'mass-dependency.json': 'old' });
  });

  test.each<[problem: string, code: string, env: Record<string, string>, message: RegExp]>([
    ['the program is missing', '', { LEGACYSCOPE_BINARY: 'legacyscope-no-such-program' }, /^spawnSync legacyscope-no-such-program ENOENT\n$/],
    ['the last target fails after its result', `if (target === 'file:B') { console.log(JSON.stringify(report)); process.exit(1); }`, {}, /^Command failed: /],
  ])('keeps the demo report if %s', async (_, code, env, message) => {
    write(REPORT, 'old');
    write(RESULTS, 'old');
    program(code);
    const { status, stderr } = await run('demo', env);
    expect(status).toBe(1);
    expect(stderr).toMatch(message);
    expect(list('frontend/public/demo')).toEqual({ 'northstar-parts.json': 'old', 'northstar-impact.json': 'old' });
  });

  test('several commands at the same time do not disturb each other', async () => {
    program();
    generator('write(complete);');
    const results = await Promise.all([run('large'), run('demo'), run('large'), run('demo')]);
    expect(results.map(({ status, stderr }) => [status, stderr])).toEqual(Array(4).fill([0, '']));
    expect(JSON.parse(read(LARGE)).files).toHaveLength(1002);
    expect(JSON.parse(read(RESULTS)).results).toHaveLength(2);
    expect([list('frontend/tests/generated'), list('frontend/public/demo')].map((files) => Object.keys(files).length)).toEqual([1, 2]);
  });
});

// The same functions as in the script, with a shorter limit.
test('a program that hangs is ended after the limit, and the old report stays', { timeout: TEST }, () => {
  write(LARGE, 'old');
  generator('write(complete);\nsetInterval(() => {}, 1000);');
  let pid = 0;
  const execute = (file: string, args: string[], options: object) => {
    try {
      return execFileSync(file, args, { ...options, timeout: 3000 });
    } catch (error) {
      ({ pid } = error as { pid: number });
      throw error;
    }
  };
  const errors: string[] = [];
  const status = runCommand('large', { root: inside(), temporary: inside('temporary'), env: { ...process.env, GO: process.execPath }, execute, log: () => {}, logError: (line) => errors.push(line) });
  expect([status, errors]).toEqual([1, [expect.stringMatching(/ETIMEDOUT$/)]]);
  expect(pid).toBeGreaterThan(0);
  expect(isRunning(pid)).toBe(false);
  expect(list('frontend/tests/generated')).toEqual({ 'mass-dependency.json': 'old' });
});
