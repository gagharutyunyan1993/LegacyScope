import { describe, expect, test } from 'vitest';
import { INITIAL_STATE, reduce, type Action, type ExplorerState, type ImpactResults } from '../../src/app/state';
import { readImpactResults } from '../../src/model/impactResults';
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

  test('every request to show an object counts', () => {
    const chosen = after({ type: 'choose', id: 'program:EDI850', isRevealed: true });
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
