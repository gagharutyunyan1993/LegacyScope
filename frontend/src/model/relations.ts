// The relations of one entity in words, for the inspector.
import type { Entity, ReportIndex } from './index';
import type { Dependency } from './schema';

export interface Relation {
  readonly entity: Entity;
  /** The dependencies behind the relation. Never empty. */
  readonly dependencies: readonly Dependency[];
}

export interface RelationGroup {
  readonly title: string;
  readonly relations: readonly Relation[];
}

/**
 * Returns the dependencies of an entity and of its procedures or columns, by the
 * entity on the other side. Every dependency appears exactly once. For programs,
 * tables and copybooks, the other side is a program, table or copybook as well.
 */
export function relationsOf(index: ReportIndex, entity: Entity): RelationGroup[] {
  const isWhole = entity.kind !== 'procedure' && entity.kind !== 'column';
  const parts = new Set([entity.id, ...(index.members.get(entity.id) ?? []).map(({ id }) => id)]);
  const groups = new Map<string, Map<string, Dependency[]>>();

  // The lists belong to this call, so they can grow in place. Copies would make
  // the time grow with the square of their length.
  const addTo = (title: string, id: string, dependency: Dependency) => {
    let relations = groups.get(title);
    if (!relations) {
      groups.set(title, (relations = new Map()));
    }
    const list = relations.get(id);
    if (list) {
      list.push(dependency);
    } else {
      relations.set(id, [dependency]);
    }
  };
  const add = (title: string, dependency: Dependency, id: string) => addTo(title, (isWhole && index.byId.get(id)?.ownerId) || id, dependency);

  const mine = (list: ReadonlyMap<string, readonly Dependency[]>) => [...parts].flatMap((id) => list.get(id) ?? []);
  for (const dependency of mine(index.incoming)) {
    const { source, target, type } = dependency;
    if (isWhole && parts.has(source)) {
      continue; // An internal call. It is listed with the outgoing dependencies.
    }
    add(type === 'CALLS' ? 'Called by' : type === 'INCLUDES' ? 'Included by' : 'Used by', dependency, source === target ? target : source);
  }
  for (const dependency of mine(index.outgoing)) {
    const { source, target, type } = dependency;
    if (type === 'INCLUDES') {
      add('Includes', dependency, target);
    } else if (type !== 'CALLS') {
      add('Tables used', dependency, index.byId.get(target)?.ownerId ?? target);
    } else if (isWhole && parts.has(target)) {
      addTo('Internal calls', target, dependency);
    } else if (source !== target) {
      add('Calls', dependency, target);
    }
  }
  if (entity.kind === 'column' && entity.ownerId !== null) {
    for (const dependency of index.incoming.get(entity.ownerId) ?? []) {
      if (dependency.allColumns) {
        add('Used through all columns', dependency, dependency.source);
      }
    }
  }

  const order = ['Called by', 'Calls', 'Internal calls', 'Tables used', 'Used by', 'Used through all columns', 'Includes', 'Included by'];
  const position = new Map(index.entities.map(({ id }, i) => [id, i]));
  return order.flatMap((title) => {
    const relations = [...(groups.get(title) ?? [])].flatMap(([id, dependencies]) => {
      const other = index.byId.get(id);
      return other ? [{ entity: other, dependencies }] : [];
    });
    relations.sort((a, b) => (position.get(a.entity.id) ?? 0) - (position.get(b.entity.id) ?? 0));
    return relations.length > 0 ? [{ title, relations }] : [];
  });
}
