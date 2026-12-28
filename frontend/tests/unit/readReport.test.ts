import { readdirSync } from 'node:fs';
import { describe, expect, test } from 'vitest';
import { tableOfColumn } from '../../src/model/references';
import { readReport, ReportError } from '../../src/model/readReport';
import { bytesOf, DEMO, draftOf, fixture, read, type Draft } from './helpers';

const fixtures = readdirSync(new URL('../fixtures', import.meta.url));
const IMPACT = fixture('northstar-impact');

function errorOf(action: () => unknown): ReportError {
  try {
    action();
  } catch (error) {
    if (error instanceof ReportError) {
      return error;
    }
    throw error;
  }
  throw new Error('The report was accepted.');
}

test.each([DEMO, ...fixtures.map((name) => `tests/fixtures/${name}`)])('accepts the real report %s without changes', (path) => {
  expect(readReport(bytesOf(path))).toEqual(draftOf(path));
});

test('accepts both kinds of reports', () => {
  expect(readReport(bytesOf(DEMO)).impact).toBeNull();
  const { impact } = readReport(bytesOf(IMPACT));
  expect(impact?.target).toBe('column:CUSTOMERS.CREDIT_LIMIT');
  expect(impact?.items.length).toBeGreaterThan(0);
});

test('accepts the owner of a procedure without a path', () => {
  const { impact } = readReport(bytesOf(fixture('northstar-impact-procedure')));
  expect(impact?.items[0]).toEqual({ entityId: 'program:CREDITCHK', distance: 0, path: [] });
  expect(impact?.items.length).toBeGreaterThan(1);
});

test('accepts a real target column that no code names', () => {
  const report = readReport(bytesOf(fixture('06-native-files-impact')));
  expect(report.columns.map(({ id }) => id)).not.toContain(report.impact?.target);
  expect(report.impact?.items.length).toBeGreaterThan(0);
});

test('accepts an empty project', () => {
  const lists = ['files', 'programs', 'procedures', 'variables', 'tables', 'columns', 'dependencies', 'diagnostics'];
  const report = { schemaVersion: '1.0', analyzerVersion: '0.1.0', project: { name: null }, ...Object.fromEntries(lists.map((key) => [key, []])), impact: null };
  expect(read(report)).toEqual(report);
});

test('accepts a target column that is only part of a use of all columns', () => {
  const draft = draftOf(IMPACT);
  const { allColumns, target } = draft.dependencies.find((d: Draft) => d.target === 'table:ORDERS');
  expect({ allColumns, target }).toEqual({ allColumns: false, target: 'table:ORDERS' });
  const dependency = draft.dependencies.find((d: Draft) => d.target === 'table:ORDERS');
  dependency.allColumns = true;
  draft.impact = { target: 'column:ORDERS.NOT%2ENAMED', complete: true, items: [{ entityId: dependency.source, distance: 1, path: [dependency.id] }] };
  expect(read(draft).impact?.target).toBe('column:ORDERS.NOT%2ENAMED');
  dependency.allColumns = false;
  expect(errorOf(() => read(draft)).details).toEqual(['The target column:ORDERS.NOT%2ENAMED of the impact analysis is not in the report.']);
});

test.each([
  ['column:ORDERS.ID', 'table:ORDERS'],
  ['column:SALES.ORDERS.ID', 'table:SALES.ORDERS'],
  ['column:A%2EB.ID', 'table:A%2EB'],
  ['column:ID', undefined],
  ['column:A.B.C.D', undefined],
  ['column:.ID', undefined],
  ['table:ORDERS.ID', undefined],
])('tableOfColumn(%s) = %s', (id, table) => expect(tableOfColumn(id)).toBe(table));

describe('damaged files', () => {
  const text = (value: string) => new TextEncoder().encode(value);

  test.each<[string, Uint8Array, string]>([
    ['nothing', text(''), 'The file is not valid JSON.'],
    ['a report that is cut off', bytesOf(DEMO).slice(0, 5000), 'The file is not valid JSON.'],
    ['UTF-16', new Uint8Array([0xff, 0xfe, 0x7b, 0x00]), 'The file is not UTF-8 text.'],
    ['another value', text('[]'), 'This file is not a LegacyScope report.'],
    ['null', text('null'), 'This file is not a LegacyScope report.'],
    ['another object', text('{"name":"x"}'), 'This file is not a LegacyScope report.'],
    ['another version', text('{"schemaVersion":"2.0"}'), 'Reports of the version 2.0 are not supported.'],
    ['a version that is no text', text('{"schemaVersion":1}'), 'Reports of the version unknown are not supported.'],
  ])('rejects %s', (_, bytes, message) => expect(errorOf(() => readReport(bytes)).message).toBe(message));
});

describe('damaged formats', () => {
  test.each<[string, (draft: Draft) => void, string]>([
    ['a missing list', (d) => delete d.tables, 'tables: '],
    ['a missing field', (d) => delete d.dependencies[3].allColumns, 'dependencies[3].allColumns: '],
    ['an unknown field', (d) => (d.programs[0].extra = 1), 'programs[0]: '],
    ['an unknown type of dependency', (d) => (d.dependencies[0].type = 'USES'), 'dependencies[0].type: '],
    ['a text instead of a number', (d) => (d.dependencies[0].evidence.startLine = '4'), 'dependencies[0].evidence.startLine: '],
    ['a line zero', (d) => (d.dependencies[0].evidence.startLine = 0), 'dependencies[0].evidence.startLine: '],
    ['a dependency without evidence', (d) => (d.dependencies[0].evidence = null), 'dependencies[0].evidence: '],
  ])('rejects %s', (_, change, detail) => {
    const draft = draftOf(DEMO);
    change(draft);
    const error = errorOf(() => read(draft));
    expect(error.message).toBe('The report does not have the expected format.');
    expect(error.details).toHaveLength(1);
    expect(error.details[0]).toContain(detail);
  });
});

describe('contradictions', () => {
  const byId = (list: Draft[], id: string): Draft => list.find((entity) => entity.id === id);
  const credit = 'program:CREDITCHK';
  const loadLimit = 'procedure:CREDITCHK.LOADLIMIT';

  test.each<[string, (draft: Draft) => void, string]>([
    ['two equal identifiers', (d) => d.tables.push(d.tables[0]), 'is used twice'],
    ['equal identifiers of dependencies', (d) => (d.dependencies[1].id = 'dep:1'), 'The identifier dep:1 is used twice.'],
    ['an unknown source', (d) => (d.dependencies[0].source = 'program:NONE'), 'The source program:NONE of dep:1 is not in the report.'],
    ['an unknown target', (d) => (d.dependencies[0].target = 'program:NONE'), 'The target program:NONE of dep:1 is not in the report.'],
    ['a table as a source', (d) => (d.dependencies[0].source = 'table:STOCK'), 'it contains no analyzed code'],
    ['a call of a table', (d) => (d.dependencies.find((x: Draft) => x.type === 'CALLS').target = 'table:STOCK'), 'which has the type CALLS'],
    ['a deleted column', (d) => (byId(d.dependencies, 'dep:4').type = 'DELETES'), 'cannot be the target of dep:4, which has the type DELETES'],
    ['all columns of a column', (d) => (byId(d.dependencies, 'dep:4').allColumns = true), 'dep:4 uses all columns'],
    ['an included program source', (d) => (d.dependencies.find((x: Draft) => x.type === 'INCLUDES').target = 'file:CREDITCHK.sqlrpgle'), 'type INCLUDES'],
    ['evidence in an unknown file', (d) => (byId(d.dependencies, 'dep:4').evidence.file = 'none.rpgle'), 'refers to the file none.rpgle'],
    ['evidence in another file', (d) => (byId(d.dependencies, 'dep:4').evidence.file = 'orders.rpgleinc'), 'dep:4 refers to orders.rpgleinc, but its code is in CREDITCHK'],
    ['evidence that ends before its start', (d) => (byId(d.dependencies, 'dep:4').evidence.endLine = 1), 'dep:4 ends in line 1'],
    ['a procedure of an unknown program', (d) => (byId(d.procedures, loadLimit).ownerId = 'program:NONE'), 'which is no program or copybook'],
    ['a procedure of a table', (d) => (byId(d.procedures, loadLimit).ownerId = 'table:STOCK'), 'which is no program or copybook'],
    ['a procedure without an owner', (d) => (byId(d.procedures, loadLimit).ownerId = null), 'must have either an owner'],
    ['a column of an unknown table', (d) => (d.columns[0].tableId = 'table:NONE'), 'which is no table of the report'],
    ['a program without a file', (d) => (byId(d.programs, credit).fileId = null), 'must have either a file'],
    ['a program with an unknown file', (d) => (byId(d.programs, credit).fileId = 'file:NONE'), 'refers to the unknown file file:NONE'],
    ['a variable of a table', (d) => (d.variables[0].ownerId = 'table:STOCK'), 'which cannot own variables'],
    ['a variable of itself', (d) => (d.variables[0].ownerId = d.variables[0].id), 'which cannot own variables'],
    ['an unknown target of the impact analysis', (d) => (d.impact.target = 'table:NONE'), 'The target table:NONE of the impact analysis'],
    ['an unknown affected entity', (d) => (d.impact.items[0].entityId = 'program:NONE'), 'The affected entity program:NONE'],
    ['the same affected entity twice', (d) => d.impact.items.push(d.impact.items[0]), 'is affected twice'],
    ['an unknown dependency in a path', (d) => (d.impact.items[0].path[0] = 'dep:999'), 'contains the unknown dependency dep:999'],
    ['a wrong distance', (d) => (d.impact.items[0].distance = 7), 'has the distance 7'],
    ['a path of another entity', (d) => (d.impact.items.at(-1).path = d.impact.items[0].path), 'has the distance'],
    ['a wrong completeness', (d) => (d.impact.complete = false), 'The completeness of the impact analysis'],
  ])('rejects %s', (_, change, detail) => {
    const draft = draftOf(IMPACT);
    change(draft);
    const error = errorOf(() => read(draft));
    expect(error.message).toBe('The report contradicts itself.');
    expect(error.details.join('\n')).toContain(detail);
  });

  test('rejects a path that leads to another entity', () => {
    const draft = draftOf(IMPACT);
    const [first, ...others] = draft.impact.items.filter((item: Draft) => item.distance === 1);
    const second = others.find((item: Draft) => item.path[0] !== first.path[0]);
    [first.path, second.path] = [second.path, first.path];
    expect(errorOf(() => read(draft)).details.join()).toContain(`The path to ${first.entityId} ends at `);
  });

  test('rejects an empty path of an entity that does not own the target', () => {
    const draft = draftOf(IMPACT);
    const [item] = draft.impact.items;
    Object.assign(item, { distance: 0, path: [] });
    expect(errorOf(() => read(draft)).details).toEqual([`The path to ${item.entityId} is empty.`]);
  });

  test('rejects equal identifiers of diagnostics', () => {
    const draft = draftOf(fixture('03-program-calls'));
    draft.diagnostics[1].id = draft.diagnostics[0].id;
    expect(errorOf(() => read(draft)).details).toEqual([`The identifier ${draft.diagnostics[0].id} is used twice.`]);
  });

  test('rejects a diagnostic of an unknown file', () => {
    const draft = draftOf(fixture('11-order-demo'));
    draft.diagnostics[0].fileId = 'file:NONE';
    expect(errorOf(() => read(draft)).details.join()).toContain('refers to the unknown file file:NONE');
  });

  test('rejects a path that begins at the table of a column without the use of all columns', () => {
    const draft = draftOf(IMPACT);
    const [item] = draft.impact.items;
    const other = draft.dependencies.find((d: Draft) => d.source === draft.dependencies.find((x: Draft) => x.id === item.path[0]).source && d.target === 'table:CUSTOMERS');
    item.path = [other.id];
    expect(errorOf(() => read(draft)).details).toEqual([`The path to ${item.entityId} is interrupted at ${other.id}.`]);
  });

  test('rejects a path that is interrupted', () => {
    const draft = draftOf(IMPACT);
    const item = draft.impact.items.find((x: Draft) => x.distance > 1);
    item.path.reverse();
    expect(errorOf(() => read(draft)).details.join()).toMatch(/The path to .* is interrupted/);
  });
});
