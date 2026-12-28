// Reports of any size for tests of long lists. Their form is that of real reports:
// every statement stands in a line of its own, and the dependencies are sorted
// and numbered as docs/data-model.md says.
import type { DependencyType, Report } from '../src/model/schema';

/** One dependency for each statement, from first to last line. */
export interface Uses {
  readonly source: string;
  readonly target: string;
  readonly type: DependencyType;
  readonly times: number;
  readonly allColumns?: boolean;
}

const nameOf = (id: string) => id.slice(Math.max(id.lastIndexOf(':'), id.lastIndexOf('.')) + 1);
const compare = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0);

/** The first program contains all procedures. Tables of columns exist as well. */
export function reportOf(programs: readonly string[], uses: readonly Uses[], procedures: readonly string[] = []): Report {
  const targets = [...new Set(uses.map(({ target }) => target))].sort(compare);
  const columns = targets.filter((id) => id.startsWith('column:')).map((id) => ({ id, name: nameOf(id), tableId: id.slice(0, id.lastIndexOf('.')).replace('column:', 'table:') }));
  const tables = [...new Set([...targets.filter((id) => id.startsWith('table:')), ...columns.map(({ tableId }) => tableId)])].sort(compare);
  const fileOf = (source: string) => `${source.replace(/^\w+:/, '').split('.')[0]}.sqlrpgle`;
  const sorted = [...uses].sort((a, b) => compare(a.source, b.source) || compare(a.type, b.type) || compare(a.target, b.target));
  let number = 0;
  return {
    schemaVersion: '1.0',
    analyzerVersion: '0.1.0',
    project: { name: 'Synthetic' },
    files: programs.map((name) => ({ id: `file:${name}.sqlrpgle`, path: `${name}.sqlrpgle`, language: 'RPGLE', role: 'PROGRAM_SOURCE', status: 'PARSED', sha256: null })),
    programs: programs.map((name) => ({ id: `program:${name}`, name, external: false, fileId: `file:${name}.sqlrpgle` })),
    procedures: procedures.map((name) => ({
      id: `procedure:${programs[0]}.${name}`,
      name,
      external: false,
      ownerId: `program:${programs[0]}`,
      externalName: null,
      location: { file: `${programs[0]}.sqlrpgle`, startLine: 1, endLine: 1 },
    })),
    variables: [],
    tables: tables.map((id) => ({ id, name: nameOf(id), schema: null })),
    columns,
    dependencies: sorted.flatMap(({ source, target, type, times, allColumns = false }) =>
      Array.from({ length: times }, (_, i) => ({ id: `dep:${++number}`, source, target, type, resolution: 'EXACT' as const, allColumns, evidence: { file: fileOf(source), startLine: i + 4, endLine: i + 4 } })),
    ),
    diagnostics: [],
    impact: null,
  };
}

/** A program with many statements "exec sql select A into :v from T;". */
export const manySelects = (statements: number): Report =>
  reportOf(['BIG'], [
    { source: 'program:BIG', target: 'column:T.A', type: 'READS', times: statements },
    { source: 'program:BIG', target: 'table:T', type: 'READS', times: statements },
  ]);

/**
 * The impact on a table with a column of its own for every program, so each path
 * leads through another object that is not affected.
 */
export function impactThroughColumns(programs: number): Report {
  const names = Array.from({ length: programs }, (_, i) => `P${String(i).padStart(5, '0')}`);
  const uses = names.map((name): Uses => ({ source: `program:${name}`, target: `column:T.${name}`, type: 'READS', times: 1 }));
  const items = names.map((name, i) => ({ entityId: `program:${name}`, distance: 1, path: [`dep:${i + 1}`] }));
  return { ...reportOf(names, uses), impact: { target: 'table:T', complete: true, items } };
}

export interface Scenario {
  readonly report: Report;
  /** The entity whose relations are asked for. */
  readonly entity: string;
  /** For each relation, its group, the other entity and its dependencies. */
  readonly expected: readonly (readonly [title: string, id: string, dependencies: readonly string[]])[];
}

const numbers = (from: number, to: number) => Array.from({ length: to - from + 1 }, (_, i) => `dep:${from + i}`);

/** Projects with n dependencies, which must be an even number. */
export const SCENARIOS: Record<string, (n: number) => Scenario> = {
  'many uses of one table': (n) => ({ report: manySelects(n / 2), entity: 'program:BIG', expected: [['Tables used', 'table:T', numbers(1, n)]] }),
  'one table with many uses': (n) => ({ report: manySelects(n / 2), entity: 'table:T', expected: [['Used by', 'program:BIG', [...numbers(n / 2 + 1, n), ...numbers(1, n / 2)]]] }),
  'many calls of one program': (n) => ({
    report: reportOf(['BIG', 'SMALL'], [{ source: 'program:BIG', target: 'program:SMALL', type: 'CALLS', times: n }]),
    entity: 'program:BIG',
    expected: [['Calls', 'program:SMALL', numbers(1, n)]],
  }),
  'many internal calls': (n) => ({
    report: reportOf(['BIG'], [{ source: 'program:BIG', target: 'procedure:BIG.PART', type: 'CALLS', times: n }], ['PART']),
    entity: 'program:BIG',
    expected: [['Internal calls', 'procedure:BIG.PART', numbers(1, n)]],
  }),
  'many uses of all columns': (n) => ({
    report: reportOf(['BIG', 'SMALL'], [
      { source: 'program:BIG', target: 'table:T', type: 'READS', times: n - 1, allColumns: true },
      { source: 'program:SMALL', target: 'column:T.A', type: 'READS', times: 1 },
    ]),
    entity: 'column:T.A',
    expected: [
      ['Used by', 'program:SMALL', [`dep:${n}`]],
      ['Used through all columns', 'program:BIG', numbers(1, n - 1)],
    ],
  }),
  'many different targets': (n) => {
    const names = Array.from({ length: n / 2 }, (_, i) => `T${String(i).padStart(6, '0')}`);
    return {
      report: reportOf(['BIG'], names.map((name) => ({ source: 'program:BIG', target: `table:${name}`, type: 'READS', times: 2 }))),
      entity: 'program:BIG',
      expected: names.map((name, i) => ['Tables used', `table:${name}`, numbers(2 * i + 1, 2 * i + 2)]),
    };
  },
};

/**
 * The impact on a table that the first program of each chain reads. The others
 * call the one before them. The number of path elements grows with the square of
 * the length.
 */
export function impactOf(length: number, chains: number): Report {
  const nameOfProgram = (chain: number, step: number) => `C${String(chain).padStart(5, '0')}S${String(step).padStart(5, '0')}`;
  const programs = Array.from({ length: chains * length }, (_, i) => nameOfProgram(Math.floor(i / length), i % length));
  const uses = programs.map((name, i): Uses => {
    const step = i % length;
    return { source: `program:${name}`, target: step === 0 ? 'table:T' : `program:${programs[i - 1]}`, type: step === 0 ? 'READS' : 'CALLS', times: 1 };
  });
  const items = Array.from({ length }, (_, step) =>
    Array.from({ length: chains }, (_, chain) => ({
      entityId: `program:${nameOfProgram(chain, step)}`,
      distance: step + 1,
      path: numbers(chain * length + 1, chain * length + step + 1),
    })),
  ).flat();
  return { ...reportOf(programs, uses), impact: { target: 'table:T', complete: true, items } };
}
