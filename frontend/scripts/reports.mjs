// Creates the reports that the explorer and its tests use, with the real
// command line of LegacyScope. Reports are never edited by hand.
//
//   node scripts/reports.mjs demo        the demo report and its impact results in public/demo
//   node scripts/reports.mjs fixtures    the reports in tests/fixtures and impact results in tests/impacts
//   node scripts/reports.mjs check       fails if one of these files is out of date
//   node scripts/reports.mjs large       a project with 1,002 files, in tests/generated
//   node scripts/reports.mjs large-impact   the same with the impact on its table
//
// LEGACYSCOPE_BINARY can name a compiled program. Otherwise Go must be installed.
import { execFileSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { existsSync, lstatSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { crc32 } from 'node:zlib';

const frontend = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const root = resolve(frontend, '..');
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
  return process.env.GO ?? (process.platform === 'win32' && existsSync(usual) ? usual : 'go');
}

/** Calls the function with a way to run the command line. */
function withProgram(use) {
  withDirectory((directory) => {
    let program = process.env.LEGACYSCOPE_BINARY;
    if (!program) {
      program = join(directory, 'legacyscope.exe');
      execFileSync(go(), ['build', '-o', program, './cmd/legacyscope'], { cwd: backend, stdio: 'inherit' });
    }
    // Warnings of the analysis are expected: some samples are damaged on purpose.
    use((args) => execFileSync(program, args, { maxBuffer: 1 << 30, stdio: ['ignore', 'pipe', 'ignore'] }));
  });
}

/** Calls the function with an empty directory that exists only for this time. */
function withDirectory(use) {
  const directory = mkdtempSync(join(tmpdir(), 'legacyscope-reports-'));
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
    console.log(`Created ${file}`);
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
  const temporary = `${path}.${randomUUID()}.tmp`;
  try {
    writeFileSync(temporary, content, { flag: 'wx' });
    renameSync(temporary, path);
  } catch (error) {
    rmSync(temporary, { force: true });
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

function check(reports) {
  withProgram((run) => {
    const old = reports.filter((entry) => {
      const path = join(frontend, entry.file);
      return !existsSync(path) || !readFileSync(path).equals(create(run)(entry));
    });
    for (const { file } of old) {
      console.error(`${file} is not what LegacyScope reports now.`);
    }
    if (old.length > 0) {
      console.error('Run "npm run generate:demo" and "npm run generate:fixtures", and look at the changes.');
      process.exitCode = 1;
    } else {
      console.log(`${reports.length} files are up to date.`);
    }
  });
}

/** Uses the generator of the integration tests in backend/tests/integration. */
function generateLarge(name, target = '') {
  // checkReport needs the command to know whether there must be an impact.
  const args = [target ? 'impact' : 'analyze'];
  renew([{ file: `tests/generated/${name}.json`, args, files: 1002, dependencies: 5000 }], () =>
    withDirectory((directory) => {
      const file = join(directory, 'report.json');
      execFileSync(go(), ['test', '-count=1', '-run', '^TestExportReport$', './tests/integration'], {
        cwd: backend,
        stdio: 'inherit',
        env: { ...process.env, LEGACYSCOPE_EXPORT: file, LEGACYSCOPE_EXPORT_TARGET: target },
      });
      return readFileSync(file);
    }),
  );
}

const COMMANDS = {
  demo: () => generate(demo),
  fixtures: () => generate(fixtures),
  check: () => check([...demo, ...fixtures]),
  large: () => generateLarge('mass-dependency'),
  'large-impact': () => generateLarge('mass-dependency-impact', 'table:ORDERS'),
};

const command = process.argv[2] ?? '';
if (!Object.hasOwn(COMMANDS, command)) {
  console.error(`Usage: node scripts/reports.mjs ${Object.keys(COMMANDS).join(' | ')}`);
  process.exitCode = 2;
} else {
  try {
    COMMANDS[command]();
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}
