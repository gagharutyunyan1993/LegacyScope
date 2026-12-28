// The result of an impact analysis in words: numbers, steps and sentences. The
// rules are described in docs/visual-impact-analysis.md.
import type { Entity, ReportIndex } from './index';
import { nameOfColumn, tableOfColumn } from './references';
import type { Dependency, ImpactItem, ImpactResult } from './schema';
import { fullName } from './search';

/**
 * Returns an entity of the report, or a column that no code names. Such a column
 * can be a target if some code uses all columns of its table.
 */
export function entityOf(index: ReportIndex, id: string): Entity | undefined {
  const tableId = index.byId.has(id) ? undefined : tableOfColumn(id);
  const table = tableId === undefined ? undefined : index.byId.get(tableId);
  return table ? { id, kind: 'column', category: 'column', name: nameOfColumn(id), context: fullName(table), ownerId: table.id, file: null } : index.byId.get(id);
}

/** One step from the target to an affected entity. */
export type Step =
  | {
      readonly kind: 'dependency';
      /** Its position among the dependencies of the path, from 1. */
      readonly number: number;
      /** The change goes from the target of the dependency to its source. */
      readonly from: string;
      readonly to: string;
      readonly dependency: Dependency;
    }
  /** Between an entity and its owner. It costs no distance and has no evidence. */
  | { readonly kind: 'ownership'; readonly from: string; readonly to: string; readonly owner: string; readonly member: string };

/**
 * Returns the steps from the target to an affected entity. The path contains only
 * dependencies; where one does not begin at the end of the one before, the change
 * goes through an owner.
 */
export function stepsOf(index: ReportIndex, target: string, { entityId, path }: ImpactItem): Step[] {
  const steps: Step[] = [];
  let current = target;
  const goTo = (id: string) => {
    if (id !== current) {
      const isOwner = entityOf(index, current)?.ownerId === id;
      const [owner, member] = isOwner ? [id, current] : [current, id];
      steps.push({ kind: 'ownership', from: current, to: id, owner, member });
      current = id;
    }
  };
  path.forEach((id, i) => {
    const dependency = index.dependencyById.get(id);
    if (dependency) {
      goTo(dependency.target);
      steps.push({ kind: 'dependency', number: i + 1, from: dependency.target, to: dependency.source, dependency });
      current = dependency.source;
    }
  });
  goTo(entityId);
  return steps;
}

const VERBS: Record<Dependency['type'], string> = {
  CALLS: 'calls',
  READS: 'reads',
  WRITES: 'writes',
  UPDATES: 'updates',
  DELETES: 'deletes from',
  REFERENCES: 'references',
  INCLUDES: 'includes',
};

/** Says why a change goes on, for example "LOADLIMIT reads CUSTOMERS.CREDIT_LIMIT". */
export function explain(index: ReportIndex, step: Step): string {
  const nameOf = (id: string) => {
    const entity = entityOf(index, id);
    return !entity ? id : entity.kind === 'procedure' ? entity.name : fullName(entity);
  };
  if (step.kind === 'ownership') {
    const member = entityOf(index, step.member);
    return member?.kind === 'column' ? `${member.name} is a column of ${nameOf(step.owner)}` : `${nameOf(step.owner)} owns ${nameOf(step.member)}`;
  }
  const { source, target, type, allColumns } = step.dependency;
  return `${nameOf(source)} ${VERBS[type]} ${allColumns ? 'all columns of ' : ''}${nameOf(target)}`;
}

export interface Summary {
  readonly affected: number;
  /** Affected with the distance 0: the owner of a target procedure. */
  readonly owners: number;
  readonly direct: number;
  readonly indirect: number;
  readonly depth: number;
}

export function summarize({ items }: ImpactResult): Summary {
  let [owners, direct, depth] = [0, 0, 0];
  for (const { distance } of items) {
    owners += distance === 0 ? 1 : 0;
    direct += distance === 1 ? 1 : 0;
    depth = Math.max(depth, distance);
  }
  return { affected: items.length, owners, direct, indirect: items.length - owners - direct, depth };
}

/** Distances with a color and a filter of their own. The last one means "or more". */
export const LEVELS = [0, 1, 2, 3, 4] as const;
export type Level = (typeof LEVELS)[number];

export function levelOf(distance: number): Level {
  return LEVELS[distance] ?? 4;
}
