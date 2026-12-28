import type { Page } from '@playwright/test';
import { expect } from './page';

const STEPS = ['load', 'projection', 'layout', 'render'] as const;
type Step = (typeof STEPS)[number];

/** Times in milliseconds since the page was opened. */
interface Measure {
  readonly step: string;
  readonly start: number;
  readonly end: number;
}

const measuresOf = (page: Page): Promise<Measure[]> =>
  page.evaluate(() =>
    performance.getEntriesByType('measure').flatMap(({ name, startTime, duration }) => {
      const [app, step] = name.split(':');
      return app === 'legacyscope' && step ? [{ step, start: startTime, end: startTime + duration }] : [];
    }),
  );

/** Waits until the last layout was painted. The page records this two frames later. */
async function painted(page: Page) {
  await expect
    .poll(async () => {
      const measures = await measuresOf(page);
      const last = (step: Step) => measures.findLast((measure) => measure.step === step);
      const [layout, render] = [last('layout'), last('render')];
      return layout !== undefined && render !== undefined && render.start >= layout.end;
    })
    .toBe(true);
}

/**
 * Begins to measure how the page opens a report. The graph before must be painted
 * first, otherwise the end of its rendering would count for the new report.
 * Returns the time in the page.
 */
export async function beginMeasuring(page: Page): Promise<number> {
  await painted(page);
  return page.evaluate(() => {
    performance.clearMeasures();
    return performance.now();
  });
}

/**
 * Returns how long the steps took, and the time from the beginning to the picture.
 * Every step must have happened once, after the beginning and after the end of the
 * step before.
 */
export async function endMeasuring(page: Page, begin: number): Promise<{ times: Record<Step, number>; total: number }> {
  await painted(page);
  const measures = (await measuresOf(page)).sort((a, b) => a.end - b.end);
  expect(measures.map(({ step }) => step)).toEqual(STEPS);
  let previous = begin;
  for (const { step, start, end } of measures) {
    expect(start, `${step} begins too early`).toBeGreaterThanOrEqual(previous);
    previous = end;
  }
  const times = Object.fromEntries(measures.map(({ step, start, end }) => [step, Math.round(end - start)])) as Record<Step, number>;
  return { times, total: Math.round(previous - begin) };
}
