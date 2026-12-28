// Turns the result of an impact analysis into a graph. It contains only the paths
// of the result, so it never shows a dependency that has no part in them. The
// rules are described in docs/visual-impact-analysis.md.
import { entityOf, levelOf, stepsOf, type Level, type Step } from '../model/impact';
import { compare, type Entity, type ReportIndex } from '../model/index';
import type { Dependency, ImpactItem, ImpactResult } from '../model/schema';
import { connectionId, MAX_NEIGHBORHOOD, MAX_OBJECTS, ownershipId, type Connection, type Diagram, type Ownership } from './projection';

export interface ImpactView {
  /** The affected entity whose path the user looks at. */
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

export function projectImpact(index: ReportIndex, result: ImpactResult, view: ImpactView): ImpactGraph {
  const chosen = result.items.find(({ entityId }) => entityId === view.entityId);
  const wanted = chosen && view.onlyPath ? [chosen] : result.items.filter((item) => item === chosen || !view.hiddenLevels.has(levelOf(item.distance)));
  const complete = collect(index, result, view, wanted, chosen, MAX_OBJECTS);
  return complete.omitted > 0 || complete.part ? collect(index, result, view, wanted, chosen, MAX_NEIGHBORHOOD) : complete;
}

/** Adds complete paths, the nearest entities first, as long as there is space. */
function collect(index: ReportIndex, { target, items }: ImpactResult, view: ImpactView, wanted: readonly ImpactItem[], chosen: ImpactItem | undefined, limit: number): ImpactGraph {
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

  if (chosen) {
    const steps = stepsOf(index, target, chosen);
    const from = steps.length < limit ? 0 : Math.max(0, Math.min((view.step ?? steps.length) - Math.floor(limit / 2), steps.length - limit + 1));
    const shown = steps.slice(from, from + limit - 1);
    add(shown);
    part = shown.length < steps.length ? { shown: shown.length, total: steps.length } : null;
  } else {
    objects.add(target);
  }
  for (const item of wanted) {
    if (item === chosen || objects.size >= limit) {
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
