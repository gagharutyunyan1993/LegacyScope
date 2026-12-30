// Tests what scripts/reports.mjs does without starting a process: a function
// takes the place of Go and of the command line. reportScript.test.ts runs the
// script itself.
import type { ExecFileSyncOptions } from 'node:child_process';
import { existsSync, linkSync, lstatSync, mkdirSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { crc32 } from 'node:zlib';
import { describe, expect, test } from 'vitest';
import { LIMIT, runCommand } from '../../scripts/reportCommands.mjs';
import { LARGE, REPORT, RESULTS, useProject } from './reportFiles';

const { inside, write, read, list } = useProject();

type Execute = (file: string, args: string[], options: ExecFileSyncOptions) => Buffer | string | null;
const run = (command: string, execute: Execute, env: Record<string, string | undefined> = { GO: 'my go' }) => {
  const [lines, errors]: [string[], string[]] = [[], []];
  // Every process has a limit, so none can hang forever.
  const limited: Execute = (file, args, options) => {
    expect(options.timeout).toBe(LIMIT);
    return execute(file, args, options);
  };
  const status = runCommand(command, { root: inside(), temporary: inside('temporary'), env, execute: limited, log: (line) => lines.push(line), logError: (line) => errors.push(line) });
  return { status, lines, errors };
};
const failure = (message: string) => (): never => {
  throw new Error(message);
};

test('every process ends, but not before the limit of "go test"', () => {
  expect(LIMIT).toBeGreaterThan(10 * 60_000);
  expect(LIMIT).toBeLessThanOrEqual(30 * 60_000);
});

test.each(['', 'toString', 'Demo'])('there is no command "%s"', (command) => {
  expect(run(command, failure('nothing is started'))).toEqual({ status: 2, lines: [], errors: ['Usage: node scripts/reports.mjs demo | fixtures | check | large | large-impact'] });
});

describe('generate:large', () => {
  const large = (impact: object | null = null) => JSON.stringify({ schemaVersion: '1.0', files: Array(1002).fill({}), dependencies: Array(5000).fill({}), impact });
  /** The generator writes the text, if there is one, and then calls the function. */
  const generate = (text: string | Buffer | null, then = () => {}, command = 'large') =>
    run(command, (_, __, { env }) => {
      if (text !== null) writeFileSync(env!.LEGACYSCOPE_EXPORT!, text, { flag: 'wx' });
      then();
      return null;
    });

  test('creates the first report with the generator of the integration tests', () => {
    const calls: unknown[] = [];
    const result = run(
      'large',
      (file, args, { cwd, env, stdio }) => {
        calls.push([file, args, cwd, stdio, env!.OTHER, env!.LEGACYSCOPE_EXPORT_TARGET]);
        expect(env!.LEGACYSCOPE_EXPORT!.startsWith(inside('temporary'))).toBe(true);
        writeFileSync(env!.LEGACYSCOPE_EXPORT!, large(), { flag: 'wx' });
        return null;
      },
      { GO: 'my go', OTHER: 'kept' },
    );
    expect(result).toEqual({ status: 0, lines: ['Created tests/generated/mass-dependency.json'], errors: [] });
    expect(calls).toEqual([['my go', ['test', '-count=1', '-run', '^TestExportReport$', './tests/integration'], inside('backend'), 'inherit', 'kept', '']]);
    expect(list('frontend/tests/generated')).toEqual({ 'mass-dependency.json': large() });
  });

  test('creates the report with an impact', () => {
    let target: string | undefined;
    const result = run('large-impact', (_, __, { env }) => {
      target = env!.LEGACYSCOPE_EXPORT_TARGET;
      writeFileSync(env!.LEGACYSCOPE_EXPORT!, large({}), { flag: 'wx' });
      return null;
    });
    expect([result.status, target]).toEqual([0, 'table:ORDERS']);
    expect(list('frontend/tests/generated')).toEqual({ 'mass-dependency-impact.json': large({}) });
  });

  test('the old report stays until the new one is complete', () => {
    write(LARGE, 'old');
    let during = '';
    expect(generate(large(), () => (during = read(LARGE))).status).toBe(0);
    expect([during, read(LARGE)]).toEqual(['old', large()]);
  });

  test.each<[problem: string, text: string | Buffer | null, then: () => void, message: RegExp]>([
    ['Go is missing', null, failure('spawnSync go ENOENT'), /^spawnSync go ENOENT$/],
    ['the generator fails', null, failure('Command failed: go test'), /^Command failed: go test$/],
    ['the generator fails after the report', large(), failure('Command failed: go test'), /^Command failed: go test$/],
    ['the generator takes too long', large(), failure('spawnSync go ETIMEDOUT'), /^spawnSync go ETIMEDOUT$/],
    ['there is no report', null, () => {}, /^ENOENT/],
    ['the report is empty', '', () => {}, /is not valid: /],
    ['the report is cut off', large().slice(0, -5), () => {}, /is not valid: /],
    ['the report is damaged in the middle', large().replace('{},{}', '{},{'), () => {}, /is not valid: /],
    ['the report is not UTF-8', Buffer.concat([Buffer.from(large().slice(0, -1)), Buffer.from(',"x":"\xff"}', 'latin1')]), () => {}, /is not valid: /],
    ['there is other output in front of the report', `ok\n${large()}`, () => {}, /is not valid: /],
    ['there is other output after the report', `${large()}\nPASS`, () => {}, /is not valid: /],
    ['the report is no object', '[]', () => {}, /is not valid: it has another format$/],
    ['the report is null', 'null', () => {}, /is not valid: /],
    ['the version of the format is another one', large().replace('1.0', '2.0'), () => {}, /is not valid: it has another format$/],
    ['the version of the format is a number', large().replace('"1.0"', '1.0'), () => {}, /is not valid: it has another format$/],
    ['the report belongs to another project', '{"schemaVersion":"1.0","files":[],"dependencies":[],"impact":null}', () => {}, /is not valid: it has 0 files and 0 dependencies instead of 1002 and 5000$/],
    ['a dependency is missing', large().replace('"dependencies":[{},', '"dependencies":['), () => {}, /is not valid: it has 1002 files and 4999 dependencies/],
    ['the report belongs to another command', large({}), () => {}, /is not valid: it belongs to another command$/],
  ])('keeps the old report if %s', (_, text, then, message) => {
    write(LARGE, 'old');
    const { status, lines, errors } = generate(text, then);
    expect([status, lines]).toEqual([1, []]);
    expect(errors).toEqual([expect.stringMatching(message)]);
    expect(list('frontend/tests/generated')).toEqual({ 'mass-dependency.json': 'old' });
  });

  test('creates nothing if there was no report before an error', () => {
    expect(generate('{').status).toBe(1);
    expect(existsSync(inside('frontend/tests'))).toBe(false);
  });

  test('keeps a directory at the place of the report, and does not start the generator', () => {
    write(`${LARGE}/note.txt`, 'old');
    expect(run('large', failure('nothing is started'))).toEqual({ status: 1, lines: [], errors: ['tests/generated/mass-dependency.json is no regular file, so it is not replaced.'] });
    expect(list(LARGE)).toEqual({ 'note.txt': 'old' });
  });

  // On Windows, a file link needs special rights, but a junction does not.
  test.for([
    ['a file', 'file', 'other.json'],
    ['a directory', 'junction', 'other'],
    ['nothing', 'junction', 'missing'],
  ] as const)('keeps a link to %s and what is behind it', ([, type, name], { skip }) => {
    write('other.json', 'other');
    write('other/note.txt', 'other');
    const other = inside(name);
    mkdirSync(inside('frontend/tests/generated'), { recursive: true });
    try {
      symlinkSync(other, inside(LARGE), type);
    } catch (error) {
      if (type === 'junction' || process.platform !== 'win32' || (error as NodeJS.ErrnoException).code !== 'EPERM') throw error;
      skip('Links to files need special rights on Windows.');
    }
    expect(run('large', failure('nothing is started'))).toEqual({ status: 1, lines: [], errors: ['tests/generated/mass-dependency.json is no regular file, so it is not replaced.'] });
    expect(lstatSync(inside(LARGE)).isSymbolicLink()).toBe(true);
    expect([read('other.json'), list('other'), existsSync(inside('missing'))]).toEqual(['other', { 'note.txt': 'other' }, false]);
  });

  // Another command may be about to create the same report.
  test('does not touch an unfinished file of somebody else', () => {
    write(`${LARGE}.tmp`, 'unfinished');
    expect(generate(large()).status).toBe(0);
    expect(list('frontend/tests/generated')).toEqual({ 'mass-dependency.json': large(), 'mass-dependency.json.tmp': 'unfinished' });
    rmSync(inside(`${LARGE}.tmp`));
  });

  test('a second name of the old report keeps its content', () => {
    write(LARGE, 'old');
    linkSync(inside(LARGE), inside('second.json'));
    expect(generate(large()).status).toBe(0);
    expect([read(LARGE), read('second.json')]).toEqual([large(), 'old']);
  });
});

/** The reports of the command line, with "impact" at the end. Change can replace one of them. */
const program =
  (report: Record<string, unknown>, change: (args: string[], report: Record<string, unknown>) => string | undefined = () => undefined): Execute =>
  (_, args) => {
    const [command] = args;
    const { impact: _none, ...rest } = report;
    const result = { ...rest, impact: command === 'impact' ? { target: args.at(-1), complete: true, items: [] } : null };
    return Buffer.from(change(args, result) ?? `${JSON.stringify(result, null, 2)}\n`);
  };
const BINARY = { LEGACYSCOPE_BINARY: 'my program' };
const EMPTY = { schemaVersion: '1.0', files: [], dependencies: [], impact: null };

describe('generate:fixtures', () => {
  test('creates all reports', () => {
    write('frontend/tests/fixtures/01-basic.json', 'old');
    const calls: string[][] = [];
    const { status, lines } = run('fixtures', (file, args, options) => {
      calls.push([file, args[0]!, args.at(-1)!]);
      return program(EMPTY)(file, args, options);
    }, BINARY);
    expect(status).toBe(0);
    expect(lines).toEqual(['northstar-impact', 'northstar-impact-procedure', '06-native-files-impact', '01-basic', '02-other'].map((name) => `Created tests/fixtures/${name}.json`).concat(['01-basic', '02-other'].map((name) => `Created tests/impacts/${name}.json`)));
    const [first, second] = ['01-basic', '02-other'].map((name) => inside('samples/rpgle', name)) as [string, string];
    expect(calls).toEqual([
      ['my program', 'impact', 'column:CUSTOMERS.CREDIT_LIMIT'], ['my program', 'impact', 'procedure:CREDITCHK.LOADLIMIT'], ['my program', 'impact', 'column:CURRATES.NOT_NAMED'],
      ['my program', 'analyze', first], ['my program', 'analyze', second], ['my program', 'analyze', first], ['my program', 'analyze', second],
    ]);
    expect(JSON.parse(read('frontend/tests/fixtures/01-basic.json'))).toEqual(EMPTY);
    expect(JSON.parse(read('frontend/tests/fixtures/northstar-impact.json')).impact.target).toBe('column:CUSTOMERS.CREDIT_LIMIT');
  });

  test.each<[problem: string, change: (report: Record<string, unknown>) => string]>([
    ['fails', failure('Command failed: my program')],
    ['is damaged', () => '{'],
    ['is empty', () => ''],
    ['belongs to another command', (report) => JSON.stringify({ ...report, impact: {} })],
    ['is followed by other output', (report) => `${JSON.stringify(report)}\nWarning`],
  ])('keeps all old reports if one %s', (_, change) => {
    write('frontend/tests/fixtures/01-basic.json', 'old');
    const { status, lines, errors } = run('fixtures', program(EMPTY, (args, report) => (args.at(-1)!.endsWith('02-other') ? change(report) : undefined)), BINARY);
    expect([status, lines, errors.length]).toEqual([1, [], 1]);
    expect(list('frontend/tests/fixtures')).toEqual({ '01-basic.json': 'old' });
  });

  test('also gives results for a column that no code names', () => {
    const report = { ...EMPTY, tables: [{ id: 'table:A' }], dependencies: [{ target: 'table:A', allColumns: true }, { target: 'table:A', allColumns: true }, { target: 'table:B', allColumns: false }] };
    expect(run('fixtures', program(report), BINARY).status).toBe(0);
    expect(JSON.parse(read('frontend/tests/impacts/01-basic.json')).results.map(({ target }: { target: string }) => target)).toEqual(['table:A', 'column:A.NOT_NAMED']);
  });
});

const NORTHSTAR = { ...EMPTY, files: [{ id: 'file:B', role: 'COPYBOOK' }, { id: 'file:C', role: null }], programs: [{ id: 'program:A' }] };

describe('generate:demo', () => {
  test('creates one compact result for every target', () => {
    expect(run('demo', program(NORTHSTAR), BINARY)).toEqual({ status: 0, lines: ['Created public/demo/northstar-parts.json', 'Created public/demo/northstar-impact.json'], errors: [] });
    const text = read(RESULTS);
    expect(text.split('\n').slice(1)).toEqual(['{"target":"program:A","complete":true,"items":[]},', '{"target":"file:B","complete":true,"items":[]}', ']}', '']);
    const checksum = crc32(JSON.stringify(JSON.parse(read(REPORT))));
    expect(JSON.parse(text).report).toEqual({ file: 'northstar-parts.json', crc32: checksum.toString(16).padStart(8, '0') });
  });

  test('builds the program first if there is none', () => {
    const calls: [file: string, command: string][] = [];
    let built = '';
    const { status } = run('demo', (file, args, options) => {
      calls.push([file, args[0]!]);
      if (args[0] !== 'build') return program(NORTHSTAR)(file, args, options);
      built = args[2]!;
      expect([args, options.cwd]).toEqual([['build', '-o', built, './cmd/legacyscope'], inside('backend')]);
      writeFileSync(built, '');
      return null;
    });
    expect(status).toBe(0);
    expect(built.startsWith(inside('temporary'))).toBe(true);
    expect(calls).toEqual([['my go', 'build'], ...['analyze', 'analyze', 'impact', 'impact'].map((command) => [built, command])]);
  });

  test.each<[problem: string, message: string, execute: Execute, env: Record<string, string>]>([
    ['Go is missing', 'spawnSync my go ENOENT', failure('spawnSync my go ENOENT'), { GO: 'my go' }],
    ['the program is missing', 'spawnSync my program ENOENT', failure('spawnSync my program ENOENT'), BINARY],
  ])('keeps the old files if %s', (_, message, execute, env) => {
    write(REPORT, 'old');
    expect(run('demo', execute, env)).toEqual({ status: 1, lines: [], errors: [message] });
    expect(list('frontend/public/demo')).toEqual({ 'northstar-parts.json': 'old' });
  });

  test.each<[problem: string, change: (report: Record<string, unknown>) => unknown, message: RegExp]>([
    ['fails', failure('Command failed: my program'), /^Command failed: my program$/],
    ['takes too long', failure('spawnSync my program ETIMEDOUT'), /^spawnSync my program ETIMEDOUT$/],
    ['belongs to another target', (report) => ({ ...report, impact: { target: 'program:B' } }), /^The impact report for file:B does not belong to northstar-parts\.json\.$/],
    ['has no result', (report) => ({ ...report, impact: null }), /does not belong to/],
    ['belongs to another report', (report) => ({ ...report, programs: [] }), /does not belong to/],
    ['is cut off', () => undefined, /JSON/],
  ])('keeps the old files if the impact report of the last target %s', (_, change, message) => {
    write(REPORT, 'old');
    write(RESULTS, 'old');
    const { status, lines, errors } = run('demo', program(NORTHSTAR, (args, report) => (args.at(-1) === 'file:B' ? (JSON.stringify(change(report)) ?? '{"schemaVersion"') : undefined)), BINARY);
    expect([status, lines, errors]).toEqual([1, [], [expect.stringMatching(message)]]);
    expect(list('frontend/public/demo')).toEqual({ 'northstar-parts.json': 'old', 'northstar-impact.json': 'old' });
  });

  test('keeps the old report if a directory is at the place of the results', () => {
    write(REPORT, 'old');
    write(`${RESULTS}/note.txt`, 'old');
    expect(run('demo', failure('nothing is started'), BINARY).errors).toEqual(['public/demo/northstar-impact.json is no regular file, so it is not replaced.']);
    expect(list('frontend/public/demo')).toEqual({ 'northstar-parts.json': 'old', 'northstar-impact.json': 'no file' });
  });
});

describe('check:reports', () => {
  const generate = () => ['demo', 'fixtures'].forEach((command) => expect(run(command, program(NORTHSTAR), BINARY).status).toBe(0));
  const files = () => ['frontend/public/demo', 'frontend/tests/fixtures', 'frontend/tests/impacts'].map(list);

  test('accepts what the commands have created, and changes nothing', () => {
    generate();
    const before = files();
    expect(run('check', program(NORTHSTAR), BINARY)).toEqual({ status: 0, lines: ['9 files are up to date.'], errors: [] });
    expect(files()).toEqual(before);
  });

  test.each<[problem: string, change: () => void, names: string[]]>([
    ['a changed report', () => writeFileSync(inside(REPORT), `${read(REPORT)} `), ['public/demo/northstar-parts.json']],
    ['an empty and a damaged one', () => [write(RESULTS, ''), write('frontend/tests/impacts/02-other.json', '{')], ['public/demo/northstar-impact.json', 'tests/impacts/02-other.json']],
  ])('names %s', (_, change, names) => {
    generate();
    change();
    const before = files();
    const { status, lines, errors } = run('check', program(NORTHSTAR), BINARY);
    expect([status, lines]).toEqual([1, []]);
    expect(errors).toEqual([...names.map((name) => `${name} is not what LegacyScope reports now.`), 'Run "npm run generate:demo" and "npm run generate:fixtures", and look at the changes.']);
    expect(files()).toEqual(before);
  });

  test('names all missing reports', () => {
    expect(run('check', program(NORTHSTAR), BINARY).errors).toHaveLength(10);
  });

  test('fails if the program does', () => {
    generate();
    expect(run('check', failure('Command failed: my program'), BINARY)).toEqual({ status: 1, lines: [], errors: ['Command failed: my program'] });
  });
});

test('several repositories at the same time do not disturb each other', () => {
  // A second command starts while the first one still waits for its program.
  const other = join('second', 'frontend');
  for (const directory of ['backend', 'frontend', 'samples/rpgle']) mkdirSync(inside('second', directory), { recursive: true });
  let inner: number | undefined;
  const execute = program(NORTHSTAR, (args) => {
    if (inner === undefined && args[0] === 'impact') {
      inner = -1;
      inner = runCommand('demo', { root: inside('second'), temporary: inside('temporary'), env: BINARY, execute: program({ ...NORTHSTAR, programs: [] }), log: () => {}, logError: () => {} });
    }
    return undefined;
  });
  expect([run('demo', execute, BINARY).status, inner]).toEqual([0, 0]);
  expect(JSON.parse(read(RESULTS)).results).toHaveLength(2);
  expect(JSON.parse(read(join(other, 'public/demo/northstar-impact.json'))).results).toHaveLength(1);
});
