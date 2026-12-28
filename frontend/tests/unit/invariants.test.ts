// Damaged copies of real reports. The rules are those of docs/data-model.md,
// docs/dependency-graph.md (Errors) and docs/impact-analysis.md (Owners).
import { describe, expect, test } from 'vitest';
import { readReport, ReportError } from '../../src/model/readReport';
import { bytesOf, DEMO, draftOf, fixture, read, type Draft } from './helpers';

const byId = (list: Draft[], id: string): Draft => list.find((entity) => entity.id === id) ?? expect.fail(`${id} is missing`);
const credit = 'program:CREDITCHK';
const loadLimit = 'procedure:CREDITCHK.LOADLIMIT';
const creditFile = 'file:CREDITCHK.sqlrpgle';
const orders = 'file:orders.rpgleinc';

function problemsOf(path: string, change: (draft: Draft) => void): readonly string[] {
  const draft = draftOf(path);
  change(draft);
  try {
    read(draft);
  } catch (error) {
    if (error instanceof ReportError) {
      expect(error.message).toBe('The report contradicts itself.');
      return error.details;
    }
    throw error;
  }
  return [];
}

/** Moves a variable to another owner and into its file. */
const variableOf = (draft: Draft, ownerId: string, file: string, i = 0): Draft => Object.assign(draft.variables[i], { ownerId, location: { file, startLine: 1, endLine: 1 } });

describe('files, owners and places', () => {
  test.each<[string, (draft: Draft) => void, string]>([
    ['a program in a file that failed', (d) => (byId(d.files, creditFile).status = 'FAILED'), `${credit} is defined in ${creditFile}, which is no analyzed source of a program.`],
    ['a program in a file that was skipped', (d) => (byId(d.files, creditFile).status = 'SKIPPED'), `${credit} is defined in ${creditFile}, which is no analyzed source of a program.`],
    ['a program in a copybook', (d) => (byId(d.files, creditFile).role = 'COPYBOOK'), `${credit} is defined in ${creditFile}, which is no analyzed source of a program.`],
    ['a program in a file without a role', (d) => (byId(d.files, creditFile).role = null), `${credit} is defined in ${creditFile}, which is no analyzed source of a program.`],
    ['two files with the same path', (d) => (byId(d.files, orders).path = 'CREDITCHK.sqlrpgle'), 'The path CREDITCHK.sqlrpgle is used by two files.'],
    ['two variables that own each other', (d) => ([d.variables[0].ownerId, d.variables[1].ownerId] = [d.variables[1].id, d.variables[0].id]), 'contains itself.'],
    [
      'three variables that own each other, and one of them another one',
      (d) => [1, 2, 0, 0].forEach((owner, i) => variableOf(d, d.variables[owner].id, d.variables[0].location.file, i)),
      'contains itself.',
    ],
    ['a variable in the file of another program', (d) => (variableOf(d, credit, 'LIMITRPT.sqlrpgle')), 'refers to LIMITRPT.sqlrpgle, but its code is in CREDITCHK.sqlrpgle.'],
    ['a variable of a procedure in another file', (d) => (variableOf(d, loadLimit, 'orders.rpgleinc')), 'refers to orders.rpgleinc, but its code is in CREDITCHK.sqlrpgle.'],
    ['a variable of a copybook in another file', (d) => (variableOf(d, orders, 'CREDITCHK.sqlrpgle')), 'refers to CREDITCHK.sqlrpgle, but its code is in orders.rpgleinc.'],
    [
      'a subfield in another file than its structure',
      (d) => {
        variableOf(d, credit, 'CREDITCHK.sqlrpgle', 0);
        variableOf(d, d.variables[0].id, 'LIMITRPT.sqlrpgle', 1);
      },
      'refers to LIMITRPT.sqlrpgle, but its code is in CREDITCHK.sqlrpgle.',
    ],
    ['a variable of the source of a program', (d) => (variableOf(d, creditFile, 'CREDITCHK.sqlrpgle')), `has the owner ${creditFile}, which cannot own variables.`],
    [
      'a variable of an external procedure',
      (d) => {
        d.procedures.push({ id: 'procedure:printf', name: 'printf', external: true, ownerId: null, externalName: 'printf', location: null });
        variableOf(d, 'procedure:printf', 'CREDITCHK.sqlrpgle');
      },
      'has the owner procedure:printf, which cannot own variables.',
    ],
    ['a procedure of a procedure', (d) => (byId(d.procedures, 'procedure:BOOKORDER.SAVESTATUS').ownerId = loadLimit), `has the owner ${loadLimit}, which is no program or copybook with analyzed code.`],
    ['a variable of an unknown owner', (d) => (variableOf(d, 'program:NONE', 'CREDITCHK.sqlrpgle')), 'has the owner program:NONE, which cannot own variables.'],
  ])('rejects %s', (_, change, detail) => expect(problemsOf(DEMO, change).join('\n')).toContain(detail));

  test('rejects a procedure and a variable of an external program', () => {
    const path = fixture('03-program-calls');
    const { programs, procedures, variables } = draftOf(path);
    const external = programs.find((program: Draft) => program.external).id;
    expect(problemsOf(path, (d) => (d.procedures.find((x: Draft) => !x.external).ownerId = external))).toContainEqual(
      `${procedures.find((x: Draft) => !x.external).id} has the owner ${external}, which is no program or copybook with analyzed code.`,
    );
    expect(problemsOf(path, (d) => (d.variables[0].ownerId = external))).toEqual([`${variables[0].id} has the owner ${external}, which cannot own variables.`]);
  });

  test.each(['FAILED', 'SKIPPED'])('a copybook that is %s can be included, but contains nothing', (status) => {
    const problems = problemsOf(DEMO, (d) => {
      Object.assign(byId(d.procedures, loadLimit), { ownerId: orders, location: { file: 'orders.rpgleinc', startLine: 1, endLine: 2 } });
      byId(d.files, orders).status = status;
    }).join('\n');
    expect(problems).toContain(`has the owner ${orders}, which is no program or copybook with analyzed code.`);
    expect(problems).not.toContain('type INCLUDES');
    // Without contents, it is a valid target.
    expect(
      problemsOf(DEMO, (d) => {
        byId(d.files, orders).status = status;
        d.variables = d.variables.filter((x: Draft) => x.location.file !== 'orders.rpgleinc');
      }),
    ).toEqual([]);
  });

  test('accepts subfields in the file of their structure, in any order', () =>
    expect(
      problemsOf(DEMO, (d) => {
        variableOf(d, d.variables[1].id, 'CREDITCHK.sqlrpgle', 0);
        variableOf(d, d.variables[2].id, 'CREDITCHK.sqlrpgle', 1);
        variableOf(d, loadLimit, 'CREDITCHK.sqlrpgle', 2);
      }),
    ).toEqual([]));

  test('names each problem of a cycle once', () => {
    const problems = problemsOf(DEMO, (d) => [1, 0].forEach((owner, i) => variableOf(d, d.variables[owner].id, 'CREDITCHK.sqlrpgle', i)));
    expect(problems).toHaveLength(2);
    expect(new Set(problems).size).toBe(2);
  });
});

describe('the owner of a target procedure', () => {
  const path = fixture('northstar-impact-procedure');
  const { impact } = readReport(bytesOf(path));

  test('is the first item of the real report', () => expect(impact?.items[0]).toEqual({ entityId: credit, distance: 0, path: [] }));

  test.each<[string, (items: Draft[]) => unknown, string]>([
    ['is missing', (items) => items.shift(), `${credit} is not affected, although it owns the target ${loadLimit}.`],
    ['has a path', (items) => Object.assign(items[0], { distance: 1, path: ['dep:28'] }), `${credit} owns the target ${loadLimit}, so its distance must be 0.`],
    ['has a distance', (items) => (items[0].distance = 1), `${credit} has the distance 1, but its path has 0 dependencies.`],
  ])('is an error if it %s', (_, change, detail) => expect(problemsOf(path, (d) => change(d.impact.items))).toContainEqual(detail));

  test('is also necessary if nothing else is affected', () => expect(problemsOf(path, (d) => (d.impact.items = []))).toEqual([`${credit} is not affected, although it owns the target ${loadLimit}.`]));

  test('does not exist for external procedures', () => {
    const external = (d: Draft) => {
      d.procedures.push({ id: 'procedure:printf', name: 'printf', external: true, ownerId: null, externalName: 'printf', location: null });
      d.impact = { target: 'procedure:printf', complete: true, items: [] };
    };
    expect(problemsOf(path, external)).toEqual([]);
  });
});

describe('what has changed is not affected', () => {
  const changed = (target: string, entityId: string) => (d: Draft) => {
    const { id } = d.dependencies.find((x: Draft) => x.source === entityId || x.source.startsWith(`${entityId.replace('program:', 'procedure:')}.`));
    d.impact = { target, complete: true, items: [{ entityId, distance: 1, path: [id] }] };
  };
  test('the target itself', () => expect(problemsOf(DEMO, changed(credit, credit))).toContainEqual(`${credit} is a part of the target ${credit}, so it cannot be affected.`));
  test('a procedure of the target', () => expect(problemsOf(DEMO, changed(credit, loadLimit))).toContainEqual(`${loadLimit} is a part of the target ${credit}, so it cannot be affected.`));
});

test('a report with very many problems is an ordinary error', () => {
  const problems = problemsOf(DEMO, (d) => (d.impact = { target: credit, complete: true, items: Array(200_000).fill({ entityId: 'program:NONE', distance: 0, path: [] }) }));
  expect(problems.length).toBeGreaterThan(200_000);
});
