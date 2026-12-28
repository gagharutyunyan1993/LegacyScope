// Turns a report into the objects and connections of a view. The rules are
// described in docs/graph-projection.md. Nothing here changes the report.
import { compare, type Category, type Entity, type ReportIndex } from '../model/index';
import { DEPENDENCY_TYPES, type Dependency, type DependencyType } from '../model/schema';

/**
 * overview: procedures are a part of their program, columns of their table.
 * detailed: every entity is an object of its own.
 */
export type Mode = 'overview' | 'detailed';

export interface View {
  readonly mode: Mode;
  readonly categories: ReadonlySet<Category>;
  readonly types: ReadonlySet<DependencyType>;
}

export const CATEGORIES: readonly Category[] = ['program', 'procedure', 'table', 'column', 'copybook', 'external'];

export const DEFAULT_VIEW: View = {
  mode: 'overview',
  categories: new Set(CATEGORIES.filter((category) => category !== 'copybook')),
  types: new Set(DEPENDENCY_TYPES),
};

/** All dependencies from one object to another. */
export interface Connection {
  readonly id: string;
  readonly source: string;
  readonly target: string;
  /** Never empty, in the order of the report. */
  readonly dependencies: readonly Dependency[];
}

/** A procedure of a program or a column of a table. This is no dependency. */
export interface Ownership {
  readonly id: string;
  readonly owner: string;
  readonly member: string;
  /** Whether the line leads from the member to its owner, as a change can do. */
  readonly isReversed?: boolean;
}

/** What can be arranged and drawn. */
export interface Diagram {
  readonly objects: readonly Entity[];
  readonly connections: readonly Connection[];
  readonly ownerships: readonly Ownership[];
}

export interface Projection extends Diagram {
  /** Dependencies between parts of the same object, which have no connection. */
  readonly internal: ReadonlyMap<string, readonly Dependency[]>;
  /** Objects of this mode that the filters or the neighborhood leave out. */
  readonly hiddenObjects: number;
}

/** Procedures and columns are only objects of their own in the detailed mode. */
export function isGrouped(entity: Entity, mode: Mode): boolean {
  return mode === 'overview' && entity.ownerId !== null;
}

/** Returns the object that stands for an entity: itself or its owner. */
export function objectFor(index: ReportIndex, id: string, mode: Mode): Entity | undefined {
  const entity = index.byId.get(id);
  return entity && isGrouped(entity, mode) ? index.byId.get(entity.ownerId ?? '') : entity;
}

export function ownershipId(member: string): string {
  return `owns ${member}`;
}

export function connectionId(source: string, target: string): string {
  return JSON.stringify([source, target]);
}

export function project(index: ReportIndex, view: View): Projection {
  const candidates = index.entities.filter((entity) => !isGrouped(entity, view.mode));
  const objects = candidates.filter((entity) => view.categories.has(entity.category));
  const visible = new Set(objects.map((entity) => entity.id));

  // The filters choose dependencies first; only then they are grouped.
  const groups = new Map<string, { source: string; target: string; dependencies: Dependency[] }>();
  const internal = new Map<string, Dependency[]>();
  for (const dependency of index.report.dependencies) {
    const source = objectFor(index, dependency.source, view.mode)?.id;
    const target = objectFor(index, dependency.target, view.mode)?.id;
    if (source === undefined || target === undefined || !visible.has(source) || !visible.has(target) || !view.types.has(dependency.type)) {
      continue;
    }
    // A program that calls its own procedure is not recursive. It is only if the
    // dependency leads to the object itself and not to a part of it.
    if (source === target && dependency.target !== target) {
      const list = internal.get(source);
      if (list) {
        list.push(dependency);
      } else {
        internal.set(source, [dependency]);
      }
      continue;
    }
    const id = connectionId(source, target);
    const group = groups.get(id);
    if (group) {
      group.dependencies.push(dependency);
    } else {
      groups.set(id, { source, target, dependencies: [dependency] });
    }
  }
  const connections = [...groups].map(([id, group]) => ({ id, ...group }));
  connections.sort((a, b) => compare(a.source, b.source) || compare(a.target, b.target));

  const ownerships = objects
    .filter((entity) => entity.ownerId !== null && visible.has(entity.ownerId))
    .map((entity) => ({ id: ownershipId(entity.id), owner: entity.ownerId ?? '', member: entity.id }));

  return { objects, connections, ownerships, internal, hiddenObjects: candidates.length - objects.length };
}

/** Returns the part of a projection between the objects that a test chooses. */
export function restrict<P extends Projection>(projection: P, isChosen: (id: string) => boolean): P {
  const objects = projection.objects.filter(({ id }) => isChosen(id));
  return {
    ...projection,
    objects,
    connections: projection.connections.filter(({ source, target }) => isChosen(source) && isChosen(target)),
    ownerships: projection.ownerships.filter(({ owner, member }) => isChosen(owner) && isChosen(member)),
    hiddenObjects: projection.hiddenObjects + projection.objects.length - objects.length,
  };
}

/** Returns the dependencies from one object to another, whatever the filters say. */
export function dependenciesBetween(index: ReportIndex, source: string, target: string, mode: Mode): readonly Dependency[] {
  return index.report.dependencies.filter(
    (dependency) =>
      objectFor(index, dependency.source, mode)?.id === source &&
      objectFor(index, dependency.target, mode)?.id === target &&
      (source !== target || dependency.target === target),
  );
}

/** Above these sizes, a view shows only the neighborhood of one object. */
export const MAX_OBJECTS = 150;
export const MAX_CONNECTIONS = 400;
/** The size of a neighborhood. More objects cannot be read at the same time. */
export const MAX_NEIGHBORHOOD = 25;

export function isTooLarge(projection: Projection): boolean {
  return projection.objects.length > MAX_OBJECTS || projection.connections.length > MAX_CONNECTIONS;
}

/** The object with the most connections, the first one if there are several. */
export function mostConnected(projection: Projection): string | null {
  const degrees = new Map<string, number>();
  for (const { source, target } of projection.connections) {
    degrees.set(source, (degrees.get(source) ?? 0) + 1);
    degrees.set(target, (degrees.get(target) ?? 0) + 1);
  }
  let best: string | null = null;
  let most = -1;
  for (const { id } of projection.objects) {
    const degree = degrees.get(id) ?? 0;
    if (degree > most) {
      best = id;
      most = degree;
    }
  }
  return best;
}

export interface Neighborhood extends Projection {
  /** Direct neighbors that are left out because there are too many. */
  readonly omittedNeighbors: number;
}

/**
 * Reduces a projection to one object and everything within the given number of
 * steps, in both directions. If there are too many objects, the nearest ones
 * stay, and among those the first in the order of the projection. The companion is
 * a neighbor that stays in any case.
 */
export function neighborhood(projection: Projection, center: string, steps: number, limit = MAX_NEIGHBORHOOD, companion: string | null = null): Neighborhood {
  const neighbors = new Map<string, Set<string>>();
  const connect = (a: string, b: string) => {
    if (a !== b) {
      (neighbors.get(a) ?? neighbors.set(a, new Set()).get(a))?.add(b);
      (neighbors.get(b) ?? neighbors.set(b, new Set()).get(b))?.add(a);
    }
  };
  projection.connections.forEach(({ source, target }) => connect(source, target));
  projection.ownerships.forEach(({ owner, member }) => connect(owner, member));

  const rank = new Map(projection.objects.map((entity, i) => [entity.id, i]));
  const chosen = new Set(rank.has(center) ? [center] : []);
  let ring = [...chosen];
  let omittedNeighbors = 0;
  for (let step = 1; step <= steps && ring.length > 0; step++) {
    const next = new Set(ring.flatMap((id) => [...(neighbors.get(id) ?? [])]).filter((id) => !chosen.has(id)));
    const sorted = [...next].sort((a, b) => Number(b === companion) - Number(a === companion) || (rank.get(a) ?? 0) - (rank.get(b) ?? 0));
    ring = sorted.slice(0, Math.max(0, limit - chosen.size));
    if (step === 1) {
      omittedNeighbors = sorted.length - ring.length;
    }
    ring.forEach((id) => chosen.add(id));
  }

  return { ...restrict(projection, (id) => chosen.has(id)), omittedNeighbors };
}
