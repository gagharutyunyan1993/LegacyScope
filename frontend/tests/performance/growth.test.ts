// Checks that the time grows with the size of the report and not with its square.
// Other programs disturb these measurements, so "npm test" does not run them.
import { expect, test } from 'vitest';
import { dependenciesBetween, DEFAULT_VIEW, project } from '../../src/graph/projection';
import { buildIndex } from '../../src/model/index';
import { findContradictions } from '../../src/model/references';
import { relationsOf } from '../../src/model/relations';
import { manySelects, SCENARIOS } from '../synthetic';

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
