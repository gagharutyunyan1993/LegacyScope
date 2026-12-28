import { readdirSync } from 'node:fs';
import { describe, expect, test } from 'vitest';
import { arrangementOf, edgeOf, locate, projectImpact, relevantView, type ImpactGraph, type ImpactView } from '../../src/graph/impact';
import { MAX_NEIGHBORHOOD, MAX_OBJECTS } from '../../src/graph/projection';
import { stepsOf, type Level } from '../../src/model/impact';
import { readImpactResults } from '../../src/model/impactResults';
import { findContradictions } from '../../src/model/references';
import { buildIndex } from '../../src/model/index';
import type { ImpactResult } from '../../src/model/schema';
import { impactOf, impactThroughColumns } from '../synthetic';
import { bytesOf, DEMO, DEMO_IMPACT, fixture, load } from './helpers';

const demo = load(DEMO);
const results = readImpactResults(demo.report, bytesOf(DEMO_IMPACT));
const ALL: ImpactView = { entityId: null, step: null, onlyPath: false, hiddenLevels: new Set() };
const LIMIT = results.get('column:CUSTOMERS.CREDIT_LIMIT')!;

const nameOf = (id: string) => id.slice(id.indexOf(':') + 1);
const arrows = ({ connections }: ImpactGraph) => connections.map(({ source, target, dependencies }) => `${nameOf(source)} > ${nameOf(target)} ${dependencies.map(({ id }) => id).join()}`).sort();
const lines = ({ ownerships }: ImpactGraph) => ownerships.map(({ owner, member, isReversed }) => (isReversed ? `${nameOf(member)} ~ ${nameOf(owner)}` : `${nameOf(owner)} ~ ${nameOf(member)}`));
const cards = ({ details }: ImpactGraph) => [...details.values()].map(({ entity, role, distance, isExtra }) => `${nameOf(entity.id)} ${role === 'affected' ? distance : role}${isExtra ? ' extra' : ''}`);

describe('the graph of CUSTOMERS.CREDIT_LIMIT', () => {
  test('contains the ten objects, eight dependencies and one ownership', () => {
    const graph = projectImpact(demo, LIMIT, ALL);
    expect(cards(graph)).toEqual([
      'CUSTOMERS.CREDIT_LIMIT target', 'CREDITCHK.LOADLIMIT 1', 'CREDITCHK 1', 'LIMITRPT 1', 'BOOKORDER 2', 'RECHECK 2', 'EDI850 3', 'NIGHTRUN 3', 'ORDENTRY 3', 'EDIIMPORT 4',
    ]);
    expect(arrows(graph)).toEqual([
      'BOOKORDER > EDI850 dep:31', 'BOOKORDER > ORDENTRY dep:59', 'CREDITCHK > BOOKORDER dep:16', 'CREDITCHK > RECHECK dep:62', 'CUSTOMERS.CREDIT_LIMIT > CREDITCHK.LOADLIMIT dep:4',
      'CUSTOMERS.CREDIT_LIMIT > LIMITRPT dep:48', 'EDI850 > EDIIMPORT dep:41', 'RECHECK > NIGHTRUN dep:56',
    ]);
    expect(lines(graph)).toEqual(['CREDITCHK.LOADLIMIT ~ CREDITCHK']);
    expect([graph.omitted, graph.part]).toEqual([0, null]);
  });

  test('can be reduced to one path', () => {
    const graph = projectImpact(demo, LIMIT, { ...ALL, entityId: 'program:EDIIMPORT', onlyPath: true });
    expect(cards(graph)).toEqual(['CUSTOMERS.CREDIT_LIMIT target', 'CREDITCHK.LOADLIMIT 1', 'CREDITCHK 1', 'BOOKORDER 2', 'EDI850 3', 'EDIIMPORT 4']);
    expect(graph.connections.flatMap(({ dependencies }) => dependencies.map(({ id }) => id))).toEqual(['dep:4', 'dep:16', 'dep:31', 'dep:41']);
  });

  test('a choice alone changes nothing', () => expect(projectImpact(demo, LIMIT, { ...ALL, entityId: 'program:EDIIMPORT', step: 2 })).toEqual(projectImpact(demo, LIMIT, ALL)));

  test('marks objects that the filter hides and a path needs', () => {
    const only = (...levels: Level[]) => ({ ...ALL, hiddenLevels: new Set(([0, 1, 2, 3, 4] as const).filter((level) => !levels.includes(level))) });
    expect(cards(projectImpact(demo, LIMIT, only(4)))).toEqual(['CUSTOMERS.CREDIT_LIMIT target', 'CREDITCHK.LOADLIMIT 1 extra', 'CREDITCHK 1 extra', 'BOOKORDER 2 extra', 'EDI850 3 extra', 'EDIIMPORT 4']);
    expect(cards(projectImpact(demo, LIMIT, only(1)))).toEqual(['CUSTOMERS.CREDIT_LIMIT target', 'CREDITCHK.LOADLIMIT 1', 'CREDITCHK 1', 'LIMITRPT 1']);
    expect(cards(projectImpact(demo, LIMIT, only()))).toEqual(['CUSTOMERS.CREDIT_LIMIT target']);
    // The chosen entity stays in the graph.
    expect(cards(projectImpact(demo, LIMIT, { ...only(), entityId: 'program:LIMITRPT' }))).toEqual(['CUSTOMERS.CREDIT_LIMIT target', 'LIMITRPT 1 extra']);
  });
});

describe('special cases', () => {
  test('the owner of the target has the distance 0', () => {
    const graph = projectImpact(demo, results.get('procedure:CREDITCHK.LOADLIMIT')!, ALL);
    expect(cards(graph).slice(0, 3)).toEqual(['CREDITCHK.LOADLIMIT target', 'CREDITCHK 0', 'BOOKORDER 1']);
    expect(lines(graph)).toEqual(['CREDITCHK.LOADLIMIT ~ CREDITCHK']);
    expect(graph.connections).toHaveLength(6);
  });

  test('columns are between their table and the code', () => {
    const graph = projectImpact(demo, results.get('table:STOCK')!, ALL);
    expect(graph.details.get('column:STOCK.AVAILABLE')).toMatchObject({ role: 'between', distance: null });
    expect(lines(graph)).toContain('STOCK ~ STOCK.AVAILABLE');
    expect(lines(graph)).not.toContain('STOCK ~ STOCK.SKU');
  });

  test('a column that no code names leads through its table', () => {
    const index = load(fixture('06-native-files-impact'));
    const graph = projectImpact(index, index.report.impact!, ALL);
    expect(cards(graph).slice(0, 2)).toEqual(['CURRATES.NOT_NAMED target', 'CURRATES between']);
    expect(lines(graph)[0]).toBe('CURRATES.NOT_NAMED ~ CURRATES');
    expect(graph.connections.flatMap(({ dependencies }) => dependencies)).toMatchObject([{ allColumns: true, target: 'table:CURRATES' }]);
  });

  test('without affected entities, the target is alone', () => expect(cards(projectImpact(demo, results.get('program:EDIIMPORT')!, ALL))).toEqual(['EDIIMPORT target']));
});

describe('the picture', () => {
  const chosen = (id: string, more: Partial<ImpactView> = {}): ImpactView => ({ ...ALL, entityId: id, ...more });

  test('stays the same if a choice needs nothing new', () => {
    expect(relevantView(demo, LIMIT, chosen('program:EDIIMPORT', { step: 3 }))).toEqual(ALL);
    expect(relevantView(demo, LIMIT, chosen('program:STOCK'))).toEqual(ALL);
    expect(relevantView(demo, LIMIT, chosen('program:EDIIMPORT', { step: 3, onlyPath: true }))).toEqual(chosen('program:EDIIMPORT', { onlyPath: true }));
    const hidden = { hiddenLevels: new Set<Level>([4]) };
    expect(relevantView(demo, LIMIT, chosen('program:EDIIMPORT', hidden))).toEqual(chosen('program:EDIIMPORT', hidden));
  });

  test('leads down if it is long and to the right if it is wide', () => {
    expect(arrangementOf(projectImpact(demo, LIMIT, ALL)).direction).toBe('down');
    expect(arrangementOf(projectImpact(demo, LIMIT, chosen('program:EDIIMPORT', { onlyPath: true }))).direction).toBe('down');
    const wide = impactOf(1, 20);
    expect(arrangementOf(projectImpact(buildIndex(wide), wide.impact!, ALL)).direction).toBe('right');
  });

  test.each<[string, Partial<ImpactView>, wanted: number]>([
    ['all distances', {}, 300],
    // Each path needs four new objects, which is one too many at the end.
    ['only the largest distances', { entityId: 'program:C00059S00000', hiddenLevels: new Set<Level>([1, 2, 3]) }, 121],
  ])('never has more than 25 objects if it is too large, and only complete paths: %s', (_, view, wanted) => {
    const report = impactOf(5, 60);
    const index = buildIndex(report);
    const { objects, details, connections, omitted, part } = projectImpact(index, report.impact!, { ...ALL, ...view });
    expect(objects.length).toBeLessThanOrEqual(25);
    expect([connections.length, part]).toEqual([objects.length - 1, null]);
    const ends = new Set(connections.map(({ target }) => target));
    expect(objects.filter(({ id }) => !ends.has(id)).map(({ id }) => id)).toEqual([report.impact!.target]);
    expect([...details.values()].filter(({ role, entity, isExtra }) => role === 'affected' && (!isExtra || entity.id === view.entityId)).length + omitted).toBe(wanted);
  });

  test('always contains the chosen object, also if it is not affected and the graph is too large', () => {
    const report = impactThroughColumns(200);
    expect(findContradictions(report)).toEqual([]);
    const index = buildIndex(report);
    const impact = report.impact!;
    const graphOf = (view: ImpactView) => projectImpact(index, impact, relevantView(index, impact, view));
    const id = 'column:T.P00199';
    expect(graphOf(ALL).details.has(id)).toBe(false);
    const graph = graphOf(chosen(id));
    expect([graph.details.get(id)?.role, graph.details.get('program:P00199')?.role, graph.objects.length]).toEqual(['between', 'affected', 25]);
    expect(graphOf(chosen('column:T.P00000'))).toEqual(graphOf(ALL));
    expect(relevantView(index, impact, chosen('column:T.P00000'))).toEqual(ALL);
    // Not if the filter hides all paths through it.
    const hidden = { hiddenLevels: new Set<Level>([1]) };
    expect(graphOf(chosen(id, hidden)).objects.map((entity) => entity.id)).toEqual(['table:T']);
  });

  test('knows the step behind a connection', () => {
    const find = (id: string, entityId: string | null) => {
      const connection = projectImpact(demo, LIMIT, ALL).connections.find(({ dependencies }) => dependencies[0]!.id === id)!;
      return locate(demo, LIMIT, connection, entityId);
    };
    expect(find('dep:31', null)).toEqual({ id: 'program:EDI850', step: 3 });
    expect(find('dep:31', 'program:EDIIMPORT')).toEqual({ id: 'program:EDIIMPORT', step: 3 });
    expect(find('dep:56', 'program:EDIIMPORT')).toEqual({ id: 'program:NIGHTRUN', step: 3 });
    expect(find('dep:4', null)).toEqual({ id: 'procedure:CREDITCHK.LOADLIMIT', step: 0 });
  });
});

test('every object of all 171 graphs that is not affected is the start of a path', () => {
  const sets = [[DEMO, DEMO_IMPACT], ...readdirSync(new URL('../impacts', import.meta.url)).map((name) => [`tests/fixtures/${name}`, `tests/impacts/${name}`])];
  let between = 0;
  for (const [report, impacts] of sets) {
    const index = load(report!);
    for (const result of readImpactResults(index.report, bytesOf(impacts!)).values()) {
      const starts = new Set(result.items.map(({ path }) => index.dependencyById.get(path[0] ?? '')?.target));
      for (const { role, entity } of projectImpact(index, result, ALL).details.values()) {
        if (role === 'between') {
          between++;
          expect(starts).toContain(entity.id);
        }
      }
    }
  }
  expect(between).toBeGreaterThan(20);
});

test('all 171 graphs contain exactly the paths of their results', () => {
  const samples = readdirSync(new URL('../impacts', import.meta.url)).map((file) => {
    const index = load(fixture(file.replace('.json', '')));
    return { index, list: [...readImpactResults(index.report, bytesOf(`tests/impacts/${file}`)).values()] };
  });
  let checked = 0;
  for (const { index, list } of [...samples, { index: demo, list: [...results.values()] }]) {
    for (const result of list) {
      const graph = projectImpact(index, result, ALL);
      const ids = graph.connections.flatMap(({ dependencies }) => dependencies.map(({ id }) => id));
      expect([...ids].sort()).toEqual([...new Set(result.items.flatMap(({ path }) => path))].sort());
      const edges = new Set([...graph.connections, ...graph.ownerships].map(({ id }) => id));
      const steps = result.items.flatMap((item) => stepsOf(index, result.target, item));
      expect(edges).toEqual(new Set(steps.map(edgeOf)));
      expect(new Set(graph.details.keys())).toEqual(new Set([result.target, ...steps.flatMap(({ from, to }) => [from, to])]));
      for (const { source, target, dependencies } of graph.connections) {
        expect(dependencies.every((dependency) => dependency.target === source && dependency.source === target)).toBe(true);
      }
      expect(result.items.every(({ entityId, distance }) => graph.details.get(entityId)?.distance === distance)).toBe(true);
      expect(graph.omitted).toBe(0);
      checked++;
    }
  }
  expect(checked).toBe(171);
});

describe('large results', () => {
  test('of the tests follow the rules of real reports', () => expect(findContradictions(impactOf(3, 40))).toEqual([]));

  const at = (id: string, more: Partial<ImpactView> = {}): ImpactView => ({ ...ALL, entityId: id, ...more });
  const parts = (steps: number, width: number) => {
    const report = impactOf(steps, width);
    return { index: buildIndex(report), result: report.impact as ImpactResult };
  };

  test('show the nearest entities and the chosen one with its path', () => {
    const { index, result } = parts(3, 400); // 400 chains with three programs each
    const graph = projectImpact(index, result, ALL);
    expect(graph.objects).toHaveLength(MAX_NEIGHBORHOOD);
    expect(graph.omitted).toBe(1200 - (MAX_NEIGHBORHOOD - 1));
    expect([...graph.details.values()].every(({ distance }) => distance === null || distance === 1)).toBe(true);
    const last = result.items.at(-1)!;
    const chosen = projectImpact(index, result, at(last.entityId));
    expect(chosen.objects.length).toBeLessThanOrEqual(MAX_NEIGHBORHOOD);
    expect(new Set(chosen.connections.flatMap(({ dependencies }) => dependencies.map(({ id }) => id)))).toEqual(new Set([...last.path, ...[...chosen.details.values()].filter(({ distance }) => distance === 1).map(({ entity }) => result.items.find(({ entityId }) => entityId === entity.id)!.path[0]!)]));
    expect(projectImpact(index, result, at(last.entityId, { onlyPath: true }))).toMatchObject({ omitted: 0, part: null, objects: { length: 4 } });
  });

  test('are complete up to the limit', () => {
    const { index, result } = parts(1, MAX_OBJECTS - 1);
    expect(projectImpact(index, result, ALL)).toMatchObject({ omitted: 0, objects: { length: MAX_OBJECTS } });
    const more = parts(1, MAX_OBJECTS);
    expect(projectImpact(more.index, more.result, ALL)).toMatchObject({ omitted: MAX_OBJECTS - (MAX_NEIGHBORHOOD - 1), objects: { length: MAX_NEIGHBORHOOD } });
  });

  test('show a part of a very long path, around the chosen step', () => {
    const { index, result } = parts(1000, 1);
    const id = result.items.at(-1)!.entityId;
    const end = projectImpact(index, result, at(id, { onlyPath: true }));
    expect([end.part, end.objects.length, end.details.has(id), end.details.has(result.target)]).toEqual([{ shown: MAX_NEIGHBORHOOD - 1, total: 1000 }, MAX_NEIGHBORHOOD, true, false]);
    const start = projectImpact(index, result, at(id, { onlyPath: true, step: 0 }));
    expect([start.details.has(result.target), start.connections.length]).toEqual([true, MAX_NEIGHBORHOOD - 1]);
    for (const step of [1, 11, 12, 13, 500, 987, 988, 999]) {
      const middle = projectImpact(index, result, at(id, { onlyPath: true, step }));
      const steps = stepsOf(index, result.target, result.items.at(-1)!);
      expect(middle.connections.map((connection) => connection.id)).toContain(edgeOf(steps[step]!));
      expect(middle.objects).toHaveLength(MAX_NEIGHBORHOOD);
    }
  });
});
