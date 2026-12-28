import { describe, expect, test } from 'vitest';
import { INITIAL_STATE, reduce, type Action, type ExplorerState } from '../../src/app/state';
import type { ReportIndex } from '../../src/model/index';
import { relationsOf } from '../../src/model/relations';
import { search } from '../../src/model/search';
import { DEMO, draftOf, fixture, load, read, type Draft } from './helpers';
import { buildIndex } from '../../src/model/index';

const demo = load(DEMO);
const names = (index: ReportIndex, query: string) => search(index, query).map((result) => (result.kind === 'entity' ? result.entity.id : result.dependency.id));

describe('search', () => {
  test('finds names in any case, the same name first', () => {
    expect(names(demo, 'creditchk')).toEqual(['program:CREDITCHK', 'procedure:CREDITCHK.LOADLIMIT']);
    expect(names(demo, ' LoadLimit ')).toEqual(['procedure:CREDITCHK.LOADLIMIT']);
    expect(names(demo, 'orders')[0]).toBe('table:ORDERS');
    // The procedure comes before all columns if both have the same rank.
    expect(names(demo, 'status').slice(0, 2)).toEqual(['column:ORDERS.STATUS', 'procedure:BOOKORDER.SAVESTATUS']);
    expect(names(demo, 'orders.rpg')).toEqual(['file:orders.rpgleinc']);
  });

  test('finds identifiers', () => {
    expect(names(demo, 'COLUMN:customers.id')).toEqual(['column:CUSTOMERS.ID']);
    expect(names(demo, 'dep:4').slice(0, 3)).toEqual(['dep:4', 'dep:40', 'dep:41']);
  });

  test('finds nothing without text', () => {
    expect(names(demo, '  ')).toEqual([]);
    expect(names(demo, 'nothing')).toEqual([]);
  });

  test('ignores the case of ASCII letters only', () => {
    const draft = draftOf(fixture('01-basic'));
    draft.tables = [{ id: 'table:ÄB', name: 'ÄB', schema: null }];
    const index = buildIndex(read(draft));
    expect(names(index, 'Äb')).toEqual(['table:ÄB']);
    expect(names(index, 'äb')).toEqual([]);
  });
});

describe('relations', () => {
  const relations = (index: ReportIndex, id: string) =>
    Object.fromEntries(relationsOf(index, index.byId.get(id)!).map(({ title, relations: list }) => [title, list.map(({ entity, dependencies }) => `${entity.name} ${dependencies.length}`)]));

  test('of a program', () =>
    expect(relations(demo, 'program:CREDITCHK')).toEqual({
      'Called by': ['BOOKORDER 1', 'RECHECK 1'],
      'Internal calls': ['LOADLIMIT 1'],
      'Tables used': ['CUSTOMERS 4'],
      Includes: ['orders.rpgleinc 1'],
    }));

  test('of a procedure', () =>
    expect(relations(demo, 'procedure:CREDITCHK.LOADLIMIT')).toEqual({ 'Called by': ['CREDITCHK 1'], 'Tables used': ['CUSTOMERS 4'] }));

  test('of a table', () => expect(relations(demo, 'table:CUSTOMERS')).toEqual({ 'Used by': ['CREDITCHK 4', 'LIMITRPT 8'] }));

  test('of a column', () => expect(Object.keys(relations(demo, 'column:CUSTOMERS.CREDIT_LIMIT'))).toEqual(['Used by']));

  test('of a copybook', () => expect(relations(demo, 'file:orders.rpgleinc')['Included by']).toContain('CREDITCHK 1'));

  test('show recursion once for each kind of entity', () => {
    const index = load(fixture('08-circular-dependencies'));
    expect(relations(index, 'procedure:REORDER.ORDERPARTS')).toEqual({ 'Called by': ['REORDER 1', 'ORDERPARTS 1'] });
    expect(relations(index, 'program:REORDER')['Internal calls']).toEqual(['ORDERPARTS 2']);
  });

  test('show uses of all columns for each column', () => {
    const draft = draftOf(DEMO);
    const use = draft.dependencies.find((d: Draft) => d.target === 'table:CUSTOMERS');
    use.allColumns = true;
    const index = buildIndex(read(draft));
    expect(relationsOf(index, index.byId.get('column:CUSTOMERS.ID')!).at(-1)).toMatchObject({ title: 'Used through all columns', relations: [{ dependencies: [{ id: use.id }] }] });
  });

  test('contain every dependency of the report', () => {
    const programs = demo.entities.filter(({ kind }) => kind === 'program' || kind === 'copybook');
    const outgoing = programs.flatMap((entity) => relationsOf(demo, entity).filter(({ title }) => !title.endsWith('by')));
    const ids = outgoing.flatMap(({ relations: list }) => list.flatMap(({ dependencies }) => dependencies.map(({ id }) => id)));
    expect(ids).toHaveLength(78);
    expect(new Set(ids).size).toBe(78);
  });
});

describe('state', () => {
  const opened = reduce(INITIAL_STATE, { type: 'open', index: demo, fileName: 'x.json' });
  const after = (...actions: Action[]): ExplorerState => actions.reduce(reduce, opened);

  test('starts with the overview, titled by the project or the file', () => {
    expect(opened.title).toBe('Northstar Parts');
    expect(opened.view.mode).toBe('overview');
    expect(reduce(INITIAL_STATE, { type: 'open', index: load(fixture('01-basic')), fileName: 'x.json' }).title).toBe('x.json');
  });

  test('another report resets the view', () =>
    expect(reduce(after({ type: 'mode', mode: 'detailed' }, { type: 'show', id: 'table:STOCK' }), { type: 'open', index: demo, fileName: '' })).toEqual(opened));

  test('shows hidden entities', () => {
    expect(after({ type: 'show', id: 'table:STOCK' }).view.mode).toBe('overview');
    const column = after({ type: 'show', id: 'column:STOCK.SKU' });
    expect(column.view.mode).toBe('detailed');
    expect(column.selection).toEqual({ kind: 'entity', id: 'column:STOCK.SKU' });
    const copybook = after({ type: 'show', id: 'file:orders.rpgleinc' });
    expect([copybook.view.mode, copybook.view.categories.has('copybook')]).toEqual(['overview', true]);
    expect(after({ type: 'category', category: 'table' }, { type: 'show', id: 'table:STOCK' }).view.categories.has('table')).toBe(true);
    expect(after({ type: 'show', id: 'table:NONE' })).toBe(opened);
  });

  test('shows the connection of a dependency', () => {
    const credit = { kind: 'connection', source: 'program:CREDITCHK', target: 'table:CUSTOMERS', dependencyId: 'dep:4' };
    expect(after({ type: 'showDependency', id: 'dep:4' })).toMatchObject({ selection: credit, center: 'program:CREDITCHK', companion: 'table:CUSTOMERS' });
    expect(after({ type: 'showDependency', id: 'dep:4' }, { type: 'show', id: 'table:STOCK' }).companion).toBeNull();
    const hidden = after({ type: 'dependencyType', dependencyType: 'READS' }, { type: 'showDependency', id: 'dep:4' });
    expect(hidden.view.types.has('READS')).toBe(true);
    const internal = demo.report.dependencies.find(({ target }) => target === 'procedure:CREDITCHK.LOADLIMIT')!;
    expect(after({ type: 'showDependency', id: internal.id })).toMatchObject({ view: { mode: 'detailed' }, selection: { target: 'procedure:CREDITCHK.LOADLIMIT' } });
  });

  test('keeps the selection in the other mode', () => {
    const select = (dependencyId: string | null): Action => ({ type: 'select', selection: { kind: 'connection', source: 'program:CREDITCHK', target: 'table:CUSTOMERS', dependencyId } });
    const detailed = after(select('dep:4'), { type: 'mode', mode: 'detailed' });
    expect(detailed.selection).toEqual({ kind: 'connection', source: 'procedure:CREDITCHK.LOADLIMIT', target: 'column:CUSTOMERS.CREDIT_LIMIT', dependencyId: 'dep:4' });
    expect(reduce(detailed, { type: 'mode', mode: 'overview' }).selection).toEqual(after(select('dep:4')).selection);
    expect(after(select(null), { type: 'mode', mode: 'detailed' }).selection).toMatchObject({ kind: 'connection', source: 'procedure:CREDITCHK.LOADLIMIT' });
    const internal = after({ type: 'mode', mode: 'detailed' }, { type: 'select', selection: { kind: 'connection', source: 'program:CREDITCHK', target: 'procedure:CREDITCHK.LOADLIMIT', dependencyId: null } }, { type: 'mode', mode: 'overview' });
    expect(internal.selection).toEqual({ kind: 'entity', id: 'program:CREDITCHK' });
  });

  test('filters change nothing else', () => {
    const changed = after({ type: 'category', category: 'copybook' }, { type: 'dependencyType', dependencyType: 'CALLS' });
    expect(changed.view.categories.has('copybook')).toBe(true);
    expect(changed.view.types.has('CALLS')).toBe(false);
    expect(changed.index).toBe(demo);
    expect(reduce(reduce(changed, { type: 'category', category: 'copybook' }), { type: 'dependencyType', dependencyType: 'CALLS' }).view).toEqual(opened.view);
  });

  test('without a report, nothing happens', () => expect(reduce(INITIAL_STATE, { type: 'steps', steps: 2 })).toBe(INITIAL_STATE));
});
