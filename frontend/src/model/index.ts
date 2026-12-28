// The entities of a report with their relations, for fast access. An index never
// changes, and neither does the report behind it.
import type { Dependency, Report, SourceFile, Variable } from './schema';

export type Kind = 'program' | 'procedure' | 'table' | 'column' | 'copybook';

/** What the filters distinguish: external entities are a category of their own. */
export type Category = Kind | 'external';

export interface Entity {
  readonly id: string;
  readonly kind: Kind;
  readonly category: Category;
  readonly name: string;
  /** Tells entities with the same name apart: an owner, a path or a schema. */
  readonly context: string | null;
  /** The program or copybook of a procedure, or the table of a column. */
  readonly ownerId: string | null;
  /** The file with the code; null for tables, columns and external entities. */
  readonly file: SourceFile | null;
}

export interface ReportIndex {
  readonly report: Report;
  /** All entities that can be objects of the graph, sorted by kind and identifier. */
  readonly entities: readonly Entity[];
  readonly byId: ReadonlyMap<string, Entity>;
  /** Procedures and columns by owner. */
  readonly members: ReadonlyMap<string, readonly Entity[]>;
  readonly dependencyById: ReadonlyMap<string, Dependency>;
  /** Dependencies by source and by target, in the order of the report. */
  readonly outgoing: ReadonlyMap<string, readonly Dependency[]>;
  readonly incoming: ReadonlyMap<string, readonly Dependency[]>;
  /** Variables by the program, procedure or copybook around them. */
  readonly variables: ReadonlyMap<string, readonly Variable[]>;
}

const KINDS: readonly Kind[] = ['program', 'procedure', 'table', 'column', 'copybook'];

/** Compares strings by their code units, so the order is the same everywhere. */
export function compare(a: string, b: string): number {
  return a < b ? -1 : a > b ? 1 : 0;
}

export function buildIndex(report: Report): ReportIndex {
  const files = new Map(report.files.map((file) => [file.id, file]));
  const entities: Entity[] = [];
  const names = new Map<string, number>();
  for (const { name } of report.programs) {
    names.set(name, (names.get(name) ?? 0) + 1);
  }
  const fileOfOwner = new Map<string, SourceFile>();
  const labelOf = new Map<string, string>();

  for (const { id, name, external, fileId } of report.programs) {
    const file = (fileId !== null && files.get(fileId)) || null;
    if (file) {
      fileOfOwner.set(id, file);
    }
    labelOf.set(id, name);
    const isUnique = names.get(name) === 1;
    entities.push({ id, kind: 'program', category: external ? 'external' : 'program', name, context: isUnique ? null : (file?.path ?? null), ownerId: null, file });
  }
  for (const file of report.files) {
    if (file.role === 'COPYBOOK') {
      const slash = file.path.lastIndexOf('/');
      const name = file.path.slice(slash + 1);
      fileOfOwner.set(file.id, file);
      labelOf.set(file.id, name);
      entities.push({ id: file.id, kind: 'copybook', category: 'copybook', name, context: slash < 0 ? null : file.path.slice(0, slash), ownerId: null, file });
    }
  }
  for (const { id, name, external, ownerId } of report.procedures) {
    entities.push({
      id,
      kind: 'procedure',
      category: external ? 'external' : 'procedure',
      name,
      context: ownerId === null ? null : (labelOf.get(ownerId) ?? null),
      ownerId,
      file: (ownerId !== null && fileOfOwner.get(ownerId)) || null,
    });
  }
  for (const { id, name, schema } of report.tables) {
    labelOf.set(id, schema === null ? name : `${schema}.${name}`);
    entities.push({ id, kind: 'table', category: 'table', name, context: schema, ownerId: null, file: null });
  }
  for (const { id, name, tableId } of report.columns) {
    entities.push({ id, kind: 'column', category: 'column', name, context: labelOf.get(tableId) ?? null, ownerId: tableId, file: null });
  }
  entities.sort((a, b) => KINDS.indexOf(a.kind) - KINDS.indexOf(b.kind) || compare(a.id, b.id));

  // A subfield belongs to its data structure. Here it belongs to the scope around.
  const structures = new Map(report.variables.map((variable) => [variable.id, variable]));
  const scopeOf = (variable: Variable): string => {
    const seen = new Set<string>();
    let { id, ownerId } = variable;
    for (let outer = structures.get(ownerId); outer && !seen.has(id); outer = structures.get(ownerId)) {
      seen.add(id);
      ({ id, ownerId } = outer);
    }
    return ownerId;
  };

  return {
    report,
    entities,
    byId: new Map(entities.map((entity) => [entity.id, entity])),
    members: groupBy(entities.filter((entity) => entity.ownerId !== null), (entity) => entity.ownerId ?? ''),
    dependencyById: new Map(report.dependencies.map((dependency) => [dependency.id, dependency])),
    outgoing: groupBy(report.dependencies, (dependency) => dependency.source),
    incoming: groupBy(report.dependencies, (dependency) => dependency.target),
    variables: groupBy(report.variables, scopeOf),
  };
}

export function groupBy<T>(items: readonly T[], keyOf: (item: T) => string): Map<string, T[]> {
  const groups = new Map<string, T[]>();
  for (const item of items) {
    const key = keyOf(item);
    const group = groups.get(key);
    if (group) {
      group.push(item);
    } else {
      groups.set(key, [item]);
    }
  }
  return groups;
}
