// Creates the reports that the explorer and its tests use, with the real
// command line of LegacyScope. Reports are never edited by hand.
//
//   node scripts/reports.mjs demo        the demo report in public/demo
//   node scripts/reports.mjs fixtures    the reports in tests/fixtures
//   node scripts/reports.mjs check       fails if one of these files is out of date
//   node scripts/reports.mjs large       a project with 1,002 files, in tests/generated
//
// LEGACYSCOPE_BINARY can name a compiled program. Otherwise Go must be installed.
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const frontend = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const root = resolve(frontend, '..');
const backend = join(root, 'backend');
const northstar = [join(root, 'demos/northstar-parts/src'), '--name', 'Northstar Parts'];

const demo = [{ file: 'public/demo/northstar-parts.json', args: ['analyze', ...northstar] }];
const fixtures = [
  { file: 'tests/fixtures/northstar-impact.json', args: ['impact', ...northstar, '--target', 'column:CUSTOMERS.CREDIT_LIMIT'] },
  // The owner of a procedure is affected without a dependency of its own.
  { file: 'tests/fixtures/northstar-impact-procedure.json', args: ['impact', ...northstar, '--target', 'procedure:CREDITCHK.LOADLIMIT'] },
  // No code names this column, so it is not in the list of columns.
  { file: 'tests/fixtures/06-native-files-impact.json', args: ['impact', join(root, 'samples/rpgle/06-native-files'), '--target', 'column:CURRATES.NOT_NAMED'] },
  ...readdirSync(join(root, 'samples/rpgle'), { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map(({ name }) => ({ file: `tests/fixtures/${name}.json`, args: ['analyze', join(root, 'samples/rpgle', name)] })),
];

function go() {
  const usual = 'C:\\Program Files\\Go\\bin\\go.exe';
  return process.env.GO ?? (process.platform === 'win32' && existsSync(usual) ? usual : 'go');
}

/** Calls the function with a way to run the command line. */
function withProgram(use) {
  const directory = mkdtempSync(join(tmpdir(), 'legacyscope-reports-'));
  try {
    let program = process.env.LEGACYSCOPE_BINARY;
    if (!program) {
      program = join(directory, 'legacyscope.exe');
      execFileSync(go(), ['build', '-o', program, './cmd/legacyscope'], { cwd: backend, stdio: 'inherit' });
    }
    // Warnings of the analysis are expected: some samples are damaged on purpose.
    use((args) => execFileSync(program, args, { maxBuffer: 1 << 30, stdio: ['ignore', 'pipe', 'ignore'] }));
  } finally {
    rmSync(directory, { recursive: true, force: true });
  }
}

function generate(reports) {
  withProgram((run) => {
    for (const { file, args } of reports) {
      const path = join(frontend, file);
      mkdirSync(dirname(path), { recursive: true });
      writeFileSync(path, run(args));
      console.log(`Created ${file}`);
    }
  });
}

function check(reports) {
  withProgram((run) => {
    const old = reports.filter(({ file, args }) => {
      const path = join(frontend, file);
      return !existsSync(path) || !readFileSync(path).equals(run(args));
    });
    for (const { file } of old) {
      console.error(`${file} is not what LegacyScope reports now.`);
    }
    if (old.length > 0) {
      console.error('Run "npm run generate:demo" and "npm run generate:fixtures", and look at the changes.');
      process.exitCode = 1;
    } else {
      console.log(`${reports.length} reports are up to date.`);
    }
  });
}

/** Uses the generator of the integration tests in backend/tests/integration. */
function generateLarge() {
  const file = join(frontend, 'tests/generated/mass-dependency.json');
  mkdirSync(dirname(file), { recursive: true });
  rmSync(file, { force: true });
  execFileSync(go(), ['test', '-count=1', '-run', '^TestExportReport$', './tests/integration'], {
    cwd: backend,
    stdio: 'inherit',
    env: { ...process.env, LEGACYSCOPE_EXPORT: file },
  });
  if (!existsSync(file)) {
    throw new Error('The report was not created.');
  }
  console.log(`Created ${relative(frontend, file)}`);
}

const command = process.argv[2];
switch (command) {
  case 'demo':
    generate(demo);
    break;
  case 'fixtures':
    generate(fixtures);
    break;
  case 'check':
    check([...demo, ...fixtures]);
    break;
  case 'large':
    generateLarge();
    break;
  default:
    console.error('Usage: node scripts/reports.mjs demo | fixtures | check | large');
    process.exitCode = 2;
}
