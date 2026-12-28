// Changes the version of the command line and creates all stored reports again,
// in copies of the directories that scripts/reports.mjs needs. Needs Go.
import { execFile, execFileSync, spawnSync } from 'node:child_process';
import { cpSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { crc32 } from 'node:zlib';
import { afterAll, beforeAll, expect, test } from 'vitest';

const repository = join(dirname(fileURLToPath(import.meta.url)), '../../..');
const versionFile = join(repository, 'backend/internal/version/version.go');
const source = readFileSync(versionFile, 'utf8');
const current = /\bApplication = "([^"]+)"/.exec(source)![1]!;
/** The stable version of a development version, and the other way round. */
const other = current.endsWith('-dev') ? current.slice(0, -'-dev'.length) : `${current}-dev`;

const directories = ['frontend/public/demo', 'frontend/tests/fixtures', 'frontend/tests/impacts'];
let temporary = '';
const programOf = (version: string) => join(temporary, `legacyscope-${version}.exe`);

/** The overlay replaces version.go only for the compiler, not in the repository. */
function build(version: string) {
  const [changed, overlay] = [join(temporary, `${version}.go`), join(temporary, `${version}.json`)];
  writeFileSync(changed, source.replace(`"${current}"`, `"${version}"`));
  writeFileSync(overlay, JSON.stringify({ Replace: { [versionFile]: changed } }));
  const go = [process.env.GO, 'go', 'C:\\Program Files\\Go\\bin\\go.exe'].find((candidate) => candidate && spawnSync(candidate, ['version']).status === 0);
  if (!go) {
    throw new Error('This test needs Go.');
  }
  execFileSync(go, ['build', '-overlay', overlay, '-o', programOf(version), './cmd/legacyscope'], { cwd: join(repository, 'backend'), stdio: 'inherit' });
  expect(execFileSync(programOf(version), ['--version'], { encoding: 'utf8' })).toBe(`LegacyScope ${version}\n`);
}

function copy(name: string): string {
  const root = join(temporary, name);
  for (const directory of ['frontend/scripts', 'samples/rpgle', 'demos/northstar-parts/src', ...directories]) {
    cpSync(join(repository, directory), join(root, directory), { recursive: true });
  }
  mkdirSync(join(root, 'backend'));
  return root;
}

const run = (root: string, command: string, version: string) =>
  new Promise<{ failed: boolean; stdout: string; stderr: string }>((resolve) =>
    execFile(process.execPath, [join(root, 'frontend/scripts/reports.mjs'), command], { env: { ...process.env, LEGACYSCOPE_BINARY: programOf(version) } }, (error, stdout, stderr) => resolve({ failed: error !== null, stdout, stderr })),
  );

async function generate(root: string, version: string) {
  for (const { failed, stderr } of await Promise.all([run(root, 'demo', version), run(root, 'fixtures', version)])) {
    expect([failed, stderr]).toEqual([false, '']);
  }
}

const readAll = (root: string) => new Map(directories.flatMap((directory) => readdirSync(join(root, directory)).map((name) => [`${directory}/${name}`, readFileSync(join(root, directory, name), 'utf8')] as const)));

beforeAll(() => {
  temporary = mkdtempSync(join(tmpdir(), 'legacyscope-versions-'));
  build(current);
  build(other);
}, 300_000);
afterAll(() => rmSync(temporary, { recursive: true, force: true, maxRetries: 10 }));

test(`from ${current} to ${other} and back, only versions and checksums change`, { timeout: 300_000 }, async () => {
  const old = readAll(repository);
  expect(old.size).toBe(27);
  const [unchanged, renewed] = [copy('unchanged'), copy('renewed')];

  // The old reports do not belong to the new version.
  const [rejected] = await Promise.all([run(unchanged, 'check', other), generate(renewed, other)]);
  expect(rejected.failed).toBe(true);
  expect(rejected.stderr.match(/ is not what LegacyScope reports now\./g)).toHaveLength(27);

  const created = readAll(renewed);
  expect([...created.keys()]).toEqual([...old.keys()]);
  const changes = { version: 0, checksum: 0, results: 0 };
  /** The checksum that belongs to a file of impact results, from its report. */
  const checksumOf = (reports: Map<string, string>, file: string, report: string) => {
    const directory = file.startsWith('frontend/public/') ? 'frontend/public/demo' : 'frontend/tests/fixtures';
    return crc32(JSON.stringify(JSON.parse(reports.get(`${directory}/${report}`)!))).toString(16).padStart(8, '0');
  };
  for (const [file, text] of old) {
    const { report, results } = JSON.parse(text);
    if (report === undefined) {
      const line = (version: string) => `\n  "analyzerVersion": "${version}",\n`;
      expect(text.split(line(current))).toHaveLength(2);
      expect(created.get(file)).toBe(text.replace(line(current), line(other)));
      changes.version++;
    } else {
      const start = (reports: Map<string, string>) => `{"report":{"file":"${report.file}","crc32":"${checksumOf(reports, file, report.file)}"},`;
      expect(start(created)).not.toBe(start(old));
      expect(text.startsWith(start(old))).toBe(true);
      expect(created.get(file)).toBe(start(created) + text.slice(start(old).length));
      changes.checksum++;
      changes.results += results.length;
    }
  }
  expect(changes).toEqual({ version: 15, checksum: 12, results: 171 });

  expect(await run(renewed, 'check', other)).toEqual({ failed: false, stdout: '27 files are up to date.\n', stderr: '' });
  await generate(renewed, current);
  expect(readAll(renewed)).toEqual(old);
});
