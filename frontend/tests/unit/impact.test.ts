import { readdirSync } from 'node:fs';
import { crc32 } from 'node:zlib';
import { describe, expect, test } from 'vitest';
import { entityOf, explain, levelOf, stepsOf, summarize } from '../../src/model/impact';
import { checksumOf, readImpactResults } from '../../src/model/impactResults';
import type { ReportIndex } from '../../src/model/index';
import { ReportError } from '../../src/model/readReport';
import type { ImpactResult } from '../../src/model/schema';
import { bytesOf, DEMO, DEMO_IMPACT, draftOf, fixture, load, read, type Draft } from './helpers';

const demo = load(DEMO);
const results = readImpactResults(demo.report, bytesOf(DEMO_IMPACT));
const encode = (value: unknown) => new TextEncoder().encode(JSON.stringify(value));
const all = [...results.values()];

/** The explanations of a path, with the evidence. */
function whyOf(index: ReportIndex, result: ImpactResult, entityId: string): string[] {
  const item = result.items.find((candidate) => candidate.entityId === entityId)!;
  return stepsOf(index, result.target, item).map((step) => {
    const place = step.kind === 'dependency' ? `${step.number} ${step.dependency.id} ${step.dependency.evidence.file}:${step.dependency.evidence.startLine}` : '-';
    return `${place} ${explain(index, step)}`;
  });
}

describe('the stored results of the demo project', () => {
  test('have the control numbers', () => {
    const items = all.flatMap((result) => result.items);
    const steps = items.reduce((sum, { path }) => sum + path.length, 0);
    expect([all.length, items.length, steps, all.filter(({ complete }) => complete).length, all.filter((result) => result.items.length === 0).length]).toEqual([44, 195, 367, 44, 4]);
  });

  test('exist for every entity that can be a target', () => expect([...results.keys()].sort()).toEqual(demo.entities.map(({ id }) => id).sort()));

  test('are those of the ordinary impact reports', () => {
    for (const name of ['northstar-impact', 'northstar-impact-procedure']) {
      const { impact } = load(fixture(name)).report;
      expect(results.get(impact!.target)).toEqual(impact);
    }
  });

  // target, affected, depth, steps of all paths, different dependencies
  test.each<[string, number, number, number, number]>([
    ['column:CUSTOMERS.CREDIT_LIMIT', 9, 4, 20, 8],
    ['column:CUSTOMERS.CURRENT_BALANCE', 9, 4, 20, 8],
    ['program:CREDITCHK', 6, 3, 11, 6],
    ['procedure:CREDITCHK.LOADLIMIT', 7, 3, 11, 6],
    ['column:STOCK.AVAILABLE', 5, 4, 13, 5],
    ['file:credit.rpgleinc', 6, 3, 11, 6],
    ['program:EDIIMPORT', 0, 0, 0, 0],
  ])('%s', (target, affected, depth, steps, dependencies) => {
    const result = results.get(target)!;
    const ids = result.items.flatMap(({ path }) => path);
    expect([summarize(result).affected, summarize(result).depth, ids.length, new Set(ids).size]).toEqual([affected, depth, steps, dependencies]);
  });
});

describe('results of another report', () => {
  const set = () => draftOf(DEMO_IMPACT);
  const messageOf = (report: Draft, value: unknown): string => {
    try {
      readImpactResults(read(report), encode(value));
    } catch (error) {
      expect(error).toBeInstanceOf(ReportError);
      return (error as ReportError).message;
    }
    return 'accepted';
  };
  const OTHER = 'The impact results belong to another report.';

  test('the checksum is the usual CRC-32', () => {
    expect(checksumOf(demo.report)).toBe(crc32(JSON.stringify(draftOf(DEMO))).toString(16).padStart(8, '0'));
    expect(set().report).toEqual({ file: 'northstar-parts.json', crc32: checksumOf(demo.report) });
  });

  test('are rejected', () => {
    expect(messageOf(draftOf(DEMO), set())).toBe('accepted');
    expect(messageOf(draftOf(fixture('11-order-demo')), set())).toBe(OTHER);
  });

  test.each<[string, (report: Draft) => void]>([
    ['another line of evidence', (report) => (report.dependencies[3].evidence.endLine += 1)],
    ['another version of the analyzer', (report) => (report.analyzerVersion = '0.1.1')],
    ['another source text', (report) => (report.files[0].sha256 = '0'.repeat(64))],
    ['another name', (report) => (report.project.name = 'Other')],
  ])('are rejected after a change: %s', (_, change) => {
    const report = draftOf(DEMO);
    change(report);
    expect(messageOf(report, set())).toBe(OTHER);
  });

  const target = (value: Draft, id: string) => value.results.find((result: Draft) => result.target === id);
  test.each<[string, (value: Draft) => void]>([
    ['an interrupted path', (value) => (target(value, 'column:CUSTOMERS.CREDIT_LIMIT').items.at(-1).path = ['dep:5', 'dep:16', 'dep:31', 'dep:40'])],
    ['an unknown target', (value) => (value.results[0].target = 'program:NONE')],
    ['another completeness', (value) => (value.results[0].complete = false)],
    ['two results for one target', (value) => value.results.push(value.results[0])],
  ])('are rejected with %s', (_, change) => {
    const value = set();
    change(value);
    expect(messageOf(draftOf(DEMO), value)).toBe('The impact results contradict the report.');
  });

  test('are rejected in another format', () => {
    expect(messageOf(draftOf(DEMO), draftOf(DEMO))).toBe('The impact results do not have the expected format.');
    expect(messageOf(draftOf(DEMO), { ...set(), more: 1 })).toBe('The impact results do not have the expected format.');
  });
});

describe('explanation of a path', () => {
  test('to EDIIMPORT', () => {
    expect(whyOf(demo, results.get('column:CUSTOMERS.CREDIT_LIMIT')!, 'program:EDIIMPORT')).toEqual([
      '1 dep:4 CREDITCHK.sqlrpgle:45 LOADLIMIT reads CUSTOMERS.CREDIT_LIMIT',
      '- CREDITCHK owns LOADLIMIT',
      '2 dep:16 BOOKORDER.sqlrpgle:57 BOOKORDER calls CREDITCHK',
      '3 dep:31 EDI850.sqlrpgle:51 EDI850 calls BOOKORDER',
      '4 dep:41 EDIIMPORT.rpgle:17 EDIIMPORT calls EDI850',
    ]);
  });

  test('begins with another dependency for another column', () =>
    expect(whyOf(demo, results.get('column:CUSTOMERS.CURRENT_BALANCE')!, 'program:EDIIMPORT')[0]).toBe('1 dep:5 CREDITCHK.sqlrpgle:45 LOADLIMIT reads CUSTOMERS.CURRENT_BALANCE'));

  test('to the owner of a procedure', () => {
    const result = results.get('procedure:CREDITCHK.LOADLIMIT')!;
    expect(whyOf(demo, result, 'program:CREDITCHK')).toEqual(['- CREDITCHK owns LOADLIMIT']);
    expect(whyOf(demo, result, 'program:BOOKORDER')).toEqual(['- CREDITCHK owns LOADLIMIT', '1 dep:16 BOOKORDER.sqlrpgle:57 BOOKORDER calls CREDITCHK']);
    expect(summarize(result)).toEqual({ affected: 7, owners: 1, direct: 2, indirect: 4, depth: 3 });
  });

  test('through a part of the target', () =>
    expect(whyOf(demo, results.get('table:CUSTOMERS')!, 'program:CREDITCHK')).toEqual(['- CREDIT_LIMIT is a column of CUSTOMERS', '1 dep:4 CREDITCHK.sqlrpgle:45 LOADLIMIT reads CUSTOMERS.CREDIT_LIMIT', '- CREDITCHK owns LOADLIMIT']));

  test('from a column that no code names', () => {
    const index = load(fixture('06-native-files-impact'));
    const impact = index.report.impact!;
    expect(entityOf(index, impact.target)).toEqual({ id: 'column:CURRATES.NOT_NAMED', kind: 'column', category: 'column', name: 'NOT_NAMED', context: 'CURRATES', ownerId: 'table:CURRATES', file: null });
    expect([impact.items.length, new Set(impact.items.flatMap(({ path }) => path)).size, impact.complete]).toEqual([2, 1, false]);
    const [ownership, dependency] = whyOf(index, impact, impact.items[0]!.entityId);
    expect(ownership).toBe('- NOT_NAMED is a column of CURRATES');
    expect(dependency).toMatch(/ all columns of CURRATES$/);
  });

  test('keeps an ambiguous dependency', () => {
    const { index, results: sample } = sampleOf('10-ambiguous-references');
    const result = sample.get('column:CUSTOMERS.STATUS')!;
    expect(result).toEqual({ target: 'column:CUSTOMERS.STATUS', complete: true, items: [{ entityId: 'program:BILLING', distance: 1, path: ['dep:8'] }] });
    expect(stepsOf(index, result.target, result.items[0]!)).toMatchObject([{ kind: 'dependency', dependency: { id: 'dep:8', resolution: 'AMBIGUOUS' } }]);
  });
});

function sampleOf(name: string) {
  const index = load(fixture(name));
  return { index, results: readImpactResults(index.report, bytesOf(`tests/impacts/${name}.json`)) };
}

test('every step of all 171 results of the command line follows from the report', () => {
  const samples = readdirSync(new URL('../impacts', import.meta.url)).map((file) => sampleOf(file.replace('.json', '')));
  expect(samples.reduce((sum, sample) => sum + sample.results.size, 0)).toBe(127);
  const types = new Set<string>();
  for (const { index, results: list } of [...samples, { index: demo, results }]) {
    for (const { target, items } of list.values()) {
      for (const item of items) {
        const steps = stepsOf(index, target, item);
        expect(steps.flatMap((step) => (step.kind === 'dependency' ? [step.dependency.id] : []))).toEqual(item.path);
        expect(steps.at(0)?.from).toBe(target);
        expect(steps.at(-1)?.to).toBe(item.entityId);
        steps.forEach((step, i) => {
          expect(step.from).toBe(i === 0 ? target : steps[i - 1]!.to);
          if (step.kind === 'ownership') {
            expect(entityOf(index, step.member)?.ownerId).toBe(step.owner);
            expect([step.from, step.to].sort()).toEqual([step.owner, step.member].sort());
          } else {
            types.add(step.dependency.type);
            expect([step.to, step.from]).toEqual([step.dependency.source, step.dependency.target]);
          }
        });
      }
    }
  }
  expect([...types].sort()).toEqual(['CALLS', 'DELETES', 'INCLUDES', 'READS', 'REFERENCES', 'UPDATES', 'WRITES']);
});

test('levels', () => expect([0, 1, 2, 3, 4, 5, 2000].map(levelOf)).toEqual([0, 1, 2, 3, 4, 4, 4]));
