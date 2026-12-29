// What scripts/reports.mjs does. Everything outside of the files comes through
// the options, so tests can take the place of Go and of the command line without
// starting a process.
import { randomUUID } from 'node:crypto';
import { existsSync, lstatSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { crc32 } from 'node:zlib';

/** No process may take longer, in milliseconds. "go test" ends by itself after ten minutes. */
export const LIMIT = 15 * 60_000;

/**
 * @typedef {object} Options
 * @property {string} root directory of the repository
 * @property {string} temporary directory for temporary files
 * @property {Record<string, string | undefined>} env environment variables
 * @property {(file: string, args: string[], options: import('node:child_process').ExecFileSyncOptions) => Buffer | string | null} execute
 *   runs a program and returns its output, or throws an error, as execFileSync does
 * @property {(line: string) => void} log
 * @property {(line: string) => void} logError
 */

/**
 * Carries out a command and returns the exit code: 0, 1 after an error or if a
 * stored report is out of date, and 2 if there is no such command.
 *
 * @param {string} command
 * @param {Options} options
 * @returns {number}
 */
export function runCommand(command, { root, temporary, env, execute, log, logError }) {
  const frontend = join(root, 'frontend');
  const backend = join(root, 'backend');
  const northstar = [join(root, 'demos/northstar-parts/src'), '--name', 'Northstar Parts'];

  const samples = readdirSync(join(root, 'samples/rpgle'), { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map(({ name }) => name);

  // An entry with args is one report. An entry with project contains the results
  // of the impact analysis for all targets of a report, see createImpacts. With
  // unnamed, there is also a column that no code names for every table whose
  // columns are all used.
  const demo = [
    { file: 'public/demo/northstar-parts.json', args: ['analyze', ...northstar] },
    { file: 'public/demo/northstar-impact.json', project: northstar, report: 'northstar-parts.json' },
  ];
  const fixtures = [
    { file: 'tests/fixtures/northstar-impact.json', args: ['impact', ...northstar, '--target', 'column:CUSTOMERS.CREDIT_LIMIT'] },
    // The owner of a procedure is affected without a dependency of its own.
    { file: 'tests/fixtures/northstar-impact-procedure.json', args: ['impact', ...northstar, '--target', 'procedure:CREDITCHK.LOADLIMIT'] },
    // No code names this column, so it is not in the list of columns.
    { file: 'tests/fixtures/06-native-files-impact.json', args: ['impact', join(root, 'samples/rpgle/06-native-files'), '--target', 'column:CURRATES.NOT_NAMED'] },
    ...samples.map((name) => ({ file: `tests/fixtures/${name}.json`, args: ['analyze', join(root, 'samples/rpgle', name)] })),
    ...samples.map((name) => ({ file: `tests/impacts/${name}.json`, project: [join(root, 'samples/rpgle', name)], report: `${name}.json`, unnamed: true })),
  ];

  function go() {
    const usual = 'C:\\Program Files\\Go\\bin\\go.exe';
    return env.GO ?? (process.platform === 'win32' && existsSync(usual) ? usual : 'go');
  }

  /** Calls the function with a way to run the command line. */
  function withProgram(use) {
    withDirectory((directory) => {
      let program = env.LEGACYSCOPE_BINARY;
      if (!program) {
        program = join(directory, 'legacyscope.exe');
        execute(go(), ['build', '-o', program, './cmd/legacyscope'], { cwd: backend, stdio: 'inherit', timeout: LIMIT });
      }
      // Warnings of the analysis are expected: some samples are damaged on purpose.
      use((args) => execute(program, args, { maxBuffer: 1 << 30, stdio: ['ignore', 'pipe', 'ignore'], timeout: LIMIT }));
    });
  }

  /** Calls the function with an empty directory that exists only for this time. */
  function withDirectory(use) {
    const directory = mkdtempSync(join(temporary, 'legacyscope-reports-'));
    try {
      return use(directory);
    } finally {
      rmSync(directory, { recursive: true, force: true, maxRetries: 10 }); // virus scanners
    }
  }

  /**
   * Replaces reports. The old ones stay as they are until all new ones are complete
   * and checked. Create returns the content of one report.
   */
  function renew(reports, create) {
    for (const { file } of reports) {
      const existing = lstatSync(join(frontend, file), { throwIfNoEntry: false });
      if (existing && !existing.isFile()) {
        throw new Error(`${file} is no regular file, so it is not replaced.`);
      }
    }
    const contents = reports.map((report) => {
      const content = create(report);
      if (report.project) {
        return content; // createImpacts has checked every result
      }
      try {
        checkReport(JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(content)), report);
      } catch (error) {
        throw new Error(`The new report for ${report.file} is not valid: ${error.message}`);
      }
      return content;
    });
    reports.forEach(({ file }, i) => {
      replace(join(frontend, file), contents[i]);
      log(`Created ${file}`);
    });
  }

  function checkReport(report, { args, files, dependencies }) {
    if (report.schemaVersion !== '1.0' || !Array.isArray(report.files) || !Array.isArray(report.dependencies)) {
      throw new Error('it has another format');
    }
    if ((report.impact !== null) !== (args?.[0] === 'impact')) {
      throw new Error('it belongs to another command');
    }
    if (files !== undefined && (report.files.length !== files || report.dependencies.length !== dependencies)) {
      throw new Error(`it has ${report.files.length} files and ${report.dependencies.length} dependencies instead of ${files} and ${dependencies}`);
    }
  }

  /** Writes a file next to the old one first, so the old one is never damaged. */
  function replace(path, content) {
    mkdirSync(dirname(path), { recursive: true });
    const unfinished = `${path}.${randomUUID()}.tmp`;
    try {
      writeFileSync(unfinished, content, { flag: 'wx' });
      renameSync(unfinished, path);
    } catch (error) {
      rmSync(unfinished, { force: true });
      throw error;
    }
  }

  /**
   * Returns the results of the impact analysis for every target of a project, one
   * per line. The rest of the reports is the same for all targets, so it is left
   * out. The checksum tells which report the results belong to: it is that of the
   * report without spaces.
   */
  function createImpacts(run, { project, report: file, unnamed = false }) {
    const read = (args) => JSON.parse(run(args).toString('utf8'));
    const report = read(['analyze', ...project]);
    checkReport(report, { args: ['analyze'] });
    const text = JSON.stringify(report);
    const targets = [report.programs, report.procedures, report.tables, report.columns, report.files.filter(({ role }) => role === 'COPYBOOK')].flatMap((entities) => (entities ?? []).map(({ id }) => id));
    if (unnamed) {
      const tables = new Set(report.dependencies.filter(({ allColumns }) => allColumns).map(({ target }) => target));
      targets.push(...[...tables].map((id) => `${id.replace('table:', 'column:')}.NOT_NAMED`));
    }
    const results = targets.map((target) => {
      const { impact, ...rest } = read(['impact', ...project, '--target', target]);
      if (impact?.target !== target || JSON.stringify({ ...rest, impact: null }) !== text) {
        throw new Error(`The impact report for ${target} does not belong to ${file}.`);
      }
      return JSON.stringify(impact);
    });
    const origin = JSON.stringify({ file, crc32: crc32(text).toString(16).padStart(8, '0') });
    return Buffer.from(`{"report":${origin},"results":[${results.map((result) => `\n${result}`).join(',')}\n]}\n`);
  }

  const create = (run) => (entry) => (entry.project ? createImpacts(run, entry) : run(entry.args));

  function generate(reports) {
    withProgram((run) => renew(reports, create(run)));
  }

  /** Returns whether all files are up to date. */
  function check(reports) {
    let isCurrent = false;
    withProgram((run) => {
      const old = reports.filter((entry) => {
        const path = join(frontend, entry.file);
        return !existsSync(path) || !readFileSync(path).equals(create(run)(entry));
      });
      for (const { file } of old) {
        logError(`${file} is not what LegacyScope reports now.`);
      }
      if (old.length > 0) {
        logError('Run "npm run generate:demo" and "npm run generate:fixtures", and look at the changes.');
      } else {
        log(`${reports.length} files are up to date.`);
      }
      isCurrent = old.length === 0;
    });
    return isCurrent;
  }

  /** Uses the generator of the integration tests in backend/tests/integration. */
  function generateLarge(name, target = '') {
    // checkReport needs the command to know whether there must be an impact.
    const args = [target ? 'impact' : 'analyze'];
    renew([{ file: `tests/generated/${name}.json`, args, files: 1002, dependencies: 5000 }], () =>
      withDirectory((directory) => {
        const file = join(directory, 'report.json');
        execute(go(), ['test', '-count=1', '-run', '^TestExportReport$', './tests/integration'], {
          cwd: backend,
          stdio: 'inherit',
          timeout: LIMIT,
          env: { ...env, LEGACYSCOPE_EXPORT: file, LEGACYSCOPE_EXPORT_TARGET: target },
        });
        return readFileSync(file);
      }),
    );
  }

  const commands = {
    demo: () => generate(demo),
    fixtures: () => generate(fixtures),
    check: () => check([...demo, ...fixtures]),
    large: () => generateLarge('mass-dependency'),
    'large-impact': () => generateLarge('mass-dependency-impact', 'table:ORDERS'),
  };
  if (!Object.hasOwn(commands, command)) {
    logError(`Usage: node scripts/reports.mjs ${Object.keys(commands).join(' | ')}`);
    return 2;
  }
  try {
    return commands[command]() === false ? 1 : 0;
  } catch (error) {
    logError(error.message);
    return 1;
  }
}
