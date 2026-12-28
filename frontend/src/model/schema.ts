// The JSON report of LegacyScope, version 1.0. The contract is
// docs/data-model.md. Unknown fields are errors: another version of the format
// has another number.
import * as z from 'zod';

// Without this, Zod compiles its checks with `new Function`, which the content
// security policy of the application forbids.
z.config({ jitless: true });

export const SCHEMA_VERSION = '1.0';

export const DEPENDENCY_TYPES = ['CALLS', 'READS', 'WRITES', 'UPDATES', 'DELETES', 'REFERENCES', 'INCLUDES'] as const;
export const SEVERITIES = ['ERROR', 'WARNING', 'INFO'] as const;

const id = z.string().min(1);
const line = z.int().min(1);

const location = z.strictObject({ file: z.string().min(1), startLine: line, endLine: line });

const sourceFile = z.strictObject({
  id,
  path: z.string().min(1),
  language: z.enum(['RPGLE', 'RPG', 'COBOL', 'CL', 'DDS', 'SQL']),
  role: z.enum(['PROGRAM_SOURCE', 'COPYBOOK']).nullable(),
  status: z.enum(['PARSED', 'PARTIAL', 'FAILED', 'SKIPPED']),
  sha256: z.string().nullable(),
});

const program = z.strictObject({ id, name: z.string(), external: z.boolean(), fileId: id.nullable() });

const procedure = z.strictObject({
  id,
  name: z.string(),
  external: z.boolean(),
  ownerId: id.nullable(),
  externalName: z.string().nullable(),
  location: location.nullable(),
});

const variable = z.strictObject({
  id,
  name: z.string(),
  kind: z.enum(['VARIABLE', 'CONSTANT', 'DATA_STRUCTURE', 'SUBFIELD', 'PARAMETER']),
  dataType: z.string().nullable(),
  ownerId: id,
  location,
});

const table = z.strictObject({ id, name: z.string(), schema: z.string().nullable() });

const column = z.strictObject({ id, name: z.string(), tableId: id });

const dependency = z.strictObject({
  id,
  source: id,
  target: id,
  type: z.enum(DEPENDENCY_TYPES),
  resolution: z.enum(['EXACT', 'AMBIGUOUS']),
  allColumns: z.boolean(),
  evidence: location,
});

const diagnostic = z.strictObject({
  id,
  severity: z.enum(SEVERITIES),
  code: z.string().min(1),
  message: z.string(),
  mayHideDependencies: z.boolean(),
  fileId: id,
  location: location.nullable(),
});

/** One result of the impact analysis. */
export const impactSchema = z.strictObject({
  target: id,
  complete: z.boolean(),
  items: z.array(z.strictObject({ entityId: id, distance: z.int().min(0), path: z.array(id) })),
});

export const reportSchema = z.strictObject({
  schemaVersion: z.literal(SCHEMA_VERSION),
  analyzerVersion: z.string().min(1),
  project: z.strictObject({ name: z.string().nullable() }),
  files: z.array(sourceFile),
  programs: z.array(program),
  procedures: z.array(procedure),
  variables: z.array(variable),
  tables: z.array(table),
  columns: z.array(column),
  dependencies: z.array(dependency),
  diagnostics: z.array(diagnostic),
  impact: impactSchema.nullable(),
});

export type DeepReadonly<T> = T extends (infer E)[]
  ? readonly DeepReadonly<E>[]
  : T extends object
    ? { readonly [K in keyof T]: DeepReadonly<T[K]> }
    : T;

export type Report = DeepReadonly<z.infer<typeof reportSchema>>;
export type SourceFile = Report['files'][number];
export type Variable = Report['variables'][number];
export type Dependency = Report['dependencies'][number];
export type Diagnostic = Report['diagnostics'][number];
export type ImpactResult = NonNullable<Report['impact']>;
export type ImpactItem = ImpactResult['items'][number];
export type DependencyType = Dependency['type'];
export type Severity = Diagnostic['severity'];
export type Location = Dependency['evidence'];
