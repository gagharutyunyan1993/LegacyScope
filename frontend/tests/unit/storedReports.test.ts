import { readdirSync, readFileSync } from 'node:fs';
import { crc32 } from 'node:zlib';
import { describe, expect, test } from 'vitest';
import { bytesOf, DEMO, DEMO_IMPACT, draftOf, fixture } from './helpers';

const namesIn = (directory: string) => readdirSync(new URL(`../${directory}`, import.meta.url));

/** The version of the command line, which has only one place. */
const version = /\bApplication = "([^"]+)"/.exec(readFileSync(new URL('../../../backend/internal/version/version.go', import.meta.url), 'utf8'))?.[1];

// Go is not necessary for these tests, so a new version without new reports is
// noticed at once. "npm run check:reports" compares the complete contents.
describe('after a change of the version, npm run generate:demo and generate:fixtures are necessary', () => {
  const reports = [DEMO, ...namesIn('fixtures').map((name) => `tests/fixtures/${name}`)];
  test('there are 15 reports', () => expect(reports).toHaveLength(15));
  test.each(reports)('%s has the version of the command line', (path) => expect(draftOf(path).analyzerVersion).toBe(version));

  const results: [string, string][] = [[DEMO_IMPACT, DEMO], ...namesIn('impacts').map((name): [string, string] => [`tests/impacts/${name}`, fixture(name.replace('.json', ''))])];
  test('there are 12 files with impact results', () => expect(results).toHaveLength(12));
  test.each(results)('%s belongs to %s', (path, report) => {
    const text = JSON.stringify(JSON.parse(new TextDecoder().decode(bytesOf(report))));
    expect(draftOf(path).report.crc32).toBe(crc32(text).toString(16).padStart(8, '0'));
  });
});
