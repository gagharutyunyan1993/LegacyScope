// Turns the result of an impact analysis into a graph. It contains only the paths
// of the result, so it never shows a dependency that has no part in them. The
// rules are described in docs/visual-impact-analysis.md.
import { entityOf, levelOf, stepsOf, type Level, type Step } from '../model/impact';
import { compare, type Entity, type ReportIndex } from '../model/index';
import type { Dependency, ImpactItem, ImpactResult } from '../model/schema';
import type { Arrangement, Size } from './layout';
import { connectionId, MAX_NEIGHBORHOOD, MAX_OBJECTS, ownershipId, type Connection, type Diagram, type Ownership } from './projection';

export interface ImpactView {
  /** The affected entity whose path the user looks at, or an object that a path leads through. */
  readonly entityId: string | null;
  /** A step of this path, by its position. */
  readonly step: number | null;
  readonly onlyPath: boolean;
  readonly hiddenLevels: ReadonlySet<Level>;
}

export interface ImpactObject {
  readonly entity: Entity;
  /**
   * target: what changes. affected: an entry of the result. between: neither, but
   * a path leads through it, for example a column if its table is the target.
   */
  readonly role: 'target' | 'affected' | 'between';
  /** Null if the object is not affected. */
  readonly distance: number | null;
  /** Whether the filter hides it, so it is only here because a path needs it. */
  readonly isExtra: boolean;
}

/** The connections lead from the change to what it affects. */
export interface ImpactGraph extends Diagram {
  readonly details: ReadonlyMap<string, ImpactObject>;
  /** Affected entities that the filter shows and the size of the graph does not. */
  readonly omitted: number;
  /** Set if even the path of the chosen entity is too long to be complete. */
  readonly part: { readonly shown: number; readonly total: number } | null;
}

/** The connection or line of a step in the graph. */
export function edgeOf(step: Step): string {
  return step.kind === 'ownership' ? ownershipId(step.member) : connectionId(step.from, step.to);
}

/**
 * Leaves out of a view what makes no difference for the graph. Objects stay where
 * they are as long as the graph is the same.
 */
export function relevantView(index: ReportIndex, result: ImpactResult, view: ImpactView): ImpactView {
  const withoutChoice = { ...view, entityId: null, step: null, onlyPath: false };
  const chosen = result.items.find(({ entityId }) => entityId === view.entityId);
  if (!chosen) {
    const { omitted, details } = projectImpact(index, result, withoutChoice);
    return view.entityId !== null && omitted > 0 && !details.has(view.entityId) ? { ...withoutChoice, entityId: view.entityId } : withoutChoice;
  }
  if (!view.onlyPath && !view.hiddenLevels.has(levelOf(chosen.distance)) && projectImpact(index, result, withoutChoice).details.has(chosen.entityId)) {
    return withoutChoice;
  }
  const withoutStep = { ...view, step: null };
  return view.step !== null && projectImpact(index, result, withoutStep).part ? { ...view, step: pageOf(view.step) } : withoutStep;
}

export function projectImpact(index: ReportIndex, result: ImpactResult, view: ImpactView): ImpactGraph {
  const chosen = result.items.find(({ entityId }) => entityId === view.entityId);
  const wanted = chosen && view.onlyPath ? [chosen] : result.items.filter((item) => item === chosen || !view.hiddenLevels.has(levelOf(item.distance)));
  // An object that is not affected itself is always the start of a path: apart from
  // the target and its parts, a change only reaches what is affected.
  const first = chosen ?? wanted.find(({ path }) => view.entityId !== null && index.dependencyById.get(path[0] ?? '')?.target === view.entityId);
  const step = chosen ? view.step : 0;
  const complete = collect(index, result, { ...view, step }, wanted, first, MAX_OBJECTS);
  return complete.omitted > 0 || complete.part ? collect(index, result, { ...view, step }, wanted, first, MAX_NEIGHBORHOOD) : complete;
}

/** The first step of the page with a step. */
function pageOf(step: number, size = MAX_NEIGHBORHOOD - 1): number {
  return Math.floor(step / size) * size;
}

/** Adds complete paths, one of them first and then the nearest entities, as long as there is space. */
function collect(index: ReportIndex, { target, items }: ImpactResult, view: ImpactView, wanted: readonly ImpactItem[], first: ImpactItem | undefined, limit: number): ImpactGraph {
  const objects = new Set<string>();
  const groups = new Map<string, { source: string; target: string; dependencies: Set<Dependency> }>();
  const ownerships = new Map<string, Ownership>();
  let part: ImpactGraph['part'] = null;

  const add = (steps: readonly Step[]) => {
    for (const step of steps) {
      objects.add(step.from).add(step.to);
      const id = edgeOf(step);
      if (step.kind === 'ownership') {
        ownerships.set(id, { id, owner: step.owner, member: step.member, isReversed: step.to === step.owner });
      } else {
        const group = groups.get(id) ?? { source: step.from, target: step.to, dependencies: new Set() };
        groups.set(id, group);
        group.dependencies.add(step.dependency);
      }
    }
  };

  if (first) {
    const steps = stepsOf(index, target, first);
    // Pages and not a moving part, so the next step rarely needs another picture.
    const size = limit - 1;
    const from = Math.max(0, Math.min(pageOf(view.step ?? steps.length, size), steps.length - size));
    const shown = steps.slice(from, from + size);
    add(shown);
    part = shown.length < steps.length ? { shown: shown.length, total: steps.length } : null;
  } else {
    objects.add(target);
  }
  for (const item of wanted) {
    if (item === first || objects.size >= limit) {
      continue;
    }
    const steps = stepsOf(index, target, item);
    const added = new Set(steps.flatMap(({ from, to }) => [from, to]).filter((id) => !objects.has(id)));
    if (objects.size + added.size <= limit) {
      add(steps);
    }
  }

  const byId = new Map(items.map((item, i) => [item.entityId, { item, rank: i }]));
  const rankOf = (id: string) => (id === target ? -2 : (byId.get(id)?.rank ?? -1));
  const byRank = (a: string, b: string) => rankOf(a) - rankOf(b) || compare(a, b);
  const details = new Map<string, ImpactObject>();
  for (const id of [...objects].sort(byRank)) {
    const entity = entityOf(index, id);
    const distance = byId.get(id)?.item.distance ?? null;
    if (entity) {
      details.set(id, { entity, role: id === target ? 'target' : distance === null ? 'between' : 'affected', distance, isExtra: distance !== null && view.hiddenLevels.has(levelOf(distance)) });
    }
  }
  const connections = [...groups].map(([id, { source, target: end, dependencies }]): Connection => ({ id, source, target: end, dependencies: [...dependencies] }));
  return {
    objects: [...details.values()].map(({ entity }) => entity),
    connections: connections.sort((a, b) => byRank(a.source, b.source) || byRank(a.target, b.target)),
    ownerships: [...ownerships.values()].sort((a, b) => byRank(a.member, b.member)),
    details,
    omitted: wanted.filter(({ entityId }) => !objects.has(entityId)).length,
    part,
  };
}

/** Finds the path that a connection of the graph belongs to, if possible the chosen one. */
export function locate(index: ReportIndex, { target, items }: ImpactResult, connection: Connection, chosenId: string | null): { id: string; step: number } | null {
  const ids = new Set(connection.dependencies.map(({ id }) => id));
  const isLast = ({ path }: ImpactItem) => ids.has(path.at(-1) ?? '');
  const item =
    items.find(({ entityId, path }) => entityId === chosenId && path.some((id) => ids.has(id))) ??
    items.find((candidate) => candidate.entityId === connection.target && isLast(candidate)) ??
    items.find(isLast);
  if (!item) {
    return null;
  }
  const step = stepsOf(index, target, item).findIndex((candidate) => candidate.kind === 'dependency' && ids.has(candidate.dependency.id));
  return { id: item.entityId, step };
}

/** The size of a card. The style sheet expects three lines of text. */
export const CARD: Size = { width: 220, height: 66 };

const ARRANGEMENTS: Record<Arrangement['direction'], Arrangement> = {
  right: { sizeOf: () => CARD, direction: 'right' },
  down: { sizeOf: () => CARD, direction: 'down' },
};

/**
 * Long and narrow graphs lead down and short and wide ones to the right, whatever
 * makes the cards larger. The area is about as high as it is wide. The size of the
 * window has no influence, so the picture is the same everywhere.
 */
export function arrangementOf({ objects, connections, ownerships }: ImpactGraph): Arrangement {
  const next = new Map<string, string[]>();
  const hasOrigin = new Set<string>();
  const connect = (from: string, to: string) => {
    (next.get(from) ?? next.set(from, []).get(from))?.push(to);
    hasOrigin.add(to);
  };
  connections.forEach(({ source, target }) => connect(source, target));
  ownerships.forEach(({ owner, member, isReversed }) => (isReversed ? connect(member, owner) : connect(owner, member)));

  const [first] = objects;
  let layer = objects.filter(({ id }) => id === first?.id || !hasOrigin.has(id)).map(({ id }) => id);
  const seen = new Set(layer);
  let [layers, widest] = [0, 0];
  while (layer.length > 0) {
    layers++;
    widest = Math.max(widest, layer.length);
    layer = layer.flatMap((id) => next.get(id) ?? []).filter((id) => !seen.has(id) && seen.add(id));
  }
  const right = Math.max(layers * (CARD.width + 64), widest * (CARD.height + 28));
  const down = Math.max(widest * (CARD.width + 28), layers * (CARD.height + 48));
  return ARRANGEMENTS[down <= right ? 'down' : 'right'];
}
