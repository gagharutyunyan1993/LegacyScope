// Runs the commands of the page with a real Bash and the real command line. The
// tests are skipped if one of them is missing. LEGACYSCOPE_BINARY can name a
// compiled program instead of Go, as for scripts/reports.mjs.
import { execFileSync, spawnSync } from 'node:child_process';
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterAll, beforeAll, describe, expect, test } from 'vitest';
import { impactCommand } from '../../src/model/command';
import { PROCESS_LIMIT, run as start, TEST_LIMIT } from './processes';

const isWindows = process.platform === 'win32';
const succeeds = (program: string, ...args: string[]) => spawnSync(program, args, { stdio: 'ignore' }).status === 0;

/** On Windows, "bash" can be the one of WSL, which sees other files. */
function findBash(): string | null {
  if (!isWindows) {
    return succeeds('bash', '--version') ? 'bash' : null;
  }
  const git = spawnSync('git', ['--exec-path'], { encoding: 'utf8' }).stdout?.trim();
  const bash = git ? join(git, '../../../bin/bash.exe') : '';
  return existsSync(bash) ? bash : null;
}

function findGo(): string | null {
  return [process.env.GO, 'go', 'C:\\Program Files\\Go\\bin\\go.exe'].find((go) => go && succeeds(go, 'version')) ?? null;
}

const bash = findBash();
const go = process.env.LEGACYSCOPE_BINARY ? null : findGo();
const isPossible = bash !== null && (go !== null || process.env.LEGACYSCOPE_BINARY !== undefined);

describe.skipIf(!isPossible)('the command for Bash', { timeout: TEST_LIMIT }, () => {
  let root = '';
  let home = '';
  let work = '';
  beforeAll(() => {
    root = mkdtempSync(join(tmpdir(), 'legacyscope-command-'));
    [home, work] = [join(root, 'home'), join(root, 'work')];
    // Each directory has a program of its own, so the report says which one was read.
    for (const [directory, program] of [[home, 'HOME'], [join(home, 'my code'), 'CODE'], [join(work, '~user'), 'USER'], [join(work, 'project'), 'PROJECT']] as const) {
      mkdirSync(directory, { recursive: true });
      writeFileSync(join(directory, `${program}.rpgle`), '**FREE\n*inlr = *on;\nreturn;\n');
    }
    const program = join(work, isWindows ? 'legacyscope.exe' : 'legacyscope');
    if (go) {
      const backend = join(dirname(fileURLToPath(import.meta.url)), '../../../backend');
      execFileSync(go, ['build', '-o', program, './cmd/legacyscope'], { cwd: backend, stdio: 'inherit', timeout: PROCESS_LIMIT });
    } else {
      copyFileSync(process.env.LEGACYSCOPE_BINARY!, program);
    }
  }, TEST_LIMIT);
  afterAll(() => root && rmSync(root, { recursive: true, force: true, maxRetries: 5 }));

  /** Runs exactly the text that the page shows, and returns the name and the programs of the report. */
  async function run(directory: string, projectName: string, program: string) {
    const output = join(work, 'impact.json');
    rmSync(output, { force: true });
    const command = impactCommand('bash', { directory, projectName, target: `program:${program}` });
    const { status, stderr } = await start(bash!, ['-c', `PATH="$PWD:$PATH"\n${command}`], { cwd: work, env: { ...process.env, HOME: home } });
    expect(status, stderr).toBe(0);
    const { project, programs, impact } = JSON.parse(readFileSync(output, 'utf8'));
    return { name: project.name, programs: programs.map(({ name }: { name: string }) => name), target: impact.target };
  }

  test.each(['~', '~/', '~/Northstar', '~/Northstar Parts', '~user', 'Northstar Parts', "It's Northstar", '--Northstar', '$HOME', '$(touch made) `touch made`; touch made', '"a" \\ * ! & | <b> %PATH%'])('keeps the name %s', async (name) => {
    expect(await run('./project', name, 'PROJECT')).toEqual({ name, programs: ['PROJECT'], target: 'program:PROJECT' });
    expect(readdirSync(work)).not.toContain('made');
  });

  test.each([
    ['~', 'HOME'],
    ['~/', 'HOME'],
    ['~/my code', 'CODE'],
    ['~user', 'USER'],
  ])('finds the directory %s', async (directory, program) => {
    const { programs } = await run(directory, '~', program);
    expect(programs).toContain(program);
    expect(programs).not.toContain('PROJECT');
  });
});
