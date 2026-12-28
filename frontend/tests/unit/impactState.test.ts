import { describe, expect, test } from 'vitest';
import { INITIAL_STATE, reduce, type Action, type ExplorerState, type ImpactResults } from '../../src/app/state';
import { projectImpact } from '../../src/graph/impact';
import { LEVELS } from '../../src/model/impact';
import { readImpactResults } from '../../src/model/impactResults';
import { buildIndex, type ReportIndex } from '../../src/model/index';
import { impactThroughColumns } from '../synthetic';
import { bytesOf, DEMO, DEMO_IMPACT, fixture, load } from './helpers';

const demo = load(DEMO);
const LIMIT = 'column:CUSTOMERS.CREDIT_LIMIT';
const BALANCE = 'column:CUSTOMERS.CURRENT_BALANCE';
const impacts: ImpactResults = { byTarget: readImpactResults(demo.report, bytesOf(DEMO_IMPACT)), initialTarget: LIMIT, problem: null };
const opened = reduce(INITIAL_STATE, { type: 'open', index: demo, fileName: 'x.json', impacts });
const run = (state: ExplorerState, ...actions: Action[]) => actions.reduce(reduce, state);
const after = (...actions: Action[]) => run(opened, ...actions);

describe('impact', () => {
  test('begins with the credit limit', () => {
    expect(opened.showsImpact).toBe(false);
    expect(after({ type: 'show', id: 'table:STOCK' }, { type: 'showImpact' })).toMatchObject({ showsImpact: true, impact: { target: LIMIT, entityId: null, onlyPath: false } });
  });

  test('keeps the state of both sides', () => {
    const graph = after({ type: 'mode', mode: 'detailed' }, { type: 'dependencyType', dependencyType: 'READS' }, { type: 'show', id: 'table:STOCK' });
    const impact = run(graph, { type: 'analyzeImpact', target: BALANCE }, { type: 'choose', id: 'program:EDIIMPORT' }, { type: 'step', step: 2, id: 'program:BOOKORDER' }, { type: 'level', level: 3 }, { type: 'onlyPath', onlyPath: true });
    expect(impact.impact).toMatchObject({ target: BALANCE, entityId: 'program:EDIIMPORT', step: 2, onlyPath: true, hiddenLevels: new Set([3]) });
    const back = run(impact, { type: 'mode', mode: 'detailed' });
    // Only the request to bring an object into sight is over.
    expect({ ...back, impact: graph.impact }).toEqual({ ...graph, reveal: null });
    expect(run(back, { type: 'showImpact' })).toEqual({ ...impact, reveal: null, impact: { ...impact.impact, reveal: null } });
    expect(run(back, { type: 'mode', mode: 'overview' }, { type: 'showImpact' }).impact).toEqual({ ...impact.impact, reveal: null });
  });

  test('another target keeps the chosen entity only if it is affected', () => {
    const chosen = after({ type: 'showImpact' }, { type: 'choose', id: 'program:EDIIMPORT', step: 0 }, { type: 'level', level: 4 }, { type: 'onlyPath', onlyPath: true });
    expect(run(chosen, { type: 'analyzeImpact', target: BALANCE }).impact).toEqual({ target: BALANCE, entityId: 'program:EDIIMPORT', step: null, onlyPath: true, hiddenLevels: new Set(), reveal: null });
    expect(run(chosen, { type: 'analyzeImpact', target: 'program:EDIIMPORT' }).impact).toMatchObject({ entityId: null, onlyPath: false });
    expect(run(chosen, { type: 'analyzeImpact', target: LIMIT })).toEqual(chosen);
  });

  test('without a choice, there is no single path', () => {
    const chosen = after({ type: 'showImpact' }, { type: 'choose', id: 'program:EDIIMPORT' }, { type: 'onlyPath', onlyPath: true });
    expect(run(chosen, { type: 'choose', id: 'program:EDI850' }).impact.onlyPath).toBe(true);
    expect(run(chosen, { type: 'choose', id: null }).impact).toMatchObject({ entityId: null, onlyPath: false });
    expect(after({ type: 'showImpact' }, { type: 'onlyPath', onlyPath: true }).impact.onlyPath).toBe(false);
  });

  describe('a single path needs an affected entity', () => {
    const singlePath = (index: ReportIndex, target: string, id: string) => {
      const { impact } = index.report;
      const start = impact ? reduce(INITIAL_STATE, { type: 'open', index, fileName: 'x.json' }) : opened;
      return run(start, { type: 'analyzeImpact', target }, { type: 'choose', id, step: 0 }, { type: 'onlyPath', onlyPath: true });
    };
    const natives = load(fixture('06-native-files-impact'));
    const columns = buildIndex(impactThroughColumns(200));

    test.each<[string, ReportIndex, target: string, entity: string, between: string]>([
      ['a column of the target table', demo, 'table:CUSTOMERS', 'program:EDIIMPORT', LIMIT],
      ['a table whose columns are all used', natives, 'column:CURRATES.NOT_NAMED', 'program:REGIONLD', 'table:CURRATES'],
      ['a column that a large graph leaves out', columns, 'table:T', 'program:P00199', 'column:T.P00199'],
    ])('%s ends it', (_, index, target, entity, between) => {
      const before = singlePath(index, target, entity);
      expect(before.impact).toMatchObject({ entityId: entity, onlyPath: true });
      const after = run(before, { type: 'choose', id: between });
      expect(after.impact).toMatchObject({ entityId: between, step: null, onlyPath: false });
      // It cannot begin again without an affected entity.
      expect(run(after, { type: 'onlyPath', onlyPath: true }).impact.onlyPath).toBe(false);
      expect(run(after, { type: 'step', step: 0, id: between }).impact.step).toBeNull();
      const { hiddenLevels } = LEVELS.reduce((state, level) => reduce(state, { type: 'level', level }), after).impact;
      expect(hiddenLevels.size).toBe(5);
      expect(LEVELS.reduce((state, level) => reduce(state, { type: 'level', level }), after).impact.entityId).toBeNull();
    });

    test.each([
      ['table', 'table:CUSTOMERS'],
      ['column', LIMIT],
      ['program', 'program:CREDITCHK'],
      ['procedure', 'procedure:CREDITCHK.LOADLIMIT'],
    ])('a %s as target and unknown objects end the choice', (_, target) => {
      const before = singlePath(demo, target, 'program:EDIIMPORT');
      expect(before.impact.onlyPath).toBe(true);
      for (const id of [target, 'program:RESERVE', 'program:MISSING']) {
        expect(run(before, { type: 'choose', id }).impact).toMatchObject({ target, entityId: null, step: null, onlyPath: false });
      }
      expect(run(before, { type: 'choose', id: 'program:BOOKORDER' }).impact).toMatchObject({ entityId: 'program:BOOKORDER', onlyPath: true });
      // The filter never ends the choice of an affected entity.
      expect(LEVELS.reduce((state, level) => reduce(state, { type: 'level', level }), before).impact).toMatchObject({ entityId: 'program:EDIIMPORT', onlyPath: true });
    });

    test('the owner at the distance 0 is affected', () =>
      expect(singlePath(demo, 'procedure:CREDITCHK.LOADLIMIT', 'program:CREDITCHK').impact).toMatchObject({ entityId: 'program:CREDITCHK', onlyPath: true }));

    // Every order of three actions on every kind of object.
    test.each(['table:CUSTOMERS', 'procedure:CREDITCHK.LOADLIMIT', 'program:CREDITCHK'])('after all sequences of actions for %s', (target) => {
      const items = impacts.byTarget.get(target)!.items.map(({ entityId }) => entityId);
      const actions: Action[] = [
        ...['program:EDIIMPORT', 'program:CREDITCHK', LIMIT, target, null].map((id): Action => ({ type: 'choose', id })),
        { type: 'onlyPath', onlyPath: true },
        { type: 'step', step: 1, id: 'program:CREDITCHK' },
        ...([0, 1, 2, 3, 4] as const).map((level): Action => ({ type: 'level', level })),
        { type: 'analyzeImpact', target: 'column:STOCK.AVAILABLE' },
        { type: 'analyzeImpact', target },
        { type: 'mode', mode: 'overview' },
        { type: 'showImpact' },
      ];
      const start = after({ type: 'analyzeImpact', target });
      let checked = 0;
      const visit = (state: ExplorerState, depth: number) => {
        const { impact } = state;
        const affected = impact.target === target ? items : impacts.byTarget.get(impact.target!)!.items.map(({ entityId }) => entityId);
        const isAffected = impact.entityId !== null && affected.includes(impact.entityId);
        if ((impact.onlyPath || impact.step !== null) && !isAffected) {
          throw new Error(`Inconsistent: ${JSON.stringify(impact)}`);
        }
        if (impact.entityId !== null && !projectImpact(demo, impacts.byTarget.get(impact.target!)!, impact).details.has(impact.entityId)) {
          throw new Error(`Not in the graph: ${JSON.stringify(impact)}`);
        }
        checked++;
        if (depth > 0) {
          actions.forEach((action) => visit(reduce(state, action), depth - 1));
        }
      };
      visit(start, 3);
      expect(checked).toBe(1 + 16 + 16 ** 2 + 16 ** 3);
    });
  });

  test('every request to show an object counts', () => {
    const chosen = after({ type: 'showImpact' }, { type: 'choose', id: 'program:EDI850', isRevealed: true });
    expect(chosen.impact.reveal).toEqual({ id: 'program:EDI850', request: 1 });
    expect(run(chosen, { type: 'choose', id: 'program:EDI850', isRevealed: true }).impact.reveal?.request).toBe(2);
    expect(run(chosen, { type: 'choose', id: 'program:LIMITRPT' }).impact.reveal).toBe(chosen.impact.reveal);
    expect(run(chosen, { type: 'step', step: 0, id: 'procedure:CREDITCHK.LOADLIMIT' }).impact).toMatchObject({ step: 0, reveal: { id: 'procedure:CREDITCHK.LOADLIMIT', request: 2 } });
  });

  test.each<Action>([{ type: 'mode', mode: 'overview' }, { type: 'mode', mode: 'detailed' }, { type: 'show', id: 'table:STOCK' }, { type: 'showDependency', id: 'dep:4' }])('ends with $type', (action) =>
    expect(after({ type: 'showImpact' }, action).showsImpact).toBe(false));

  test('of a report opens at once', () => {
    const index = load(fixture('06-native-files-impact'));
    const state = reduce(INITIAL_STATE, { type: 'open', index, fileName: 'impact.json' });
    expect(state).toMatchObject({ showsImpact: true, impact: { target: 'column:CURRATES.NOT_NAMED' } });
    expect([...state.impacts.byTarget]).toEqual([['column:CURRATES.NOT_NAMED', index.report.impact]]);
  });

  test('results of the demo project never belong to another report', () => {
    const own = run(opened, { type: 'open', index: demo, fileName: 'northstar-parts.json' });
    expect([own.impacts.byTarget.size, own.showsImpact]).toEqual([0, false]);
    // Without a result, the selected entity is the target.
    expect(run(own, { type: 'showImpact' }).impact.target).toBeNull();
    expect(run(own, { type: 'show', id: 'table:STOCK' }, { type: 'showImpact' }).impact.target).toBe('table:STOCK');
  });
});
