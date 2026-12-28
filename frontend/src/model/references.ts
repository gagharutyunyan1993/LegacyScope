// Checks what a schema cannot say: that a report does not contradict itself.
import type { Location, Report } from './schema';

type Kind = 'file' | 'program' | 'procedure' | 'variable' | 'table' | 'column';

const CALLABLE: readonly Kind[] = ['program', 'procedure'];
const DATA: readonly Kind[] = ['table', 'column'];

const TARGETS: Record<Report['dependencies'][number]['type'], readonly Kind[]> = {
  CALLS: CALLABLE,
  READS: DATA,
  WRITES: DATA,
  UPDATES: DATA,
  DELETES: ['table'],
  REFERENCES: DATA,
  INCLUDES: ['file'],
};

/**
 * A name in an identifier. The characters % : @ . and the control characters of
 * ASCII are written as % with two upper-case digits, and no others are, so every
 * name has one form only. Half of a surrogate pair is no character.
 */
const ESCAPED_NAME = /^(?:[^%:@.\0-\x1F\x7F\uD800-\uDFFF]|%(?:25|3A|40|2E|[01][0-9A-F]|7F))+$/u;

/**
 * Returns the identifier of the table that has a column. Only this function and
 * nameOfColumn read a meaning out of an identifier, and only for columns that are
 * not in the report: the target of an impact analysis can be a column that no
 * code names. The rules are those of model.TableOfColumn in the analyzer; both
 * are tested with backend/internal/model/testdata/columns.json.
 */
export function tableOfColumn(id: string): string | undefined {
  if (!id.startsWith('column:')) {
    return undefined;
  }
  const names = id.slice('column:'.length).split('.');
  if (names.length < 2 || names.length > 3 || !names.every((name) => ESCAPED_NAME.test(name))) {
    return undefined;
  }
  return `table:${names.slice(0, -1).join('.')}`;
}

/** The name of a column that is only known by its identifier. */
export function nameOfColumn(id: string): string {
  return id.slice(id.lastIndexOf('.') + 1).replace(/%(..)/g, (_, digits: string) => String.fromCharCode(parseInt(digits, 16)));
}

/** Returns all contradictions, in the order of the report. */
export function findContradictions(report: Report): string[] {
  const problems: string[] = [];
  const kinds = new Map<string, Kind>();
  const files = new Map(report.files.map((file) => [file.id, file]));
  const paths = new Set<string>();
  const copybooks = new Set(report.files.filter((file) => file.role === 'COPYBOOK').map((file) => file.id));
  const variables = new Map(report.variables.map((variable) => [variable.id, variable]));
  const procedures = new Map(report.procedures.map((procedure) => [procedure.id, procedure]));
  const programs = new Map(report.programs.map((program) => [program.id, program]));

  const addAll = (kind: Kind, entities: readonly { id: string }[]) => {
    for (const { id } of entities) {
      if (kinds.has(id)) {
        problems.push(`The identifier ${id} is used twice.`);
      }
      kinds.set(id, kind);
    }
  };
  addAll('file', report.files);
  addAll('program', report.programs);
  addAll('procedure', report.procedures);
  addAll('variable', report.variables);
  addAll('table', report.tables);
  addAll('column', report.columns);

  for (const { path } of report.files) {
    if (paths.has(path)) {
      problems.push(`The path ${path} is used by two files.`);
    }
    paths.add(path);
  }

  const isAnalyzed = (fileId: string) => ['PARSED', 'PARTIAL'].includes(files.get(fileId)?.status ?? '');
  /** Only analyzed code can use something, or contain procedures and variables. */
  const containsCode = (id: string) => programs.get(id)?.external === false || procedures.get(id)?.external === false || (copybooks.has(id) && isAnalyzed(id));

  /** A place must be in a file of the report, and in the expected one. */
  const checkPlace = (owner: string, place: Location, expected?: string) => {
    if (!paths.has(place.file)) {
      problems.push(`${owner} refers to the file ${place.file}, which is not in the report.`);
    } else if (expected !== undefined && place.file !== expected) {
      problems.push(`${owner} refers to ${place.file}, but its code is in ${expected}.`);
    }
    if (place.endLine < place.startLine) {
      problems.push(`${owner} ends in line ${place.endLine}, before its start in line ${place.startLine}.`);
    }
  };

  /** The path of the file with the code of an entity. */
  const pathOf = (id: string): string | undefined => {
    const owner = procedures.get(id)?.ownerId ?? id;
    return files.get(programs.get(owner)?.fileId ?? owner)?.path;
  };

  for (const program of report.programs) {
    if (program.external !== (program.fileId === null)) {
      problems.push(`${program.id} must have either a file or the mark of an external program.`);
    } else if (program.fileId !== null && !files.has(program.fileId)) {
      problems.push(`${program.id} refers to the unknown file ${program.fileId}.`);
    } else if (program.fileId !== null && (files.get(program.fileId)?.role !== 'PROGRAM_SOURCE' || !isAnalyzed(program.fileId))) {
      problems.push(`${program.id} is defined in ${program.fileId}, which is no analyzed source of a program.`);
    }
  }
  for (const procedure of report.procedures) {
    const { ownerId, location } = procedure;
    if (procedure.external !== (ownerId === null) || procedure.external !== (location === null)) {
      problems.push(`${procedure.id} must have either an owner and a location or the mark of an external procedure.`);
    } else if (ownerId !== null && (kinds.get(ownerId) === 'procedure' || !containsCode(ownerId))) {
      problems.push(`${procedure.id} has the owner ${ownerId}, which is no program or copybook with analyzed code.`);
    } else if (location !== null) {
      checkPlace(procedure.id, location, pathOf(procedure.id));
    }
  }
  // A subfield belongs to a variable, so the code around it can be several steps
  // away. The result of each variable is kept: every step is made only once.
  const scopes = new Map<string, string | null>();
  /** The program, procedure or copybook around a variable; null in a cycle. */
  const scopeOf = (id: string): string | null => {
    const inner: string[] = [];
    let current = id;
    for (let variable = variables.get(id); variable && !scopes.has(current); variable = variables.get(current)) {
      scopes.set(current, null); // until the end is known
      inner.push(current);
      current = variable.ownerId;
    }
    const scope = variables.has(current) ? (scopes.get(current) ?? null) : current;
    inner.forEach((variable) => scopes.set(variable, scope));
    return scope;
  };
  for (const { id, ownerId, location } of report.variables) {
    const scope = scopeOf(id);
    if (ownerId === id || (!variables.has(ownerId) && !containsCode(ownerId))) {
      problems.push(`${id} has the owner ${ownerId}, which cannot own variables.`);
    } else if (scope === null) {
      problems.push(`${id} belongs to a variable that contains itself.`);
    }
    checkPlace(id, location, scope === null ? undefined : pathOf(scope));
  }
  for (const column of report.columns) {
    if (kinds.get(column.tableId) !== 'table') {
      problems.push(`${column.id} belongs to ${column.tableId}, which is no table of the report.`);
    }
  }

  const dependencies = new Map<string, Report['dependencies'][number]>();
  for (const dependency of report.dependencies) {
    const { id, source, target, type } = dependency;
    if (dependencies.has(id)) {
      problems.push(`The identifier ${id} is used twice.`);
    }
    dependencies.set(id, dependency);
    const sourceKind = kinds.get(source);
    if (sourceKind === undefined) {
      problems.push(`The source ${source} of ${id} is not in the report.`);
    } else if (!containsCode(source)) {
      problems.push(`${source} cannot be the source of ${id}: it contains no analyzed code.`);
    } else {
      checkPlace(id, dependency.evidence, pathOf(source));
    }
    const targetKind = kinds.get(target);
    if (targetKind === undefined) {
      problems.push(`The target ${target} of ${id} is not in the report.`);
    } else if (!TARGETS[type].includes(targetKind) || (targetKind === 'file' && !copybooks.has(target))) {
      problems.push(`${target} cannot be the target of ${id}, which has the type ${type}.`);
    } else if (dependency.allColumns && targetKind !== 'table') {
      problems.push(`${id} uses all columns, but ${target} is no table.`);
    }
  }

  const diagnostics = new Set<string>();
  for (const diagnostic of report.diagnostics) {
    if (diagnostics.has(diagnostic.id)) {
      problems.push(`The identifier ${diagnostic.id} is used twice.`);
    }
    diagnostics.add(diagnostic.id);
    const file = files.get(diagnostic.fileId);
    if (!file) {
      problems.push(`${diagnostic.id} refers to the unknown file ${diagnostic.fileId}.`);
    } else if (diagnostic.location) {
      checkPlace(diagnostic.id, diagnostic.location, file.path);
    }
  }

  if (report.impact) {
    return problems.concat(checkImpact(report, report.impact));
  }
  return problems;

  function checkImpact({ dependencies: all }: Report, { target, complete, items }: NonNullable<Report['impact']>): string[] {
    const found: string[] = [];
    const kind = kinds.get(target);
    const table = tableOfColumn(target);
    if (kind === undefined && !all.some((d) => d.allColumns && d.target === table)) {
      return [`The target ${target} of the impact analysis is not in the report.`];
    }
    if (kind === 'variable' || (kind === 'file' && !copybooks.has(target))) {
      return [`${target} cannot be the target of an impact analysis.`];
    }
    if (complete === report.diagnostics.some((d) => d.mayHideDependencies)) {
      found.push('The completeness of the impact analysis contradicts the diagnostics.');
    }
    const columns = new Map(report.columns.map((column) => [column.id, column.tableId]));
    const tableOfTarget = columns.get(target) ?? (kind === undefined ? table : undefined);
    const ownerOf = (id: string) => procedures.get(id)?.ownerId ?? columns.get(id);
    // The owner of a procedure is affected at once, at distance 0.
    const ownerOfTarget = procedures.get(target)?.ownerId;
    const listed = new Set<string>();
    for (const { entityId, distance, path } of items) {
      if (listed.has(entityId)) {
        found.push(`${entityId} is affected twice.`);
      }
      listed.add(entityId);
      if (entityId === target || ownerOf(entityId) === target) {
        found.push(`${entityId} is a part of the target ${target}, so it cannot be affected.`);
        continue;
      }
      if (!CALLABLE.includes(kinds.get(entityId) ?? 'table') && !copybooks.has(entityId)) {
        found.push(`The affected entity ${entityId} is no program, procedure or copybook of the report.`);
        continue;
      }
      if (distance !== path.length) {
        found.push(`${entityId} has the distance ${distance}, but its path has ${path.length} dependencies.`);
      }
      if (entityId === ownerOfTarget && path.length > 0) {
        found.push(`${entityId} owns the target ${target}, so its distance must be 0.`);
        continue;
      }
      // Each step must lead to the entity before it or to its owner.
      let current: string | undefined;
      for (const id of path) {
        const step = dependencies.get(id);
        if (!step) {
          found.push(`The path to ${entityId} contains the unknown dependency ${id}.`);
          break;
        }
        const continues =
          current === undefined
            ? step.target === target || step.target === ownerOfTarget || ownerOf(step.target) === target || (step.allColumns && step.target === tableOfTarget)
            : step.target === current || step.target === ownerOf(current);
        if (!continues) {
          found.push(`The path to ${entityId} is interrupted at ${id}.`);
          break;
        }
        current = step.source;
        if (id === path.at(-1) && current !== entityId && ownerOf(current) !== entityId) {
          found.push(`The path to ${entityId} ends at ${current}.`);
        }
      }
      if (path.length === 0 && entityId !== ownerOfTarget) {
        found.push(`The path to ${entityId} is empty.`);
      }
    }
    if (ownerOfTarget != null && !listed.has(ownerOfTarget)) {
      found.push(`${ownerOfTarget} is not affected, although it owns the target ${target}.`);
    }
    return found;
  }
}
