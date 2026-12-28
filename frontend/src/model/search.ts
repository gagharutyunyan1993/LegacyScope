import { compare, type Entity, type ReportIndex } from './index';
import type { Dependency } from './schema';

export type SearchResult = { readonly kind: 'entity'; readonly entity: Entity } | { readonly kind: 'dependency'; readonly dependency: Dependency };

/** Like names in RPGLE, a search ignores the case of the letters A to Z only. */
export function fold(text: string): string {
  return text.replace(/[A-Z]+/g, (letters) => letters.toLowerCase());
}

/** For example CREDITCHK.LOADLIMIT, CUSTOMERS.ID or SALES.ORDERS. */
export function fullName({ name, context, kind }: Entity): string {
  return context === null || kind === 'program' || kind === 'copybook' ? name : `${context}.${name}`;
}

/**
 * Finds entities by name and identifier, and dependencies by identifier. Equal
 * names come first, then names with the same start.
 */
export function search(index: ReportIndex, query: string): SearchResult[] {
  const wanted = fold(query.trim());
  if (wanted === '') {
    return [];
  }
  const found: { rank: number; entity: Entity }[] = [];
  for (const entity of index.entities) {
    const name = fold(entity.name);
    const full = fold(fullName(entity));
    const id = fold(entity.id);
    if (name === wanted || full === wanted || id === wanted) {
      found.push({ rank: 0, entity });
    } else if (name.startsWith(wanted) || full.startsWith(wanted)) {
      found.push({ rank: 1, entity });
    } else if (full.includes(wanted) || id.includes(wanted)) {
      found.push({ rank: 2, entity });
    }
  }
  // The sort is stable, so entities of one rank keep the order of the index.
  found.sort((a, b) => a.rank - b.rank);
  const entities = found.map(({ entity }): SearchResult => ({ kind: 'entity', entity }));
  if (!wanted.startsWith('dep:')) {
    return entities;
  }
  const dependencies = index.report.dependencies
    .filter(({ id }) => id.startsWith(wanted))
    .sort((a, b) => a.id.length - b.id.length || compare(a.id, b.id))
    .map((dependency): SearchResult => ({ kind: 'dependency', dependency }));
  return [...dependencies, ...entities];
}
