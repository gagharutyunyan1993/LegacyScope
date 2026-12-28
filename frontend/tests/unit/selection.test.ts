// What stays selected if the mode changes.
import { describe, expect, test } from 'vitest';
import { INITIAL_STATE, reduce, type Action, type ExplorerState, type Selection } from '../../src/app/state';
import { CATEGORIES, connectionId, MAX_NEIGHBORHOOD, neighborhood, project, type Mode, type View } from '../../src/graph/projection';
import { buildIndex, type ReportIndex } from '../../src/model/index';
import { DEPENDENCY_TYPES, type DependencyType } from '../../src/model/schema';
import { reportOf } from '../synthetic';
import { DEMO, fixture, load, read } from './helpers';

const demo = load(DEMO);
const opened = (index: ReportIndex) => reduce(INITIAL_STATE, { type: 'open', index, fileName: '' });
const after = (state: ExplorerState, ...actions: Action[]) => actions.reduce(reduce, state);
const connection = (source: string, target: string, dependencyId: string | null = null): Selection => ({ kind: 'connection', source, target, dependencyId });
const select = (selection: Selection): Action => ({ type: 'select', selection });
const without = (...types: DependencyType[]): Action[] => types.map((dependencyType) => ({ type: 'dependencyType', dependencyType }));
const DETAILED: Action = { type: 'mode', mode: 'detailed' };
const OVERVIEW: Action = { type: 'mode', mode: 'overview' };
const credit = connection('program:CREDITCHK', 'table:CUSTOMERS');

test('the first visible dependency decides, not the first one', () => {
  const state = after(opened(demo), ...without('READS'), select(credit), DETAILED);
  expect(state.selection).toEqual(connection('procedure:CREDITCHK.LOADLIMIT', 'column:CUSTOMERS.ID'));
  const shown = project(demo, state.view).connections.find(({ id }) => id === connectionId('procedure:CREDITCHK.LOADLIMIT', 'column:CUSTOMERS.ID'));
  expect(shown?.dependencies.map(({ id }) => id)).toEqual(['dep:7']);
  expect(after(state, OVERVIEW).selection).toEqual(credit);
});

test('a chosen dependency comes first if it is visible', () => {
  const chosen = connection('program:CREDITCHK', 'table:CUSTOMERS', 'dep:6');
  expect(after(opened(demo), select(chosen), DETAILED).selection).toEqual(connection('procedure:CREDITCHK.LOADLIMIT', 'table:CUSTOMERS', 'dep:6'));
  expect(after(opened(demo), select(chosen), DETAILED, OVERVIEW).selection).toEqual(chosen);
  // Otherwise another one takes its place, and nothing is pointed out.
  expect(after(opened(demo), select(chosen), ...without('READS'), DETAILED).selection).toEqual(connection('procedure:CREDITCHK.LOADLIMIT', 'column:CUSTOMERS.ID'));
});

test('hidden categories count as well', () => {
  const state = after(opened(demo), { type: 'category', category: 'column' }, select(credit), DETAILED);
  expect(state.selection).toEqual(connection('procedure:CREDITCHK.LOADLIMIT', 'table:CUSTOMERS'));
});

test('without a visible dependency, the selection stays and can be explained', () => {
  const hidden = after(opened(demo), select(credit), ...without('READS', 'REFERENCES'), DETAILED);
  expect(hidden.selection).toEqual(connection('procedure:CREDITCHK.LOADLIMIT', 'column:CUSTOMERS.CREDIT_LIMIT'));
  expect(after(hidden, OVERVIEW).selection).toEqual(credit);
  const chosen = after(opened(demo), select(connection('program:CREDITCHK', 'table:CUSTOMERS', 'dep:7')), ...without('READS', 'REFERENCES'), DETAILED);
  expect(chosen.selection).toEqual(connection('procedure:CREDITCHK.LOADLIMIT', 'column:CUSTOMERS.ID', 'dep:7'));
});

test('an internal call is no recursion', () => {
  const report = reportOf(['A'], [
    { source: 'program:A', target: 'procedure:A.P', type: 'CALLS', times: 1 },
    { source: 'program:A', target: 'program:A', type: 'CALLS', times: 1 },
  ], ['P']);
  const recursion = connection('program:A', 'program:A');
  expect(report.dependencies.map(({ target }) => target)).toEqual(['procedure:A.P', 'program:A']);
  expect(after(opened(buildIndex(read(report))), select(recursion), DETAILED).selection).toEqual(recursion);
});

describe.each([
  ['Northstar Parts', demo],
  ['05-embedded-sql', load(fixture('05-embedded-sql'))],
  ['08-circular-dependencies', load(fixture('08-circular-dependencies'))],
  ['10-ambiguous-references', load(fixture('10-ambiguous-references'))],
])('%s', (_, index) => {
  // Every connection, with every choice of types, compared with the projections.
  test.each<[Mode, Mode]>([
    ['overview', 'detailed'],
    ['detailed', 'overview'],
  ])('from %s to %s', (from, to) => {
    const everything: View = { mode: from, categories: new Set(CATEGORIES), types: new Set(DEPENDENCY_TYPES) };
    const { connections } = project(index, everything);
    const used = DEPENDENCY_TYPES.filter((type) => index.report.dependencies.some((dependency) => dependency.type === type));
    let mixed = 0;
    for (let bits = 0; bits < 2 ** used.length; bits++) {
      const view: View = { ...everything, types: new Set(used.filter((__, i) => bits & (1 << i))) };
      const shown = project(index, { ...view, mode: to });
      for (const { source, target, dependencies } of connections) {
        const visible = dependencies.filter(({ type }) => view.types.has(type));
        mixed += Number(visible.length > 0 && visible.length < dependencies.length);
        for (const dependencyId of [null, ...dependencies.map(({ id }) => id)]) {
          const { selection } = reduce({ ...opened(index), view, selection: { kind: 'connection', source, target, dependencyId } }, { type: 'mode', mode: to });
          const wanted = visible.find(({ id }) => id === dependencyId) ?? visible[0];
          if (!wanted) {
            expect(selection).not.toBeNull(); // The inspector explains it.
            continue;
          }
          const place = shown.connections.find((item) => item.dependencies.includes(wanted));
          expect(selection).toEqual(
            place ? { kind: 'connection', source: place.source, target: place.target, dependencyId: wanted.id === dependencyId ? dependencyId : null } : { kind: 'entity', id: source.replace(/^procedure:([^.]+)\..*/, 'program:$1') },
          );
        }
      }
    }
    if (index === demo) {
      expect(used).toEqual(DEPENDENCY_TYPES);
      expect(mixed).toBeGreaterThan(0);
    }
  });
});

test('a large graph still shows the selected connection', () => {
  // The program BIG uses so many columns that the neighborhood cannot show all.
  const names = Array.from({ length: 200 }, (_, i) => `C${String(i).padStart(3, '0')}`);
  const index = buildIndex(read(reportOf(['BIG', 'ZERO'], [
    ...names.map((name) => ({ source: 'program:BIG', target: `column:T.${name}`, type: 'READS' as const, times: 1 })),
    { source: 'program:ZERO', target: 'column:T.C199', type: 'UPDATES' as const, times: 1 },
  ])));
  const isShown = ({ view, center, companion, steps, selection }: ExplorerState) => {
    const shown = neighborhood(project(index, view), center ?? '', steps, MAX_NEIGHBORHOOD, companion);
    return selection?.kind === 'connection' && shown.connections.some(({ id }) => id === connectionId(selection.source, selection.target));
  };
  const last = after(opened(index), { type: 'showDependency', id: 'dep:200' });
  expect(last.selection).toEqual(connection('program:BIG', 'table:T', 'dep:200'));
  expect(isShown(after(last, DETAILED))).toBe(true);
  expect(isShown(after(last, DETAILED, OVERVIEW))).toBe(true);
  // An end that is already the center stays the center.
  const table = after(opened(index), { type: 'show', id: 'table:T' }, select(connection('program:ZERO', 'table:T')));
  expect(after(table, OVERVIEW)).toMatchObject({ center: 'table:T', companion: 'program:ZERO' });
  // The center of the picture was something else.
  const zero = after(opened(index), { type: 'show', id: 'program:BIG' }, select(connection('program:ZERO', 'table:T')), DETAILED);
  expect(zero.selection).toEqual(connection('program:ZERO', 'column:T.C199'));
  expect(isShown(zero)).toBe(true);
});
