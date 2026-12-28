import { readFileSync } from 'node:fs';
import { expect, test } from 'vitest';
import { tableOfColumn } from '../../src/model/references';
import { ReportError } from '../../src/model/readReport';
import { draftOf, fixture, read } from './helpers';

// The test TestSharedColumns compares the same table with the analyzer.
const shared = JSON.parse(readFileSync(new URL('../../../backend/internal/model/testdata/columns.json', import.meta.url), 'utf8')) as Record<string, string | null>;

test('the shared table is complete', () => expect(Object.keys(shared).length).toBeGreaterThanOrEqual(70));

test.each(Object.entries(shared).map(([id, table]) => [JSON.stringify(id), id, table] as const))('the table of %s', (_, id, table) => expect(tableOfColumn(id) ?? null).toBe(table));

// Text in UTF-8 cannot contain these, but JSON can: "\ud800".
test.each(['\ud800', '\udfff', 'A\udc00\ud800B'])('half a character is no name', (name) => {
  expect(tableOfColumn(`column:T.${name}`)).toBeUndefined();
  expect(tableOfColumn(`column:${name}.C`)).toBeUndefined();
});

/** Characters that identifiers escape, as docs/data-model.md lists them. */
const isEscaped = (code: number) => code < 0x20 || code === 0x7f || '%:@.'.includes(String.fromCharCode(code));

test('every byte has one form only', () => {
  for (let code = 0; code < 256; code++) {
    const hex = code.toString(16).padStart(2, '0');
    const accepted = [hex.toUpperCase(), hex.toLowerCase(), hex[0]!.toUpperCase() + hex[1], hex[0] + hex[1]!.toUpperCase()].filter((digits) => tableOfColumn(`column:T.%${digits}`));
    expect(new Set(accepted), hex).toEqual(new Set(isEscaped(code) ? [hex.toUpperCase()] : []));
    // A dot separates names, so it must not be the last character.
    expect(tableOfColumn(`column:T.${String.fromCharCode(code)}`) !== undefined, `character ${hex}`).toBe(!isEscaped(code));
  }
});

// The answers of the command line for the project 06-native-files.
test.each<[string, boolean]>([
  ['HELLO', true],
  ['%2E', true],
  ['%25', true],
  ['%40', true],
  ['%3A', true],
  ['%2e', false],
  ['%41', false],
  ['@', false],
  ['A:B', false],
  ['%', false],
  ['%FF', false],
])('an impact analysis of the column CURRATES.%s', (name, isAccepted) => {
  const draft = draftOf(fixture('06-native-files-impact'));
  draft.impact.target = `column:CURRATES.${name}`;
  if (isAccepted) {
    expect(read(draft).impact?.target).toBe(`column:CURRATES.${name}`);
  } else {
    expect(() => read(draft)).toThrow(ReportError);
  }
});
