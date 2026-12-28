// Places the objects of a projection from left to right with ELK. The result
// depends only on the projection.
import type { ELK, ElkNode } from 'elkjs/lib/elk-api';
import type { Entity } from '../model/index';
import type { Connection, Diagram } from './projection';

export interface Point {
  readonly x: number;
  readonly y: number;
}

export interface Size {
  readonly width: number;
  readonly height: number;
}

/** The line of a connection around the objects between its ends. */
export interface Route {
  readonly points: readonly Point[];
  /** The center of the label, if the connection has one. */
  readonly label: Point | null;
}

export interface Layout {
  readonly positions: ReadonlyMap<string, Point>;
  readonly routes: ReadonlyMap<string, Route>;
}

export const EMPTY_LAYOUT: Layout = { positions: new Map(), routes: new Map() };

const LARGE: Size = { width: 176, height: 56 };
const SMALL: Size = { width: 164, height: 44 };

export function sizeOf(entity: Entity): Size {
  return entity.kind === 'procedure' || entity.kind === 'column' ? SMALL : LARGE;
}

export function isAmbiguous({ dependencies }: Connection): boolean {
  return dependencies.some(({ resolution }) => resolution === 'AMBIGUOUS');
}

/** A label shows the number of dependencies and marks ambiguous ones. */
export function labelOf(connection: Connection): string | null {
  const count = connection.dependencies.length;
  const mark = isAmbiguous(connection) ? '?' : '';
  return count > 1 || mark ? `${count > 1 ? count : ''}${mark}` : null;
}

const OPTIONS = {
  'elk.algorithm': 'layered',
  'elk.direction': 'RIGHT',
  'elk.edgeRouting': 'ORTHOGONAL',
  'elk.randomSeed': '1',
  'elk.spacing.nodeNode': '28',
  'elk.spacing.edgeNode': '16',
  'elk.spacing.edgeEdge': '14',
  'elk.spacing.componentComponent': '32',
  'elk.layered.spacing.nodeNodeBetweenLayers': '64',
  'elk.layered.spacing.edgeNodeBetweenLayers': '18',
  'elk.layered.spacing.edgeEdgeBetweenLayers': '10',
  // The strategy NETWORK_SIMPLEX needs more than ten times as long for dense graphs.
  'elk.layered.nodePlacement.strategy': 'BRANDES_KOEPF',
  'elk.layered.thoroughness': '20',
  'elk.aspectRatio': '1.6',
};

/** Where the arrows of a graph without cycles lead to. */
export type Direction = 'right' | 'down';

export interface Arrangement {
  readonly sizeOf: (entity: Entity) => Size;
  readonly direction: Direction;
}

const USUAL: Arrangement = { sizeOf, direction: 'right' };

export async function arrange(elk: Pick<ELK, 'layout'>, projection: Diagram, { sizeOf: sizeOfObject, direction }: Arrangement = USUAL): Promise<Layout> {
  const graph: ElkNode = {
    id: 'graph',
    layoutOptions: direction === 'right' ? OPTIONS : { ...OPTIONS, 'elk.direction': 'DOWN', 'elk.layered.spacing.nodeNodeBetweenLayers': '48' },
    children: projection.objects.map((entity) => ({ id: entity.id, ...sizeOfObject(entity) })),
    edges: [
      ...projection.connections.map(({ id, source, target }) => ({ id, sources: [source], targets: [target] })),
      ...projection.ownerships.map(({ id, owner, member, isReversed }) => ({ id, sources: [isReversed ? member : owner], targets: [isReversed ? owner : member] })),
    ],
  };
  const result = await elk.layout(graph);
  const lines = new Map(
    (result.edges ?? []).map((edge) => [
      edge.id,
      (edge.sections ?? []).flatMap(({ startPoint, bendPoints = [], endPoint }) => [startPoint, ...bendPoints, endPoint].map(({ x, y }) => ({ x, y }))),
    ]),
  );
  const boxes = (result.children ?? []).map(({ id, x = 0, y = 0, width = 0, height = 0 }) => ({ id, x, y, width, height }));
  const labels = placeLabels(projection.connections, lines, boxes);
  return {
    positions: new Map(boxes.map(({ id, x, y }) => [id, { x, y }])),
    routes: new Map([...lines].map(([id, points]) => [id, { points, label: labels.get(id) ?? null }])),
  };
}

interface Box extends Point, Size {}

/** The space of a label around its center. The style sheet uses the same size. */
export function labelBox(text: string, { x, y }: Point): Box {
  const width = 14 + 8 * text.length;
  return { x: x - width / 2, y: y - 10, width, height: 20 };
}

export function overlap(a: Box, b: Box): boolean {
  return a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;
}

const PARTS = [0.5, 0.35, 0.65, 0.2, 0.8];

/**
 * Chooses a place for each label: the middle of the longest part of its line, or
 * the next place that is free. ELK can place labels as well, but it reserves a
 * whole layer for them, which makes the graph much wider.
 */
function placeLabels(connections: readonly Connection[], lines: ReadonlyMap<string, readonly Point[]>, objects: readonly Box[]): Map<string, Point> {
  const taken: Box[] = [];
  const places = new Map<string, Point>();
  for (const connection of connections) {
    const text = labelOf(connection);
    const points = lines.get(connection.id) ?? [];
    const end = points.at(-1);
    if (text === null || !end) {
      continue;
    }
    const arrow = { x: end.x - 12, y: end.y - 6, width: 12, height: 12 };
    const candidates = points
      .slice(1)
      .map((to, i) => ({ from: points[i] ?? to, to }))
      .sort((a, b) => lengthOf(b) - lengthOf(a))
      .flatMap(({ from, to }) => PARTS.map((part) => ({ x: from.x + (to.x - from.x) * part, y: from.y + (to.y - from.y) * part })));
    const isFree = (point: Point) => {
      const box = labelBox(text, point);
      return !overlap(box, arrow) && !taken.some((other) => overlap(box, other)) && !objects.some((other) => overlap(box, other));
    };
    const place = candidates.find(isFree) ?? candidates[0] ?? end;
    taken.push(labelBox(text, place));
    places.set(connection.id, place);
  }
  return places;
}

function lengthOf({ from, to }: { from: Point; to: Point }): number {
  return Math.hypot(to.x - from.x, to.y - from.y);
}

/** Draws a line through the points, with round corners. */
export function pathThrough(points: readonly Point[], radius = 8): string {
  return points
    .map((point, i) => {
      const before = points[i - 1];
      const after = points[i + 1];
      if (!before) {
        return `M${point.x} ${point.y}`;
      }
      if (!after) {
        return `L${point.x} ${point.y}`;
      }
      const start = towards(point, before, radius);
      const end = towards(point, after, radius);
      return `L${start.x} ${start.y}Q${point.x} ${point.y} ${end.x} ${end.y}`;
    })
    .join('');
}

function towards(from: Point, to: Point, distance: number): Point {
  const length = Math.hypot(to.x - from.x, to.y - from.y);
  const part = length === 0 ? 0 : Math.min(distance, length / 2) / length;
  return { x: from.x + (to.x - from.x) * part, y: from.y + (to.y - from.y) * part };
}
