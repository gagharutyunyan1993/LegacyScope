// A copy of the directories that the report scripts need, for their tests.
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { afterEach, beforeEach, expect } from 'vitest';

export const LARGE = 'frontend/tests/generated/mass-dependency.json';
export const [REPORT, RESULTS] = ['frontend/public/demo/northstar-parts.json', 'frontend/public/demo/northstar-impact.json'];

/** Creates the directories before each test. Afterwards, no temporary file may be left. */
export function useProject() {
  let root = '';
  const inside = (...path: string[]) => join(root, ...path);
  beforeEach(() => {
    root = mkdtempSync(join(tmpdir(), 'legacyscope reports Zoë Ж-')); // blanks and other letters
    for (const directory of ['temporary', 'bin', 'backend', 'frontend/scripts', 'samples/rpgle/01-basic', 'samples/rpgle/02-other']) {
      mkdirSync(inside(directory), { recursive: true });
    }
  });
  afterEach(() => {
    const left = readdirSync(inside('temporary'));
    const files = readdirSync(inside('frontend'), { recursive: true, encoding: 'utf8' });
    rmSync(root, { recursive: true, force: true, maxRetries: 10 });
    expect(left).toEqual([]);
    expect(files.filter((name) => name.endsWith('.tmp'))).toEqual([]);
  });
  return {
    inside,
    write: (path: string, text: string) => {
      mkdirSync(dirname(inside(path)), { recursive: true });
      writeFileSync(inside(path), text);
    },
    read: (path: string) => readFileSync(inside(path), 'utf8'),
    /** All files in a directory with their content. */
    list: (directory: string) => Object.fromEntries(readdirSync(inside(directory), { withFileTypes: true }).map((entry) => [entry.name, entry.isFile() ? readFileSync(inside(directory, entry.name), 'utf8') : 'no file'])),
  };
}
