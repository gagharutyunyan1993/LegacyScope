import { describe, expect, test } from 'vitest';
import { buildIndex } from '../../src/model/index';
import { CATEGORIES, connectionId, DEFAULT_VIEW, dependenciesBetween, isTooLarge, mostConnected, neighborhood, project, restrict, type Mode, type Projection, type View } from '../../src/graph/projection';
import type { DependencyType } from '../../src/model/schema';
import { DEMO, draftOf, fixture, load, read, type Draft } from './helpers';

const view = (mode: Mode, copybooks: boolean, types: readonly DependencyType[] = [...DEFAULT_VIEW.types]): View => ({
  mode,
  categories: new Set(CATEGORIES.filter((category) => copybooks || category !== 'copybook')),
  types: new Set(types),
});

const grouped = (projection: Projection) => projection.connections.flatMap(({ dependencies }) => dependencies);
const internal = (projection: Projection) => [...projection.internal.values()].flat();
const groups = (projection: Projection) =>
  Object.fromEntries(projection.connections.map(({ source, target, dependencies }) => [`${source.split(':')[1]} ${target.split(':')[1]}`, dependencies.length]));
const connection = (projection: Projection, source: string, target: string) => projection.connections.find(({ id }) => id === connectionId(source, target));

/** Freezes everything, so any change is an error. */
function freeze<T>(value: T): T {
  if (typeof value === 'object' && value !== null && !Object.isFrozen(value)) {
    Object.freeze(value);
    Object.values(value).forEach(freeze);
  }
  return value;
}

describe('Northstar Parts', () => {
  const index = load(DEMO);

  test.each<[Mode, boolean, number, number]>([
    ['overview', false, 15, 16],
    ['overview', true, 17, 25],
    ['detailed', false, 42, 62],
    ['detailed', true, 44, 71],
  ])('%s, copybooks: %s has %i objects and %i connections', (mode, copybooks, objects, connections) => {
    const projection = project(index, view(mode, copybooks));
    expect(projection.objects).toHaveLength(objects);
    expect(projection.connections).toHaveLength(connections);
  });

  test('groups the dependencies between two objects', () => {
    const counts = groups(project(index, DEFAULT_VIEW));
    expect(counts).toMatchObject({
      'BOOKORDER ORDERS': 10,
      'CREDITCHK CUSTOMERS': 4,
      'EDI850 EDI_STAGE': 10,
      'RECHECK ORDER_HOLDS': 8,
      'RECHECK ORDERS': 6,
      'HOLDORDER ORDER_HOLDS': 5,
      'LIMITRPT CUSTOMERS': 8,
      'RESERVE STOCK': 5,
    });
    const programs = new Set(index.report.programs.map(({ name }) => name));
    expect(Object.keys(counts).filter((key) => key.split(' ').every((name) => programs.has(name)))).toHaveLength(8);
  });

  test('keeps internal calls inside of their program', () => {
    const projection = project(index, DEFAULT_VIEW);
    expect(projection.connections.filter(({ source, target }) => source === target)).toEqual([]);
    expect([...projection.internal.keys()].sort()).toEqual(['BOOKORDER', 'CREDITCHK', 'EDI850', 'ORDENTRY', 'RECHECK'].map((name) => `program:${name}`));
    expect(internal(projection).map(({ type }) => type)).toEqual(Array(5).fill('CALLS'));
  });

  test.each<[Mode, number]>([['overview', 5], ['detailed', 0]])('%s loses none of the 78 dependencies', (mode, inside) => {
    const projection = project(index, view(mode, true));
    expect(internal(projection)).toHaveLength(inside);
    const all = [...grouped(projection), ...internal(projection)];
    expect(all).toHaveLength(78);
    expect(new Set(all)).toEqual(new Set(index.report.dependencies));
  });

  test('keeps the evidence of a group', () => {
    const { dependencies } = connection(project(index, DEFAULT_VIEW), 'program:CREDITCHK', 'table:CUSTOMERS') ?? { dependencies: [] };
    expect(dependencies).toHaveLength(4);
    expect(dependencies.find(({ id }) => id === 'dep:4')).toMatchObject({
      source: 'procedure:CREDITCHK.LOADLIMIT',
      target: 'column:CUSTOMERS.CREDIT_LIMIT',
      type: 'READS',
      evidence: { startLine: 45, endLine: 49 },
    });
  });

  test('shows ownership apart from dependencies', () => {
    const { ownerships } = project(index, view('detailed', false));
    expect(ownerships).toHaveLength(5 + 22);
    expect(ownerships).toContainEqual({ id: 'owns column:STOCK.AVAILABLE', owner: 'table:STOCK', member: 'column:STOCK.AVAILABLE' });
    expect(project(index, DEFAULT_VIEW).ownerships).toEqual([]);
    // Without an object for the owner, there is nothing to connect.
    expect(project(index, { ...view('detailed', false), categories: new Set(['procedure', 'table']) }).ownerships).toEqual([]);
  });

  test('chooses dependencies before it groups them', () => {
    const projection = project(index, view('overview', false, ['UPDATES']));
    expect(grouped(projection).every(({ type }) => type === 'UPDATES')).toBe(true);
    expect(grouped(projection)).toHaveLength(6);
    expect(projection.objects).toHaveLength(15);
    expect(project(index, view('detailed', true, [])).connections).toEqual([]);
  });

  test('hides categories with their dependencies', () => {
    const projection = project(index, { ...view('detailed', false), categories: new Set(['program']) });
    expect(projection.objects).toHaveLength(10);
    expect(projection.connections).toHaveLength(8);
    expect(projection.hiddenObjects).toBe(34);
  });

  test('is the same for the same report, in any order of its entities', () => {
    const draft = draftOf(DEMO);
    for (const list of ['files', 'programs', 'procedures', 'variables', 'tables', 'columns']) {
      draft[list].reverse();
    }
    for (const mode of ['overview', 'detailed'] as const) {
      expect(project(buildIndex(read(draft)), view(mode, true))).toEqual(project(index, view(mode, true)));
    }
  });

  test('does not change the report', () => {
    const frozen = freeze(read(draftOf(DEMO)));
    const projection = project(buildIndex(frozen), view('detailed', true));
    neighborhood(projection, 'table:ORDERS', 2);
    expect(frozen).toEqual(draftOf(DEMO));
  });
});

test.each<[string, number, number, number]>([
  ['01-basic', 1, 0, 0],
  ['03-program-calls', 6, 5, 6],
  ['04-copybooks', 14, 11, 11],
  ['05-embedded-sql', 25, 23, 34],
  ['06-native-files', 14, 11, 12],
  ['08-circular-dependencies', 6, 8, 8],
  ['10-ambiguous-references', 21, 17, 18],
  ['11-order-demo', 7, 6, 6],
])('%s has %i objects, %i connections and %i dependencies', (name, objects, connections, dependencies) => {
  const projection = project(load(fixture(name)), view('detailed', true));
  expect([projection.objects.length, projection.connections.length, grouped(projection).length]).toEqual([objects, connections, dependencies]);
});

describe('recursion', () => {
  const index = load(fixture('08-circular-dependencies'));

  test('is a connection of a procedure with itself', () => {
    const own = connection(project(index, view('detailed', false)), 'procedure:REORDER.ORDERPARTS', 'procedure:REORDER.ORDERPARTS');
    expect(own?.dependencies.map(({ id }) => id)).toEqual(['dep:3']);
  });

  test('of a procedure does not make its program recursive', () => {
    const projection = project(index, DEFAULT_VIEW);
    expect(connection(projection, 'program:REORDER', 'program:REORDER')).toBeUndefined();
    expect(projection.internal.get('program:REORDER')?.map(({ id }) => id)).toEqual(['dep:3', 'dep:6']);
  });

  test('of a program stays visible, apart from internal calls', () => {
    const draft = draftOf(fixture('08-circular-dependencies'));
    draft.dependencies.find((d: Draft) => d.id === 'dep:7').target = 'program:REORDER';
    const projection = project(buildIndex(read(draft)), DEFAULT_VIEW);
    expect(connection(projection, 'program:REORDER', 'program:REORDER')?.dependencies.map(({ id }) => id)).toEqual(['dep:7']);
    expect(projection.internal.get('program:REORDER')).toHaveLength(2);
  });
});

test('external entities have their own category', () => {
  const index = load(fixture('03-program-calls'));
  const external = index.entities.filter(({ category }) => category === 'external').map(({ id }) => id);
  expect(external).toEqual(['program:LEDGER', 'program:STOCKRSV']);
  const without = project(index, { ...DEFAULT_VIEW, categories: new Set(['program', 'procedure']) });
  expect(without.objects.map(({ id }) => id)).not.toContain('program:LEDGER');
  // An external procedure has no owner, so it is an object in both modes.
  const procedures = project(load(fixture('02-procedures')), DEFAULT_VIEW).objects;
  expect(procedures).toContainEqual(expect.objectContaining({ id: 'procedure:sendInvoiceMail', category: 'external', ownerId: null }));
});

test('ambiguous dependencies stay ambiguous', () => {
  const all = grouped(project(load(fixture('10-ambiguous-references')), view('detailed', true)));
  expect(all.filter(({ resolution }) => resolution === 'AMBIGUOUS')).toHaveLength(10);
});

test('uses of all columns are kept', () => {
  for (const mode of ['overview', 'detailed'] as const) {
    const all = grouped(project(load(fixture('06-native-files')), view(mode, true)));
    expect(all.filter(({ allColumns }) => allColumns)).toHaveLength(11);
  }
});

test('procedures of a copybook are a part of it', () => {
  const draft = draftOf(fixture('04-copybooks'));
  const copybook = draft.files.find((file: Draft) => file.role === 'COPYBOOK');
  draft.procedures.push({ id: 'procedure:X', name: 'X', external: false, ownerId: copybook.id, externalName: null, location: { file: copybook.path, startLine: 1, endLine: 2 } });
  const index = buildIndex(read(draft));
  expect(project(index, view('overview', true)).objects.map(({ id }) => id)).not.toContain('procedure:X');
  expect(project(index, view('detailed', true)).objects.map(({ id }) => id)).toContain('procedure:X');
  expect(index.byId.get('procedure:X')?.file?.id).toBe(copybook.id);
});

test('an empty project has no objects', () => {
  const draft = draftOf(fixture('01-basic'));
  for (const list of ['files', 'programs', 'procedures', 'variables', 'tables', 'columns', 'dependencies', 'diagnostics']) {
    draft[list] = [];
  }
  const projection = project(buildIndex(read(draft)), DEFAULT_VIEW);
  expect(projection).toMatchObject({ objects: [], connections: [], ownerships: [], hiddenObjects: 0 });
  expect(mostConnected(projection)).toBeNull();
});

test('dependenciesBetween returns what a connection contains, without filters', () => {
  for (const path of [DEMO, fixture('08-circular-dependencies'), fixture('10-ambiguous-references')]) {
    const index = load(path);
    for (const mode of ['overview', 'detailed'] as const) {
      const { connections } = project(index, view(mode, true));
      expect(connections.length).toBeGreaterThan(0);
      for (const { source, target, dependencies } of connections) {
        expect(dependenciesBetween(index, source, target, mode)).toEqual(dependencies);
      }
    }
  }
  expect(dependenciesBetween(load(DEMO), 'program:CREDITCHK', 'program:CREDITCHK', 'overview')).toEqual([]);
});

describe('index', () => {
  test('columns show the schema of their table', () => {
    const index = load(fixture('05-embedded-sql'));
    const schemas = new Map(index.report.tables.map(({ id, name, schema }) => [id, schema === null ? name : `${schema}.${name}`]));
    expect([...schemas.values()].some((name) => name.includes('.'))).toBe(true);
    for (const { kind, ownerId, context } of index.entities) {
      if (kind === 'column') {
        expect(context).toBe(schemas.get(ownerId!));
      }
    }
  });

  test('subfields belong to the scope of their structure', () => {
    const index = load(fixture('02-procedures'));
    const total = [...index.variables.values()].flat().length;
    expect(total).toBe(index.report.variables.length);
    for (const owner of index.variables.keys()) {
      expect(owner).toMatch(/^(program|procedure|file):/);
    }
  });

  test('programs with the same name show their paths', () => {
    const index = load(fixture('10-ambiguous-references'));
    const contexts = index.entities.filter(({ kind, context }) => kind === 'program' && context !== null).map(({ name, context }) => [name, context]);
    expect(contexts.length).toBeGreaterThan(1);
    expect(new Set(contexts.map(([, context]) => context)).size).toBe(contexts.length);
  });
});

describe('neighborhood', () => {
  const projection = project(load(DEMO), DEFAULT_VIEW);
  const names = (part: Projection) => part.objects.map(({ name }) => name);

  test('has the objects within the given number of steps, in both directions', () => {
    const near = neighborhood(projection, 'table:CUSTOMERS', 1);
    expect(names(near)).toEqual(['CREDITCHK', 'LIMITRPT', 'CUSTOMERS']);
    expect(near.connections).toHaveLength(2);
    expect(near.hiddenObjects).toBe(12 + 2);
    expect(near.omittedNeighbors).toBe(0);
    expect(names(neighborhood(projection, 'table:CUSTOMERS', 2))).toEqual(expect.arrayContaining(['BOOKORDER', 'RECHECK']));
  });

  test('says how many neighbors it leaves out', () => {
    const near = neighborhood(projection, 'program:BOOKORDER', 1, 3);
    expect(near.objects).toHaveLength(3);
    expect(names(near)).toContain('BOOKORDER');
    expect(near.omittedNeighbors).toBeGreaterThan(0);
    expect(near.hiddenObjects).toBe(12 + 2);
  });

  test('keeps the other end of a dependency, even if there are too many neighbors', () => {
    const usual = names(neighborhood(projection, 'program:BOOKORDER', 1, 3));
    expect(usual).not.toContain('ORDERS');
    const near = neighborhood(projection, 'program:BOOKORDER', 1, 3, 'table:ORDERS');
    expect(names(near)).toHaveLength(3);
    expect(names(near)).toEqual(expect.arrayContaining(['BOOKORDER', 'ORDERS']));
  });

  test('of an unknown object is empty', () => expect(neighborhood(projection, 'program:NONE', 2).objects).toEqual([]));
});

describe('restrict', () => {
  const index = load(DEMO);
  const projection = project(index, { ...DEFAULT_VIEW, mode: 'detailed', types: new Set<DependencyType>(['READS']) });

  test('keeps the chosen objects and everything between them', () => {
    const part = restrict(projection, (id) => /CREDITCHK|CUSTOMERS/.test(id));
    expect(part.objects.map(({ id }) => id)).toEqual(projection.objects.map(({ id }) => id).filter((id) => /CREDITCHK|CUSTOMERS/.test(id)));
    expect(part.connections.map(({ source, target }) => [source, target])).toEqual([
      ['procedure:CREDITCHK.LOADLIMIT', 'column:CUSTOMERS.CREDIT_LIMIT'],
      ['procedure:CREDITCHK.LOADLIMIT', 'column:CUSTOMERS.CURRENT_BALANCE'],
      // The column ID is only referenced.
      ['procedure:CREDITCHK.LOADLIMIT', 'table:CUSTOMERS'],
    ]);
    expect(part.ownerships.every(({ owner }) => /CREDITCHK|CUSTOMERS/.test(owner))).toBe(true);
    expect(part.objects.length + part.hiddenObjects).toBe(projection.objects.length + projection.hiddenObjects);
  });

  test('changes nothing if all objects are chosen, and keeps nothing without them', () => {
    expect(restrict(projection, () => true)).toEqual(projection);
    expect(restrict(projection, () => false)).toMatchObject({ objects: [], connections: [], ownerships: [] });
  });
});

describe('isTooLarge', () => {
  const entity = load(DEMO).entities[0]!;
  const graph = (objects: number, connections: number): Projection => ({
    objects: Array(objects).fill(entity),
    connections: Array(connections).fill({ id: '', source: '', target: '', dependencies: [] }),
    ownerships: [],
    internal: new Map(),
    hiddenObjects: 0,
  });
  test.each([[150, 400, false], [151, 0, true], [2, 401, true]])('%i objects and %i connections: %s', (objects, connections, expected) =>
    expect(isTooLarge(graph(objects, connections))).toBe(expected));
});
