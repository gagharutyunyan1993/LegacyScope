// Checks that the time grows with the size of the report and not with its square.
// Other programs disturb these measurements, so "npm test" does not run them.
import { describe, expect, test } from 'vitest';
import { dependenciesBetween, DEFAULT_VIEW, project } from '../../src/graph/projection';
import { buildIndex } from '../../src/model/index';
import { findContradictions } from '../../src/model/references';
import { relationsOf } from '../../src/model/relations';
import { projectImpact, relevantView, type ImpactView } from '../../src/graph/impact';
import { stepsOf } from '../../src/model/impact';
import { impactOf, manySelects, SCENARIOS } from '../synthetic';

const SIZES = [4000, 8000, 16000, 32000] as const;
/** Sorting and the memory of the computer cost something, but a square would be 64 times. */
const LIMIT = 5 * (SIZES[3] / SIZES[0]);

/** The shortest of several runs: everything else on the computer only adds time. */
function timeOf(action: () => unknown): number {
  let best = Infinity;
  // Slow code gets fewer runs, so the check also ends if it fails.
  for (let run = 0, total = 0; run < 3 || (run < 50 && total < 200); run++) {
    const start = performance.now();
    action();
    const time = performance.now() - start;
    best = Math.min(best, time);
    total += time;
    if (total > 1000) {
      break;
    }
  }
  return best;
}

function check(name: string, prepare: (n: number) => () => unknown) {
  const actions = SIZES.map(prepare);
  timeOf(actions[0]!); // so that the first size is compiled code as well
  const times = actions.map(timeOf);
  console.log(`${name}: ${SIZES.map((n, i) => `${n.toLocaleString('en-US')}: ${times[i]!.toFixed(1)} ms`).join(', ')}`);
  // Very short times are not exact.
  expect(times[3]! / Math.max(times[0]!, 0.2)).toBeLessThan(LIMIT);
}

test.each(Object.entries(SCENARIOS))('relations: %s', (name, scenario) =>
  check(name, (n) => {
    const { report, entity } = scenario(n);
    const index = buildIndex(report);
    return () => relationsOf(index, index.byId.get(entity)!);
  }),
);

test.each<[string, (n: number) => () => unknown]>([
  ['validation', (n) => () => findContradictions(manySelects(n / 2))],
  ['index', (n) => () => buildIndex(manySelects(n / 2))],
  ['projection', (n) => { const index = buildIndex(manySelects(n / 2)); return () => project(index, DEFAULT_VIEW); }],
  ['one connection', (n) => { const index = buildIndex(manySelects(n / 2)); return () => dependenciesBetween(index, 'program:BIG', 'table:T', 'overview'); }],
])('%s', check);

// Every entity has a complete path, so a chain of n programs has n²/2 steps. The
// size here is the number of all steps and not that of the programs.
const SHAPES: Record<string, (n: number) => [length: number, chains: number]> = {
  'one long chain': (n) => [Math.round(Math.sqrt(2 * n)), 1],
  'many short chains': (n) => [2, Math.round(n / 3)],
};

describe.each(Object.entries(SHAPES))('impact, %s', (_, shape) => {
  const prepare = (n: number) => {
    const report = impactOf(...shape(n));
    const index = buildIndex(report);
    const impact = report.impact!;
    const view: ImpactView = { entityId: impact.items.at(-1)!.entityId, step: 0, onlyPath: false, hiddenLevels: new Set() };
    return { report, index, impact, view };
  };
  test('validation', () => check('validation', (n) => { const { report } = prepare(n); return () => findContradictions(report); }));
  test('graph', () => check('graph', (n) => { const { index, impact, view } = prepare(n); return () => projectImpact(index, impact, view); }));
  test('choice', () => check('choice', (n) => { const { index, impact, view } = prepare(n); return () => relevantView(index, impact, view); }));
  test('steps', () => check('steps', (n) => { const { index, impact } = prepare(n); return () => stepsOf(index, impact.target, impact.items.at(-1)!); }));
});
