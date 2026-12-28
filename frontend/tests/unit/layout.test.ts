import type { ELK as Engine } from 'elkjs/lib/elk-api';
import ELK from 'elkjs/lib/elk.bundled.js';
import { expect, test } from 'vitest';
import { arrange, labelBox, labelOf, overlap, pathThrough, sizeOf } from '../../src/graph/layout';
import { CATEGORIES, DEFAULT_VIEW, project, type Connection, type Projection } from '../../src/graph/projection';
import { DEMO, fixture, load } from './helpers';

const overview = project(load(DEMO), DEFAULT_VIEW);
const detailed = (path: string) => project(load(path), { ...DEFAULT_VIEW, mode: 'detailed', categories: new Set(CATEGORIES) });

test.each<[string, Projection]>([
  ['the overview', overview],
  ['the detailed view', detailed(DEMO)],
  ['a project with recursion', detailed(fixture('08-circular-dependencies'))],
])('places every object of %s without overlaps', async (_, projection) => {
  const { positions, routes } = await arrange(new ELK(), projection);
  expect(positions.size).toBe(projection.objects.length);
  const boxes = projection.objects.map((entity) => ({ ...sizeOf(entity), ...positions.get(entity.id)! }));
  expect(boxes.flatMap((a, i) => boxes.slice(i + 1).filter((b) => overlap(a, b)))).toEqual([]);
  for (const { id } of [...projection.connections, ...projection.ownerships]) {
    expect(routes.get(id)?.points.length).toBeGreaterThanOrEqual(2);
  }
});

test('goes from left to right', async () => {
  const { positions } = await arrange(new ELK(), overview);
  for (const { source, target } of overview.connections) {
    expect(positions.get(source)!.x).toBeLessThan(positions.get(target)!.x);
  }
});

test.each<[string, Projection]>([
  ['the overview', overview],
  ['the overview with copybooks', project(load(DEMO), { ...DEFAULT_VIEW, categories: new Set(CATEGORIES) })],
  ['ambiguous references', project(load(fixture('10-ambiguous-references')), DEFAULT_VIEW)],
])('places the labels of %s without overlaps', async (_, projection) => {
  const { positions, routes } = await arrange(new ELK(), projection);
  const labels = projection.connections.flatMap((connection) => {
    const text = labelOf(connection);
    return text === null ? [] : [labelBox(text, routes.get(connection.id)!.label!)];
  });
  expect(labels.length).toBeGreaterThan(0);
  const boxes = [...labels, ...projection.objects.map((entity) => ({ ...sizeOf(entity), ...positions.get(entity.id)! }))];
  const overlaps = labels.flatMap((a, i) => boxes.slice(i + 1).filter((b) => overlap(a, b)));
  expect(overlaps).toEqual([]);
});

test('moves a label away from an arrow, another label and an object', async () => {
  const [first, second, third] = overview.connections.filter((connection) => labelOf(connection) !== null) as [Connection, Connection, Connection];
  const line = (id: string, y: number) => ({ id, sources: [], targets: [], sections: [{ id: `${id}s`, startPoint: { x: 0, y }, endPoint: { x: 200, y } }] });
  const short = { id: third.id, sources: [], targets: [], sections: [{ id: 's', startPoint: { x: 0, y: 100 }, endPoint: { x: 40, y: 100 } }] };
  const object = overview.objects[0]!;
  const engine = {
    layout: () => Promise.resolve({ id: '', children: [{ id: object.id, x: 60, y: 0, width: 20, height: 20 }], edges: [line(first.id, 0), line(second.id, 5), short] }),
  } as unknown as Engine;
  const { routes } = await arrange(engine, { ...overview, objects: [object], connections: [first, second, third] });
  expect(routes.get(first.id)?.label).toEqual({ x: 100, y: 0 });
  // Not at 100, where the first label is, and not at 70, where the object is.
  expect(routes.get(second.id)?.label).toEqual({ x: 130, y: 5 });
  // The label has a width of 30. At 20 and at 14, it would cover the arrow, which begins at 28.
  expect(routes.get(third.id)?.label).toEqual({ x: 8, y: 100 });
});

test('is the same for the same projection', async () => {
  const first = await arrange(new ELK(), detailed(DEMO));
  expect(await arrange(new ELK(), detailed(DEMO))).toEqual(first);
});

test('accepts an empty projection', async () => {
  const empty = { ...overview, objects: [], connections: [], ownerships: [] };
  expect((await arrange(new ELK(), empty)).positions.size).toBe(0);
});

test('labels show numbers and marks', () => {
  const labels = new Set(detailed(fixture('10-ambiguous-references')).connections.map(labelOf));
  expect(labels).toEqual(new Set([null, '?', '2?']));
  expect(overview.connections.map(labelOf).filter((label) => label !== null).sort()).toEqual(['10', '10', '4', '5', '5', '6', '8', '8']);
});

test('lines have round corners', () => {
  expect(pathThrough([{ x: 0, y: 0 }, { x: 20, y: 0 }, { x: 20, y: 40 }])).toBe('M0 0L12 0Q20 0 20 8L20 40');
  expect(pathThrough([{ x: 0, y: 0 }, { x: 0, y: 0 }, { x: 4, y: 0 }])).toBe('M0 0L0 0Q0 0 2 0L4 0');
});
